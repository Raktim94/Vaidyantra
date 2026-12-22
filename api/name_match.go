package main

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// nameMatch is deliberately only a prompt for human review, never proof that
// two patients are the same person. A missing name cannot match anything.
func nameMatch(left, right string, sameBirthDate bool) bool {
	l, r := nameKey(left), nameKey(right)
	if l == "" || r == "" {
		return false
	}
	if l == r {
		return true
	}
	// Cross-script equivalents only add candidates for human review.
	leftRoman, rightRoman := bengaliRomanKey(left), bengaliRomanKey(right)
	if leftRoman != "" && rightRoman != "" && similarNameKeys(leftRoman, rightRoman) {
		return true
	}
	if roman := leftRoman; roman != "" && similarNameKeys(roman, r) {
		return true
	}
	if roman := rightRoman; roman != "" && similarNameKeys(roman, l) {
		return true
	}
	if sameBirthDate && strings.Fields(l)[0] == strings.Fields(r)[0] {
		return true
	}
	return similarNameKeys(l, r)
}

// similarNameKeys only identifies candidates; callers must never merge charts.
func similarNameKeys(l, r string) bool {
	if l == "" || r == "" {
		return false
	}
	if l == r {
		return true
	}
	// Compare the full name to avoid combining people solely on a shared surname.
	// Allow two edits when the longer name has at least eight characters.
	a, b := []rune(strings.ReplaceAll(l, " ", "")), []rune(strings.ReplaceAll(r, " ", ""))
	limit := 1
	if len(a) >= 8 || len(b) >= 8 {
		limit = 2
	}
	if len(a) < 4 || len(b) < 4 || len(a)-len(b) > limit || len(b)-len(a) > limit {
		return false
	}
	prev := make([]int, len(b)+1)
	var prevPrev []int
	for j := range prev {
		prev[j] = j
	}
	for i, x := range a {
		next := make([]int, len(b)+1)
		next[0] = i + 1
		for j, y := range b {
			cost := 0
			if x != y {
				cost = 1
			}
			next[j+1] = min(prev[j+1]+1, next[j]+1, prev[j]+cost)
			if i > 0 && j > 0 && a[i] == b[j-1] && a[i-1] == b[j] {
				next[j+1] = min(next[j+1], prevPrev[j-1]+1)
			}
		}
		prevPrev = prev
		prev = next
	}
	return prev[len(b)] <= limit
}

func nameKey(s string) string {
	var b strings.Builder
	latin := false
	hasBase := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.M, r):
			// Latin accents can be omitted in spelling variants. Marks in other
			// scripts can represent vowels or other distinct sounds and must stay.
			if !latin {
				b.WriteRune(r)
			}
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			hasBase = true
			latin = unicode.Is(unicode.Latin, r)
		default:
			b.WriteByte(' ')
			latin = false
		}
	}
	if !hasBase {
		return ""
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// bengaliRomanKey produces a deliberately limited review key, not an identity
// assertion. Unknown characters make the key unavailable instead of silently
// dropping part of a name. Spelling conventions and regional pronunciation
// vary, so a non-match must never be treated as proof of distinct identity.
func bengaliRomanKey(s string) string {
	consonants := map[rune]string{'ক': "k", 'খ': "kh", 'গ': "g", 'ঘ': "gh", 'ঙ': "ng", 'চ': "ch", 'ছ': "chh", 'জ': "j", 'ঝ': "jh", 'ঞ': "n", 'ট': "t", 'ঠ': "th", 'ড': "d", 'ঢ': "dh", 'ড়': "r", 'ঢ়': "rh", 'ণ': "n", 'ত': "t", 'থ': "th", 'দ': "d", 'ধ': "dh", 'ন': "n", 'প': "p", 'ফ': "ph", 'ব': "b", 'ভ': "bh", 'ম': "m", 'য': "y", 'য়': "y", 'র': "r", 'ল': "l", 'শ': "sh", 'ষ': "sh", 'স': "s", 'হ': "h"}
	vowels := map[rune]string{'অ': "a", 'আ': "a", 'ই': "i", 'ঈ': "i", 'উ': "u", 'ঊ': "u", 'ঋ': "ri", 'এ': "e", 'ঐ': "oi", 'ও': "o", 'ঔ': "ou"}
	marks := map[rune]string{'া': "a", 'ি': "i", 'ী': "i", 'ু': "u", 'ূ': "u", 'ৃ': "ri", 'ে': "e", 'ৈ': "oi", 'ো': "o", 'ৌ': "ou"}
	var out strings.Builder
	pending := false
	flush := func() {
		if pending {
			out.WriteByte('a')
			pending = false
		}
	}
	// Unicode NFC keeps these Bengali nukta letters decomposed. Restore them
	// for the review mapping without dropping the pronunciation distinction.
	text := strings.NewReplacer("ড়", "ড়", "ঢ়", "ঢ়", "য়", "য়").Replace(norm.NFC.String(strings.ToLower(s)))
	for _, r := range text {
		if c, ok := consonants[r]; ok {
			flush()
			out.WriteString(c)
			pending = true
			continue
		}
		if v, ok := vowels[r]; ok {
			flush()
			out.WriteString(v)
			continue
		}
		if v, ok := marks[r]; ok {
			if !pending {
				return ""
			}
			pending = false
			out.WriteString(v)
			continue
		}
		switch {
		case r == '়':
			if !pending {
				return ""
			}
		case r == '্':
			if !pending {
				return ""
			}
			pending = false
		case r == 'ং' || r == 'ঁ':
			flush()
			out.WriteByte('n')
		case unicode.IsSpace(r) || unicode.IsPunct(r):
			pending = false // final inherent vowel is commonly omitted
			out.WriteByte(' ')
		default:
			return ""
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}
