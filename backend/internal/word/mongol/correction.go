package mongol

// wordCorrections maps known misspellings to their standard spelling.
//
// Matching is exact on the whole word. Do not add general vowel-harmony rules
// here: they would also rewrite valid words. Each key must be a complete word
// (or a complete word with a suffix) that is known to be wrong.
var wordCorrections = map[string]string{
	// ᠲᠦᠷᠦᠭᠰᠡᠨ (ү) -> ᠲᠥᠷᠥᠭᠰᠡᠨ (ө)
	"ᠲᠦᠷᠦᠭᠰᠡᠨ": "ᠲᠥᠷᠥᠭᠰᠡᠨ",
	// Same stem with the MVS + ᠡ suffix form that appears in full.json.
	"ᠲᠦᠷᠦᠭᠰᠡᠨ\u180eᠡ": "ᠲᠥᠷᠥᠭᠰᠡᠨ\u180eᠡ",
}

// CorrectWord returns the standard spelling of word when word is a known
// misspelling. Otherwise it returns word unchanged.
func CorrectWord(word string) string {
	if fixed, ok := wordCorrections[word]; ok {
		return fixed
	}
	return word
}
