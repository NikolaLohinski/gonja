package integration_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("a negative subscript equal to minus the length", func() {
	// issue #135: the bound check used > instead of >=, so the first element was
	// reported as not found when the subscript was exactly -len(x).
	cases := []struct {
		template string
		want     string
	}{
		{`{{ [7][-1] }}`, "7"},
		{`{{ [7, 8][-2] }}`, "7"},
		{`{{ [1, 2, 3][-3] }}`, "1"},
		{`{{ "abc"[-3] }}`, "a"},
		{`{{ [7, 8][-1] }}`, "8"},
		{`{{ [1][0] }}`, "1"},
		{`{{ [1, 2, 3][-1] }}`, "3"},
		{`{% set days = [1] %}{{ days[-1] }}`, "1"},
		{`{{ ([1, 2] | first == 1) }}`, "True"},
	}
	for _, c := range cases {
		c := c
		It("renders "+c.template, func() {
			Expect(renderTemplate(c.template, nil)).To(Equal(c.want))
		})
	}

	It("still renders nothing for a subscript past the far end", func() {
		// Out of range stays undefined, as on master. This also catches an
		// over-eager fix such as wrapping the subscript around with a modulo.
		for _, template := range []string{`{{ [7][-2] }}`, `{{ [1, 2][-3] }}`, `{{ [1, 2, 3][-4] }}`, `{{ "ab"[-3] }}`} {
			Expect(renderTemplate(template, nil)).To(Equal(""), template)
		}
	})
})
