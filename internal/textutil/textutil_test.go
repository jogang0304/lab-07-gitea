package textutil

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{name: "empty", in: "", max: 40, want: ""},
		{name: "short ascii", in: "Buy milk", max: 40, want: "Buy milk"},
		{name: "exactly max ascii", in: strings.Repeat("a", 40), max: 40, want: strings.Repeat("a", 40)},
		{name: "long ascii", in: strings.Repeat("a", 41), max: 40, want: strings.Repeat("a", 37) + "..."},
		{name: "short cyrillic", in: "Купить молоко и хлеб к ужину", max: 40, want: "Купить молоко и хлеб к ужину"},
		{name: "exactly max cyrillic", in: strings.Repeat("ж", 40), max: 40, want: strings.Repeat("ж", 40)},
		{name: "long cyrillic", in: "Подготовить отчёт по инцидентам за третий квартал", max: 40, want: "Подготовить отчёт по инцидентам за тр..."},
		{name: "emoji", in: "Release 🚀🚀🚀", max: 10, want: "Release..."},
		{name: "max shorter than ellipsis", in: "abcdef", max: 2, want: ".."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Truncate(tt.in, tt.max)
			if got != tt.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("Truncate(%q, %d) returned a malformed string %q", tt.in, tt.max, got)
			}
			if n := utf8.RuneCountInString(got); n > tt.max {
				t.Errorf("Truncate(%q, %d) has %d characters, want at most %d", tt.in, tt.max, n, tt.max)
			}
		})
	}
}

func TestSlug(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: ""},
		{in: "Hello World", want: "hello-world"},
		{in: "  Go 1.27: what's new?  ", want: "go-1-27-what-s-new"},
		{in: "Купить молоко", want: "купить-молоко"},
		{in: "CI/CD -- pipeline", want: "ci-cd-pipeline"},
		{in: "!!!", want: ""},
	}
	for _, tt := range tests {
		if got := Slug(tt.in); got != tt.want {
			t.Errorf("Slug(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
