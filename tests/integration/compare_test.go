package integration_test

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("chained comparisons", func() {
	const issue = `{% if 0 < n < 10 %}in{% else %}out{% endif %}`

	DescribeTable("issue #124 renders like Jinja",
		func(n int, want string) {
			Expect(renderTemplate(issue, map[string]any{"n": n})).To(Equal(want))
		},
		Entry("n = 20", 20, "out"),
		Entry("n = 5", 5, "in"),
		Entry("n = 0", 0, "out"),
		Entry("n = 10", 10, "out"),
		Entry("n = -1", -1, "out"),
	)

	DescribeTable("compares each adjacent pair",
		func(source, want string) {
			Expect(renderTemplate(source, nil)).To(Equal(want))
		},
		Entry("1 < 2 < 3", `{{ 1 < 2 < 3 }}`, "True"),
		Entry("1 < 3 > 2", `{{ 1 < 3 > 2 }}`, "True"),
		Entry("1 == 1 == 1", `{{ 1 == 1 == 1 }}`, "True"),
		Entry("1 == 1 == 2", `{{ 1 == 1 == 2 }}`, "False"),
		Entry("4 < 2 < 3", `{{ 4 < 2 < 3 }}`, "False"),
		Entry("1 < 2 != 3", `{{ 1 < 2 != 3 }}`, "True"),
		Entry("mixed chain", `{{ 1 < 2 == 2 <= 2 != 3 > 0 }}`, "True"),
		Entry("string chain", `{{ "a" < "b" < "c" }}`, "True"),
		Entry("failing string chain", `{{ "a" < "c" < "b" }}`, "False"),
		Entry("float chain", `{{ 1.0 < 2.5 < 3 }}`, "True"),
		Entry("mixed number chain", `{{ 1 < 2 == 2.0 }}`, "True"),
		Entry("failing float chain", `{{ 1.0 < 2 < 1.5 }}`, "False"),
		Entry("negative operands", `{{ -1 < 0 < 1 }}`, "True"),
		Entry("single comparison stays true", `{{ 1 < 2 }}`, "True"),
		Entry("single comparison stays false", `{{ 2 < 1 }}`, "False"),
		Entry("chain inside parentheses", `{{ (1 < 2 < 3) }}`, "True"),
		Entry("test applies to the chain result", `{{ 1 < 2 < 3 is boolean }}`, "True"),
		Entry("negation wraps the whole chain", `{{ not 4 < 2 < 3 }}`, "True"),
		Entry("and combines chains", `{{ 1 < 2 < 3 and 4 < 2 < 3 }}`, "False"),
	)

	It("does not treat a parenthesized comparison as a chain", func() {
		// 0 < 20 < 10 is false. (0 < 20) < 10 compares the boolean result and is true.
		Expect(renderTemplate(`{{ 0 < n < 10 }}`, map[string]any{"n": 20})).To(Equal("False"))
		Expect(renderTemplate(`{{ (0 < n) < 10 }}`, map[string]any{"n": 20})).To(Equal("True"))
		Expect(renderTemplate(`{% if (0 < n) < 10 %}in{% else %}out{% endif %}`, map[string]any{"n": 20})).To(Equal("in"))
		Expect(renderTemplate(`{% if (0 < n) < 10 %}in{% else %}out{% endif %}`, map[string]any{"n": 0})).To(Equal("in"))
	})

	It("evaluates the middle operand once and skips the tail after false", func() {
		var middle, tail int
		data := map[string]any{
			"middle": func() int {
				middle++
				return middle
			},
			"tail": func() int {
				tail++
				return 10
			},
		}
		// Once: 0 < 1 < 2. Twice: 0 < 1 and 2 < 2, which is false.
		Expect(renderTemplate(`{{ 0 < middle() < 2 }}`, data)).To(Equal("True"))
		Expect(middle).To(Equal(1))
		Expect(tail).To(Equal(0))

		middle, tail = 0, 0
		Expect(renderTemplate(`{{ 0 > middle() < tail() }}`, data)).To(Equal("False"))
		Expect(middle).To(Equal(1))
		Expect(tail).To(Equal(0))
	})

	It("does not evaluate a later operand after a false pair", func() {
		Expect(renderTemplate(`{{ 1 > 2 < (1 // 0) }}`, nil)).To(Equal("False"))
	})

	It("propagates errors from the first or middle operand", func() {
		boom := errors.New("boom")
		var tail int
		data := map[string]any{
			"boom": func() (int, error) { return 0, boom },
			"tail": func() int {
				tail++
				return 1
			},
		}
		_, err := renderTemplateError(`{{ boom() < 1 < tail() }}`, data)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("boom"))
		Expect(tail).To(Equal(0))

		tail = 0
		_, err = renderTemplateError(`{{ 1 < boom() < tail() }}`, data)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("boom"))
		Expect(tail).To(Equal(0))

		_, err = renderTemplateError(`{{ 1 < (1 // 0) < 3 }}`, nil)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Division by zero"))

		_, err = renderTemplateError(`{{ missing < 1 < 2 }}`, nil)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("undefined"))
	})
})
