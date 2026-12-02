package integration_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("namespace() global", func() {
	It("should allow mutation across a for-loop", func() {
		// Classic Jinja2 idiom: use namespace() so that {% set ns.x = ... %}
		// inside a loop persists after the loop ends.
		result := renderTemplate(
			`{% set ns = namespace(x=0) %}{% for i in [1,2,3,4] %}{% set ns.x = ns.x + i %}{% endfor %}{{ ns.x }}`,
			nil)
		Expect(result).To(Equal("10"))
	})

	It("should copy a positional mapping before applying keyword arguments", func() {
		// Jinja2 TestSet.test_init_namespace.
		result := renderTemplate(
			`{% set ns = namespace(d, self=37) %}{% set ns.b = 42 %}{{ ns.a }}|{{ ns.self }}|{{ ns.b }}`,
			map[string]any{"d": map[string]any{"a": 13}},
		)
		Expect(result).To(Equal("13|37|42"))
	})

	It("should let a keyword argument override a key from the positional mapping", func() {
		result := renderTemplate(
			`{% set ns = namespace({"a": 1, "b": 2}, b=9) %}{{ ns.a }}|{{ ns.b }}`,
			nil,
		)
		Expect(result).To(Equal("1|9"))
	})

	It("should copy a list of pairs and let a keyword argument override", func() {
		result := renderTemplate(
			`{% set ns = namespace([["a", 1], ["b", 2]], b=9) %}{{ ns.a }}|{{ ns.b }}`,
			nil,
		)
		Expect(result).To(Equal("1|9"))
	})

	It("should accept an empty list of pairs", func() {
		result := renderTemplate(`{{ namespace([]) }}`, nil)
		Expect(result).To(Equal("{}"))
	})

	It("should accept an empty string the way dict('') does", func() {
		result := renderTemplate(`{{ namespace("") }}`, nil)
		Expect(result).To(Equal("{}"))
	})

	It("should reject more than one positional argument", func() {
		_, err := renderTemplateError(`{% set ns = namespace({"a": 1}, {"b": 2}) %}{{ ns.a }}`, nil)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("expected at most 1 positional argument, got 2"))
	})

	It("should reject a positional value that is neither a mapping nor pairs", func() {
		_, err := renderTemplateError(`{% set ns = namespace(1) %}{{ ns }}`, nil)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("expected a mapping or a sequence of key/value pairs"))
	})
})
