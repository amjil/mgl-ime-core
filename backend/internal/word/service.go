package word

import (
	"container/list"
	"errors"
	"sync"
	"sync/atomic"

	"mgl-ime-core/backend/internal/word/mongol"
	"mgl-ime-core/backend/internal/word/store"
)

type Store interface {
	GetCandidates(word string) ([]store.ScoredWord, bool)
	GetNextWords(word string) ([]store.ScoredWord, bool)
}

type UserWordStore interface {
	Store
	AddUserWord(keys []string, word string, nextWords []string) error
}

type UserScoredWordStore interface {
	UserWordStore
	AddUserScoredWord(keys []string, word store.ScoredWord, nextWords []store.ScoredWord) error
}

type UserOverlayGenerationStore interface {
	UserOverlayGeneration() (uint64, bool)
}

type Service struct {
	store            Store
	cache            *resultCache
	cacheEpoch       atomic.Uint64
	observedStoreGen atomic.Uint64
}

func NewService(store Store, cacheCapacity int) *Service {
	if cacheCapacity <= 0 {
		cacheCapacity = 1024
	}
	s := &Service{
		store: store,
		cache: newResultCache(cacheCapacity),
	}
	if genStore, ok := store.(UserOverlayGenerationStore); ok {
		if gen, ok := genStore.UserOverlayGeneration(); ok {
			s.observedStoreGen.Store(gen)
		}
	}
	return s
}

func (s *Service) GetCandidates(word string) ([]store.ScoredWord, error) {
	s.syncUserOverlayCache()
	return correctScoredList(s.lookup("c:"+word, word, s.store.GetCandidates)), nil
}

func (s *Service) GetNextWords(word string) ([]store.ScoredWord, error) {
	s.syncUserOverlayCache()
	return correctScoredList(s.lookup("n:"+word, word, s.store.GetNextWords)), nil
}

// correctScoredList rewrites known misspellings to their standard spelling.
// When a corrected word is already in the list, only the first position is kept
// and it takes the higher order of the two entries. Dictionary order is preserved.
// The input must be a fresh slice (lookup always returns a clone).
func correctScoredList(values []store.ScoredWord) []store.ScoredWord {
	changed := false
	for _, sw := range values {
		if mongol.CorrectWord(sw.Word) != sw.Word {
			changed = true
			break
		}
	}
	if !changed {
		return values
	}

	out := make([]store.ScoredWord, 0, len(values))
	index := make(map[string]int, len(values))
	for _, sw := range values {
		sw.Word = mongol.CorrectWord(sw.Word)
		if i, ok := index[sw.Word]; ok {
			if sw.Order > out[i].Order {
				out[i].Order = sw.Order
			}
			continue
		}
		index[sw.Word] = len(out)
		out = append(out, sw)
	}
	return out
}

func (s *Service) syncUserOverlayCache() {
	genStore, ok := s.store.(UserOverlayGenerationStore)
	if !ok {
		return
	}
	gen, ok := genStore.UserOverlayGeneration()
	if !ok {
		return
	}
	prev := s.observedStoreGen.Swap(gen)
	if prev != gen {
		s.cacheEpoch.Add(1)
		s.cache.clear()
	}
}

func (s *Service) invalidateCache() {
	if genStore, ok := s.store.(UserOverlayGenerationStore); ok {
		if gen, ok := genStore.UserOverlayGeneration(); ok {
			s.observedStoreGen.Store(gen)
		}
	}
	s.cacheEpoch.Add(1)
	s.cache.clear()
}

func (s *Service) AddUserWord(word string, nextWords []string) error {
	scoredNext := make([]store.ScoredWord, 0, len(nextWords))
	for _, w := range nextWords {
		if w != "" {
			scoredNext = append(scoredNext, store.ScoredWord{Word: w, Order: 0})
		}
	}
	return s.AddUserScoredWord(store.ScoredWord{Word: word, Order: 0}, scoredNext)
}

func (s *Service) AddUserScoredWord(word store.ScoredWord, nextWords []store.ScoredWord) error {
	userStore, ok := s.store.(UserWordStore)
	if !ok {
		return store.ErrUserDictNotConfigured
	}

	// Store the standard spelling so feedback never writes a known misspelling back.
	word.Word = mongol.CorrectWord(word.Word)
	correctedNext := make([]store.ScoredWord, len(nextWords))
	for i, nw := range nextWords {
		nw.Word = mongol.CorrectWord(nw.Word)
		correctedNext[i] = nw
	}
	nextWords = correctedNext

	keys := mongol.CandidateKeys(word.Word)
	if len(keys) == 0 {
		return errors.New("word is required")
	}

	if scoredStore, ok := s.store.(UserScoredWordStore); ok {
		if err := scoredStore.AddUserScoredWord(keys, word, nextWords); err != nil {
			return err
		}
	} else {
		plainNext := make([]string, 0, len(nextWords))
		for _, nw := range nextWords {
			if nw.Word != "" {
				plainNext = append(plainNext, nw.Word)
			}
		}
		if err := userStore.AddUserWord(keys, word.Word, plainNext); err != nil {
			return err
		}
	}

	// Drop every cached query, including spellings that do not match the
	// stored lookup keys. The next request reads the updated overlay.
	s.invalidateCache()
	return nil
}

func (s *Service) lookup(cacheKey, word string, load func(string) ([]store.ScoredWord, bool)) []store.ScoredWord {
	epoch := s.cacheEpoch.Load()
	if cached, ok := s.cache.get(cacheKey); ok {
		return cached
	}

	words, ok := load(word)
	if !ok {
		words = []store.ScoredWord{}
	}
	// Skip the put when feedback landed while this load was in flight.
	// Otherwise a slow read of the old list would be cached again.
	if ok && len(words) > 0 && s.cacheEpoch.Load() == epoch {
		s.cache.put(cacheKey, words)
	}
	return cloneScored(words)
}

func cloneScored(values []store.ScoredWord) []store.ScoredWord {
	if len(values) == 0 {
		return []store.ScoredWord{}
	}
	out := make([]store.ScoredWord, len(values))
	copy(out, values)
	return out
}

type cacheEntry struct {
	key   string
	value []store.ScoredWord
}

type resultCache struct {
	mu       sync.Mutex
	ll       *list.List
	items    map[string]*list.Element
	capacity int
}

func newResultCache(capacity int) *resultCache {
	if capacity <= 0 {
		capacity = 1
	}
	return &resultCache{
		ll:       list.New(),
		items:    make(map[string]*list.Element, capacity),
		capacity: capacity,
	}
}

func (c *resultCache) get(key string) ([]store.ScoredWord, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.ll.MoveToFront(el)
	return cloneScored(el.Value.(*cacheEntry).value), true
}

func (c *resultCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.ll.Init()
	c.items = make(map[string]*list.Element, c.capacity)
}

func (c *resultCache) put(key string, value []store.ScoredWord) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cloned := cloneScored(value)
	if el, ok := c.items[key]; ok {
		el.Value.(*cacheEntry).value = cloned
		c.ll.MoveToFront(el)
		return
	}

	el := c.ll.PushFront(&cacheEntry{key: key, value: cloned})
	c.items[key] = el
	if c.ll.Len() <= c.capacity {
		return
	}

	oldest := c.ll.Back()
	if oldest == nil {
		return
	}
	c.ll.Remove(oldest)
	delete(c.items, oldest.Value.(*cacheEntry).key)
}
