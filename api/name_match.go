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
	if sameBirthDate && strings.Fields(l)[0] == strings.Fields(r)[0] {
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
		}
		prev = next
	}
	return prev[len(b)] <= limit
}

func nameKey(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r): // ignore accents, not letters
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
