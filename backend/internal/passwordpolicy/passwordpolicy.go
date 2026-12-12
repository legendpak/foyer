// Package passwordpolicy decides whether a Media password is strong enough. It
// follows NIST SP 800-63B-4: a minimum length, no composition rules, and a
// check of the whole password against known and expected ones.
//
// It needs no credentials, so the Portal may import it.
package passwordpolicy

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/trustelem/zxcvbn"
	"golang.org/x/text/unicode/norm"
)

// Length limits, in Unicode code points after NFC normalization. Scoring time
// grows steeply with length, so MaxLength also bounds the cost of a check.
const (
	MinLength = 15
	MaxLength = 128
)

const (
	// minScore is zxcvbn's "safely unguessable": about 10^8 guesses, for a
	// sign-in that the media server throttles.
	minScore = 3
	// maxExtra is how many digits, and how many other characters, next to
	// context words still leave them a context word. A full date has 8 digits,
	// which is no more guesses than minScore asks for.
	maxExtra = 8
)

// Reason says why a password was rejected. Its values are stable codes that may
// be sent to a browser, which turns them into words.
type Reason string

const (
	// Accepted means that the password passed every check.
	Accepted Reason = ""
	// TooShort means fewer than MinLength characters.
	TooShort Reason = "too_short"
	// TooLong means more than MaxLength characters.
	TooLong Reason = "too_long"
	// UnsupportedCharacter means a control character or invalid UTF-8, which
	// can't be typed at sign-in or sent unchanged.
	UnsupportedCharacter Reason = "unsupported_character"
	// ContextWord means that the password is only context words, give or take
	// a few digits and some punctuation.
	ContextWord Reason = "context_word"
	// Guessable means that the password scores as easy to guess.
	Guessable Reason = "guessable"
	// Breached means that the password is in a known breach.
	Breached Reason = "breached"
)

// CheckLocal runs every check that needs no other system, so it never returns
// Breached. The Portal uses it for live feedback. Admin, which decides, uses
// Checker.
//
// contextWords are what an attacker would try first for this Member: their
// username and display name, and the names of the services.
func CheckLocal(password string, contextWords []string) Reason {
	// Used only to measure. The Media password is always sent as typed.
	normalized := norm.NFC.String(password)
	length := utf8.RuneCountInString(normalized)
	switch {
	case length < MinLength:
		return TooShort
	case length > MaxLength:
		return TooLong
	case !utf8.ValidString(password) || strings.ContainsFunc(password, unicode.IsControl):
		return UnsupportedCharacter
	}
	words := expandContextWords(contextWords)
	if isContextWords(normalized, words) {
		return ContextWord
	}
	if score(normalized, words) < minScore {
		return Guessable
	}
	return Accepted
}

// standIns are control characters, which no password holds by the time it is
// scored. The whitespace ones are left out, because zxcvbn treats them
// differently.
const standIns = "\x00\x01\x02\x03\x04\x05\x06\x07\x08" +
	"\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f"

// score returns the zxcvbn score, from 0 to 4. The library takes every byte for
// a character, so it misses repeats and context words that aren't ASCII. Each
// such character is therefore replaced by one byte. Two characters may share
// a stand-in, which can make a password look simpler than it is. A run through
// an alphabet that isn't Latin is found only in part.
func score(password string, words []string) int {
	replace := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < utf8.RuneSelf {
				return r
			}
			return rune(standIns[unicode.ToLower(r)%rune(len(standIns))])
		}, s)
	}
	replaced := make([]string, len(words))
	for i, word := range words {
		replaced[i] = replace(word)
	}
	return zxcvbn.PasswordStrength(replace(password), replaced).Score
}

// expandContextWords returns each entry without its punctuation, and the words
// in it with and without their digits: "alice.smith7" gives "alicesmith7",
// "alice", "smith7" and "smith".
func expandContextWords(entries []string) []string {
	var words []string
	for _, entry := range entries {
		entry = strings.ToLower(norm.NFC.String(entry))
		if whole := keepWordRunes(entry); whole != "" {
			words = append(words, whole)
		}
		for _, word := range strings.FieldsFunc(entry, func(r rune) bool { return !isWordRune(r) }) {
			letters := strings.FieldsFunc(word, unicode.IsDigit)
			if len(letters) > 0 { // Digits alone, as in "Studio 7", say nothing.
				words = append(words, word)
				words = append(words, letters...)
			}
		}
	}
	return words
}

// isContextWords reports whether password is nothing but words, in any order
// and number, apart from up to maxExtra digits and maxExtra characters of
// punctuation.
func isContextWords(password string, words []string) bool {
	rest := keepWordRunes(strings.ToLower(password))
	if utf8.RuneCountInString(password)-utf8.RuneCountInString(rest) > maxExtra {
		return false
	}
	// extra[i] is the fewest extra digits with which rest[:i] can be built, or
	// -1 if it can't.
	extra := make([]int, len(rest)+1)
	for i := range extra[1:] {
		extra[i+1] = -1
	}
	reach := func(end, digits int) {
		if extra[end] < 0 || digits < extra[end] {
			extra[end] = digits
		}
	}
	for i := range rest {
		if extra[i] < 0 {
			continue
		}
		for _, word := range words {
			if strings.HasPrefix(rest[i:], word) {
				reach(i+len(word), extra[i])
			}
		}
		if r, size := utf8.DecodeRuneInString(rest[i:]); unicode.IsDigit(r) {
			reach(i+size, extra[i]+1)
		}
	}
	digits := extra[len(rest)]
	return digits >= 0 && digits <= maxExtra && digits < utf8.RuneCountInString(rest)
}

func keepWordRunes(s string) string {
	return strings.Map(func(r rune) rune {
		if isWordRune(r) {
			return r
		}
		return -1
	}, s)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r)
}
