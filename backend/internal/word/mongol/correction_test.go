package mongol

import "testing"

func TestCorrectWordFixesKnownMisspelling(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"ᠲᠦᠷᠦᠭᠰᠡᠨ", "ᠲᠥᠷᠥᠭᠰᠡᠨ"},
		{"ᠲᠦᠷᠦᠭᠰᠡᠨ\u180eᠡ", "ᠲᠥᠷᠥᠭᠰᠡᠨ\u180eᠡ"},
	}
	for _, tc := range tests {
		if got := CorrectWord(tc.in); got != tc.want {
			t.Fatalf("CorrectWord(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCorrectWordLeavesOtherWordsUnchanged(t *testing.T) {
	tests := []string{
		"ᠲᠥᠷᠥᠭᠰᠡᠨ",     // already correct
		"ᠲᠦᠷᠦᠭᠰᠡᠨᠪᠠᠶᠢ", // wrong stem inside a longer word: exact match only
		"ᠲᠦᠷᠢᠭᠰᠡᠨ",     // different word
		"",             // empty
		"ᠰᠡᠪᠡᠷᠡᠭᠡᠳᠡᠭ",  // unrelated
	}
	for _, in := range tests {
		if got := CorrectWord(in); got != in {
			t.Fatalf("CorrectWord(%q) = %q, want unchanged", in, got)
		}
	}
}
