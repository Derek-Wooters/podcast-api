package search

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// split lowercases text and breaks it into words the same way the index does. Accents are removed
// from Latin letters only: in other scripts the index keeps marked letters such as й, が and 한 whole.
func split(text string) []string {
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

// phraseAt returns where words appear in order in text, or -1. The last word may be a prefix.
func phraseAt(text, words []string) int {
	last := len(words) - 1
	for i := 0; i+last < len(text); i++ {
		if slices.Equal(text[i:i+last], words[:last]) && strings.HasPrefix(text[i+last], words[last]) {
			return i
		}
	}
	return -1
}

func containsAll(text, words []string) bool {
	for i, w := range words {
		prefix := i == len(words)-1
		if !slices.ContainsFunc(text, func(t string) bool {
			return t == w || prefix && strings.HasPrefix(t, w)
		}) {
			return false
		}
	}
	return true
}

// relevance says how well the words match, judged by the best field they appear in.
func relevance(sh Show, words []string) float64 {
	title, author := split(sh.Title), split(sh.Author)
	best := 4.0 // matched, but only as scattered words

	switch at := phraseAt(title, words); {
	case at == 0 && len(title) == len(words):
		best = 50
	case at == 0:
		best = 40
	case at > 0:
		best = 30
	case containsAll(title, words):
		best = 22
	}
	switch {
	case phraseAt(author, words) >= 0:
		best = max(best, 30)
	case containsAll(append(slices.Clone(title), author...), words):
		best = max(best, 18)
	}
	switch at := phraseAt(split(sh.Description), words); {
	case at >= 0 && at < 5:
		best = max(best, 20) // a show that opens with the name is usually about it
	case at >= 0:
		best = max(best, 14)
	}
	return best
}

// quality says how likely a show is to be wanted, whatever the query.
func quality(sh Show, now time.Time) float64 {
	q := 5 * float64(min(sh.Popularity, 10))

	switch age := now.Sub(sh.NewestItem); {
	case age < 90*24*time.Hour:
		q += 20
	case age < 365*24*time.Hour:
		q += 14
	case age < 3*365*24*time.Hour:
		q += 6
	}
	return q + min(8*math.Log10(float64(max(sh.Episodes, 0))+1), 24)
}

func score(sh Show, words []string, now time.Time) float64 {
	return relevance(sh, words) + quality(sh, now)
}
