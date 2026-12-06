package pystring

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RSplit returns a list of the words in the string, using sep as the delimiter string.
// If maxsplit is given, at most maxsplit splits are done, the rightmost ones.
// If sep is not specified or None, any whitespace string is a separator. Except
// for splitting from the right, rsplit() behaves like split() which is described
// in detail below.
func RSplit(s string, delim string, maxSplit int) []string {
	if delim == "" {
		return rsplitWhitespace(s, maxSplit)
	}
	if maxSplit == 0 || maxSplit == 1 {
		return []string{s}
	}
	if maxSplit < 0 {
		return strings.Split(s, delim)
	}

	if possibleSplits := Count(s, delim, nil, nil) + 1; possibleSplits <= maxSplit {
		maxSplit = possibleSplits
	}
	res := make([]string, maxSplit)
	for i := maxSplit - 1; i >= 0; i-- {
		idx := strings.LastIndex(s, delim)
		if idx == -1 {
			res[i] = s
			break
		}

		res[i] = s[idx+1:]
		s = s[:idx]
	}
	return res
}

// rsplitWhitespace splits like Python's rsplit with sep=None: runs of whitespace
// are one separator, and at most maxSplit splits are made from the right. The
// part left over keeps its leading whitespace.
func rsplitWhitespace(s string, maxSplit int) []string {
	var res []string
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	for maxSplit != 0 && s != "" {
		i := strings.LastIndexFunc(s, unicode.IsSpace)
		if i < 0 {
			break
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		res = append(res, s[i+size:])
		s = strings.TrimRightFunc(s[:i], unicode.IsSpace)
		maxSplit--
	}
	if s != "" {
		res = append(res, s)
	}
	slices.Reverse(res)
	return res
}

// RSplit returns a list of the words in the string, using sep as the delimiter string.
// If maxsplit is given, at most maxsplit splits are done, the rightmost ones.
// If sep is not specified or None, any whitespace string is a separator. Except
// for splitting from the right, rsplit() behaves like split() which is described
// in detail below.
func (pys PyString) RSplit(delim string, maxSplit int) []PyString {
	m := RSplit(string(pys), delim, maxSplit)
	resMap := make([]PyString, len(m))
	for i, v := range m {
		resMap[i] = PyString(v)
	}
	return resMap
}
