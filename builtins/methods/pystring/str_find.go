package pystring

import (
	"strings"
	"unicode/utf8"
)

// Find returns the lowest index in the string where substring sub is found within the slice [start:end].
// Optional arguments start and end are interpreted as in slice notation.
// Returns -1 if sub is not found.
func Find(s, subStr string, start, end *int) int {
	return searchIndex(s, subStr, start, end, strings.Index)
}

// Python search bounds and results are character indices in the original
// string. Go's string searches return byte offsets within the search window.
func searchIndex(s, sub string, start, end *int, search func(string, string) int) int {
	base := 0
	if (start != nil && *start != 0) || (end != nil && *end < len(s)) {
		n := utf8.RuneCountInString(s)
		i, j, err := indexBounds(n, start, end)
		if err != nil {
			return -1
		}
		base = i
		if n == len(s) {
			s = s[i:j]
		} else {
			s = string([]rune(s)[i:j])
		}
	}
	pos := search(s, sub)
	if pos < 0 {
		return -1
	}
	return base + utf8.RuneCountInString(s[:pos])
}

// Find returns the lowest index in the string where substring sub is found within the slice [start:end].
// Optional arguments start and end are interpreted as in slice notation.
// Returns -1 if sub is not found.
func (pys PyString) Find(substr PyString, start, end *int) int {
	return Find(string(pys), string(substr), start, end)
}
