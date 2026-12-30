package reason

import (
	"strings"
	"unicode/utf8"
)

// Wrap parte un texto en líneas de como mucho n caracteres, sin cortar palabras.
func Wrap(s string, n int) string {
	var b strings.Builder
	col := 0
	for i, w := range strings.Fields(s) {
		l := utf8.RuneCountInString(w)
		if i > 0 {
			if col+1+l > n {
				b.WriteString("\r\n")
				col = 0
			} else {
				b.WriteByte(' ')
				col++
			}
		}
		b.WriteString(w)
		col += l
	}
	return b.String()
}
