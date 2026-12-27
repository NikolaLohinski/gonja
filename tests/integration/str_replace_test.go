package integration_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("the str.replace method", func() {
	for _, testCase := range []struct {
		template string
		want     string
	}{
		{template: `{{ "banana".replace("a", "o") }}`, want: "bonono"},
		{template: `{{ "banana".replace("an", "") }}`, want: "ba"},
		{template: `{{ "banana".replace("x", "o") }}`, want: "banana"},
		{template: `{{ "banana".replace("a", "o").upper() }}`, want: "BONONO"},
		{template: `{{ "banana".replace("a", "o", -1) }}`, want: "bonono"},
		{template: `{{ "banana".replace("a", "o", 0) }}`, want: "banana"},
		{template: `{{ "banana".replace("a", "o", 2) }}`, want: "bonona"},
	} {
		testCase := testCase
		It("renders "+testCase.template, func() {
			result, err := renderTemplateError(testCase.template, nil)
			Expect(err).To(BeNil())
			Expect(result).To(Equal(testCase.want))
		})
	}

	for template, message := range map[string]string{
		`{{ "banana".replace() }}`:    "missing required 1st positional argument 'old'",
		`{{ "banana".replace("a") }}`: "missing required 2nd positional argument 'new'",
	} {
		template, message := template, message
		It("rejects "+template, func() {
			_, err := renderTemplateError(template, nil)
			Expect(err).To(MatchError(ContainSubstring(message)))
		})
	}
})
