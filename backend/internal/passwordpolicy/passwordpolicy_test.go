package passwordpolicy_test

import (
	"strings"
	"testing"

	"github.com/legendpak/foyer/backend/internal/passwordpolicy"
)

var contextWords = []string{"alice.smith", "Alice Smith", "Media Server", "Studio 7", "bob42", "Александр", "+15550100123456"}

func TestCheckLocal(t *testing.T) {
	t.Parallel()
	// 14 letters, each one an "e" and a combining accent.
	decomposed := strings.Repeat("e\u0301", 14)
	// 136 code points that normalize to 128.
	longest := strings.Repeat("kV9#tq2Lw!zR7mXe\u0301", 8)
	tests := map[string]struct {
		password string
		want     passwordpolicy.Reason
	}{
		"empty":                         {"", passwordpolicy.TooShort},
		"14 characters":                 {"kV9#tq2Lw!zR7m", passwordpolicy.TooShort},
		"15 characters":                 {"kV9#tq2Lw!zR7mX", passwordpolicy.Accepted},
		"14 characters, 28 code points": {decomposed, passwordpolicy.TooShort},
		"128 characters":                {longest, passwordpolicy.Accepted},
		"129 characters":                {strings.Repeat("a", 129), passwordpolicy.TooLong},

		"line break":    {"kV9#tq2Lw!zR7mX\n", passwordpolicy.UnsupportedCharacter},
		"NUL":           {"kV9#tq2L\x00w!zR7mX", passwordpolicy.UnsupportedCharacter},
		"invalid UTF-8": {"kV9#tq2L\xffw!zR7mX", passwordpolicy.UnsupportedCharacter},

		"joined context words":        {"alice-mediaserver", passwordpolicy.ContextWord},
		"repeated context word":       {"Alice Alice Alice", passwordpolicy.ContextWord},
		"context words and a year":    {"MediaServer_Smith2026!", passwordpolicy.ContextWord},
		"context words and a date":    {"alicesmith01012026", passwordpolicy.ContextWord},
		"context word with digits":    {"bob42.bob42.bob42", passwordpolicy.ContextWord},
		"context word without digits": {"bob bob bob bob 1", passwordpolicy.ContextWord},
		"context word of digits":      {"+15550100123456", passwordpolicy.ContextWord},
		"context words in a passphrase": {
			"alice waters seven purple cactuses", passwordpolicy.Accepted,
		},
		"context words and 8 symbols":  {"-alice--smith_!?!.", passwordpolicy.ContextWord},
		"context word and 9 symbols":   {"alicesmith#%^&(@~{|", passwordpolicy.Accepted},
		"context word and emoji":       {"alice🐙🌵🚀🍕🎸🦄🐢🌋🧊🪐", passwordpolicy.Accepted},
		"context word and 9 digits":    {"alicesmith839201748", passwordpolicy.Accepted},
		"context word and many digits": {"Alice839201748392", passwordpolicy.Accepted},

		"common password": {"password1234567", passwordpolicy.Guessable},
		"keyboard row":    {"qwertyuiopasdfg", passwordpolicy.Guessable},
		"one character":   {"aaaaaaaaaaaaaaa", passwordpolicy.Guessable},
		"score 2":         {"charliedragon77", passwordpolicy.Guessable},
		"score 3":         {"purple elephant", passwordpolicy.Accepted},
		// Scores 3 unless the scorer knows the context words.
		"common word and context words":            {"alicesmithpassword", passwordpolicy.Guessable},
		"one character, Cyrillic":                  {strings.Repeat("а", 15), passwordpolicy.Guessable},
		"one character, emoji":                     {strings.Repeat("🦊", 15), passwordpolicy.Guessable},
		"two characters, Cyrillic":                 {strings.Repeat("аб", 8), passwordpolicy.Guessable},
		"repeated word, Cyrillic":                  {"парольпарольпароль", passwordpolicy.Guessable},
		"alphabet, Cyrillic":                       {"абвгдежзийклмнопрст", passwordpolicy.Guessable},
		"common word and a context word, Cyrillic": {"passwordАЛЕКСАНДР", passwordpolicy.Guessable},
		"passphrase":                               {"correct horse battery staple", passwordpolicy.Accepted},
		"no composition":                           {"gravelotterpianodusk", passwordpolicy.Accepted},
		"not Latin":                                {"зелёный чайник поёт ночью", passwordpolicy.Accepted},
		"accents":                                  {"schöne grüße über den fluß", passwordpolicy.Accepted},
		"Chinese":                                  {"春眠不觉晓处处闻啼鸟夜来风雨声", passwordpolicy.Accepted},
		"emoji and letters":                        {"🦊 jumps 🌊 quietly past 🏔️", passwordpolicy.Accepted},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := passwordpolicy.CheckLocal(test.password, contextWords); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

// Scoring this password would take hours.
func TestLengthIsCappedBeforeScoring(t *testing.T) {
	t.Parallel()
	password := strings.Repeat("kV9#tq2Lw!zR7mXe", 4096)
	if got := passwordpolicy.CheckLocal(password, nil); got != passwordpolicy.TooLong {
		t.Errorf("got %q, want %q", got, passwordpolicy.TooLong)
	}
}
