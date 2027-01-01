package pystring

import (
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SplitLines", func() {
	tests := []struct {
		input    string
		keepends bool
		expected []string
	}{
		{
			input:    "",
			keepends: false,
			expected: []string{},
		},
		{
			input:    "\n",
			keepends: false,
			expected: []string{""},
		},
		{
			input:    "\na\n",
			keepends: false,
			expected: []string{"", "a"},
		},
		{
			input:    "Line 1\nLine 2\nLine 3",
			keepends: false,
			expected: []string{"Line 1", "Line 2", "Line 3"},
		},
		{
			input:    "Line 1\r\nLine 2\r\nLine 3",
			keepends: false,
			expected: []string{"Line 1", "Line 2", "Line 3"},
		},
		{
			input:    "Line 1\r\nLine 2\r\nLine 3\r\n",
			keepends: true,
			expected: []string{"Line 1\r\n", "Line 2\r\n", "Line 3\r\n"},
		},
		{
			input:    "Line 1\n\rLine 2\n\rLine 3",
			keepends: false,
			expected: []string{"Line 1", "", "Line 2", "", "Line 3"},
		},
		{
			input:    "Line 1\rLine 2\rLine 3",
			keepends: true,
			expected: []string{"Line 1\r", "Line 2\r", "Line 3"},
		},
		{
			input:    "a\u0085b\u2028c\u2029",
			keepends: false,
			expected: []string{"a", "b", "c"},
		},
		{
			input:    "a\u0085b\u2028c\u2029",
			keepends: true,
			expected: []string{"a\u0085", "b\u2028", "c\u2029"},
		},
	}

	for _, test := range tests {
		It(fmt.Sprintf("For input %q with keepends %v, should return %v", test.input, test.keepends, test.expected), func() {
			Expect(SplitLines(test.input, test.keepends)).To(Equal(test.expected))
		})
	}
})
