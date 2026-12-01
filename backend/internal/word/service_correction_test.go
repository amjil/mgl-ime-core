package word

import (
	"testing"

	"mgl-ime-core/backend/internal/word/store"
)

const (
	wrongSpelling   = "ᠲᠦᠷᠦᠭᠰᠡᠨ"
	correctSpelling = "ᠲᠥᠷᠥᠭᠰᠡᠨ"
)

// correctionStore is a plain (non-scored) user store that records what was saved.
type correctionStore struct {
	candidates map[string][]store.ScoredWord
	nextWords  map[string][]store.ScoredWord
	savedKeys  []string
	savedWord  string
	savedNext  []string
}

func (s *correctionStore) GetCandidates(word string) ([]store.ScoredWord, bool) {
	v, ok := s.candidates[word]
	return v, ok
}

func (s *correctionStore) GetNextWords(word string) ([]store.ScoredWord, bool) {
	v, ok := s.nextWords[word]
	return v, ok
}

func (s *correctionStore) AddUserWord(keys []string, word string, nextWords []string) error {
	s.savedKeys = keys
	s.savedWord = word
	s.savedNext = nextWords
	return nil
}

func TestCandidatesCorrectMisspellingAndDedupe(t *testing.T) {
	st := &correctionStore{
		candidates: map[string][]store.ScoredWord{
			"k": {
				{Word: wrongSpelling, Order: 100},
				{Word: "ᠲᠠᠷᠢᠭᠰᠠᠨ", Order: 50},
				{Word: correctSpelling, Order: 80},
			},
		},
	}
	svc := NewService(st, 8)

	got, err := svc.GetCandidates("k")
	if err != nil {
		t.Fatalf("GetCandidates: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 entries after dedupe, got %#v", got)
	}
	// Corrected word keeps the first position and the higher order.
	if got[0].Word != correctSpelling || got[0].Order != 100 {
		t.Fatalf("first entry = %#v, want correct spelling with order 100", got[0])
	}
	if got[1].Word != "ᠲᠠᠷᠢᠭᠰᠠᠨ" || got[1].Order != 50 {
		t.Fatalf("second entry = %#v", got[1])
	}
}

func TestNextWordsCorrectMisspelling(t *testing.T) {
	st := &correctionStore{
		nextWords: map[string][]store.ScoredWord{
			"k": {
				{Word: wrongSpelling, Order: 5},
				{Word: "ᠶᠠᠮᠠᠷ", Order: 3},
			},
		},
	}
	svc := NewService(st, 8)

	got, err := svc.GetNextWords("k")
	if err != nil {
		t.Fatalf("GetNextWords: %v", err)
	}
	if len(got) != 2 || got[0].Word != correctSpelling || got[0].Order != 5 || got[1].Word != "ᠶᠠᠮᠠᠷ" {
		t.Fatalf("GetNextWords = %#v", got)
	}
}

func TestAddUserWordStoresCorrectSpelling(t *testing.T) {
	st := &correctionStore{}
	svc := NewService(st, 8)

	if err := svc.AddUserWord(wrongSpelling, []string{wrongSpelling, "ᠶᠠᠮᠠᠷ"}); err != nil {
		t.Fatalf("AddUserWord: %v", err)
	}
	if st.savedWord != correctSpelling {
		t.Fatalf("saved word = %q, want %q", st.savedWord, correctSpelling)
	}
	if len(st.savedNext) != 2 || st.savedNext[0] != correctSpelling || st.savedNext[1] != "ᠶᠠᠮᠠᠷ" {
		t.Fatalf("saved next words = %#v", st.savedNext)
	}
	for _, k := range st.savedKeys {
		if k == wrongSpelling {
			t.Fatalf("saved keys still contain misspelling: %#v", st.savedKeys)
		}
	}
}
