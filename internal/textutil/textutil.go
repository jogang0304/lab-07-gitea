// Package textutil contains small text helpers for note titles.
package textutil

import (
	"strings"
	"unicode"
)

// Ellipsis is appended to a truncated string.
const Ellipsis = "..."

// Truncate shortens s to at most limit runes.
// A shortened string ends with Ellipsis, which counts towards limit.
// Strings that already fit are returned unchanged.
func Truncate(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	keep := limit - len(Ellipsis)
	if keep <= 0 {
		return Ellipsis[:limit]
	}
	return string(runes[:keep]) + Ellipsis
}

// Slug turns a title into a lowercase URL-friendly identifier.
// Letters and digits of any script are kept, every other run of characters becomes a single "-".
func Slug(title string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
			continue
		}
		pendingDash = true
	}
	return b.String()
}
