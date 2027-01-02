// Package text breaks text into words, for the importer and for searches, which must agree.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Split lowercases text and breaks it into words the same way the index does. Accents are removed
// from Latin letters only: in other scripts the index keeps marked letters such as й, が and 한 whole.
func Split(text string) []string {
	var b strings.Builder
	for _, r := range norm.NFC.String(strings.ToLower(text)) {
		switch {
		case r >= 0x0300 && r <= 0x036F: // an accent that does not combine with its letter
		case unicode.Is(unicode.Latin, r):
			base, _ := utf8.DecodeRuneInString(norm.NFD.String(string(r)))
			b.WriteRune(base)
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

// Key is text as its words alone, so that titles differing only in case, accents or punctuation
// have the same one.
func Key(text string) string { return strings.Join(Split(text), " ") }
