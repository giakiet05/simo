// Package fold compares text without case or Vietnamese accents.
package fold

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// String lowers the text and removes accents: "Cơm Gà Đỏ" becomes "com ga do".
func String(text string) string {
	var builder strings.Builder
	for _, char := range norm.NFD.String(strings.ToLower(text)) {
		switch {
		case unicode.Is(unicode.Mn, char):
		case char == 'đ':
			builder.WriteByte('d')
		default:
			builder.WriteRune(char)
		}
	}
	return builder.String()
}
