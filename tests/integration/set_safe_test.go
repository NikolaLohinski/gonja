package integration_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/exec"
)

var _ = Context("set and safe strings", func() {
	render := func(source string) string {
		template, err := gonja.FromString(source)
		Expect(err).ToNot(HaveOccurred())
		result, err := template.ExecuteToString(exec.NewContext(map[string]interface{}{"input": "<x>"}))
		Expect(err).ToNot(HaveOccurred())
		return result
	}

	It("does not escape a captured block a second time", func() {
		Expect(render(`{% autoescape true %}{% set v %}<i>{{ input }}</i>{% endset %}{{ v }}{% endautoescape %}`)).
			To(Equal(`<i>&lt;x&gt;</i>`))
	})
	It("keeps a safe string safe", func() {
		Expect(render(`{% autoescape true %}{% set v = "<b>"|safe %}{{ v }}{{ v.strip() }}{{ v }}{% endautoescape %}`)).
			To(HavePrefix(`<b>`))
		Expect(render(`{% autoescape true %}{% set v = "<b>"|safe %}{% set w = v %}{{ v.startswith("<") }}{{ w }}{{ v }}{% endautoescape %}`)).
			To(Equal(`True<b><b>`))
	})
	It("still escapes a block captured without autoescaping", func() {
		Expect(render(`{% set v %}{{ input }}{% endset %}{% autoescape true %}{{ v }}{% endautoescape %}`)).
			To(Equal(`&lt;x&gt;`))
	})
})
