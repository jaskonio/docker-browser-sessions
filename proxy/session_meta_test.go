package proxy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitiseHeaderValue(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "ASCII under limit unchanged",
			in:   "simple-value",
			want: "simple-value",
		},
		{
			name: "empty string returns empty",
			in:   "",
			want: "",
		},
		{
			name: "CRLF injection stripped",
			in:   "legit\r\nX-Injected: evil",
			want: "legitX-Injected: evil",
		},
		{
			name: "tab stripped",
			in:   "value\twith\ttabs",
			want: "valuewithtabs",
		},
		{
			name: "ASCII over 256 chars truncated at 256 runes",
			in:   strings.Repeat("a", 300),
			want: strings.Repeat("a", maxHeaderLen),
		},
		{
			name: "multibyte UTF-8 truncated at 256 runes not bytes",
			// Each emoji is 4 bytes; 260 emojis = 1040 bytes.
			// Should be truncated to exactly 256 runes (256 emojis).
			in:   strings.Repeat("😀", 260),
			want: strings.Repeat("😀", maxHeaderLen),
		},
		{
			name: "CJK characters count as one rune each",
			in:   strings.Repeat("中", 260),
			want: strings.Repeat("中", maxHeaderLen),
		},
		{
			name: "mixed control and printable — control stripped first, then truncate",
			// 10 control chars + 300 'x' → strip controls → 300 'x' → truncate to 256.
			in:   strings.Repeat("\x01", 10) + strings.Repeat("x", 300),
			want: strings.Repeat("x", maxHeaderLen),
		},
		{
			name: "printable space preserved",
			in:   "hello world",
			want: "hello world",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := sanitiseHeaderValue(tc.in)
			assert.Equal(t, tc.want, got)
		})
	}
}
