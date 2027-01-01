package integration_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Dict methods", func() {
	It("values() returns list of values", func() {
		result := renderTemplate(`{% set d = {"a":1,"b":2} %}{{ d.values() }}`, nil)
		Expect(result).To(Equal("[1, 2]"))
	})

	It("keys() returns sorted list of keys", func() {
		result := renderTemplate(`{% set d = {"a":1,"b":2} %}{{ d.keys() }}`, nil)
		Expect(result).To(Equal("['a', 'b']"))
	})

	It("items() returns list of key/value pairs", func() {
		result := renderTemplate(`{% set d = {"a":1,"b":2} %}{{ d.items() }}`, nil)
		Expect(strings.Contains(result, "'a'")).To(BeTrue())
		Expect(strings.Contains(result, "1")).To(BeTrue())
		Expect(strings.Contains(result, "'b'")).To(BeTrue())
		Expect(strings.Contains(result, "2")).To(BeTrue())
	})

	Context("get()", func() {
		It("returns existing value", func() {
			result := renderTemplate(`{% set d = {"a":1} %}{{ d.get("a", 0) }}`, nil)
			Expect(result).To(Equal("1"))
		})

		It("returns default for missing key", func() {
			result := renderTemplate(`{% set d = {"a":1} %}{{ d.get("missing", 99) }}`, nil)
			Expect(result).To(Equal("99"))
		})
	})

	It("pop() removes and returns the value", func() {
		result := renderTemplate(`{% set d = {"a":1,"b":2} %}{{ d.pop("a") }}|{{ d.keys() }}`, nil)
		Expect(result).To(Equal("1|['b']"))
	})

	It("setdefault() sets and returns default when key missing", func() {
		result := renderTemplate(`{% set d = {} %}{{ d.setdefault("x", 5) }}|{{ d.get("x", 0) }}`, nil)
		Expect(result).To(Equal("5|5"))
	})

	It("update() merges kwargs into the dict", func() {
		result := renderTemplate(`{% set d = {"a":1} %}{% do d.update(b=2, c=3) %}{{ d.keys() }}`, nil)
		Expect(result).To(Equal("['a', 'b', 'c']"))
	})
})

var _ = DescribeTable("changes made by list and dict methods",
	func(template, expected string) {
		users := []any{
			map[string]any{"name": "ann", "team": "red"},
			map[string]any{"name": "bob", "team": "blue"},
			map[string]any{"name": "cid", "team": "red"},
		}
		data := map[string]any{"numbers": []any{1, 2}, "options": map[string]any{"b": 1, "a": 2}, "users": users}
		Expect(renderTemplate(template, data)).To(Equal(expected))
		// The caller may share its data between templates
		Expect(data["numbers"]).To(Equal([]any{1, 2}))
		Expect(data["options"]).To(Equal(map[string]any{"b": 1, "a": 2}))
		Expect(users[0]).To(Equal(map[string]any{"name": "ann", "team": "red"}))
	},
	Entry("append() in a for loop", `{% set x = [0] %}{% for n in numbers %}{% set _ = x.append(n) %}{% endfor %}{{ x }}`, "[0, 1, 2]"),
	Entry("append() in a nested for loop", `{% set x = [] %}{% for n in numbers %}{% for m in numbers %}{% do x.append(n * m) %}{% endfor %}{% endfor %}{{ x }}`, "[1, 2, 2, 4]"),
	Entry("append() in with", `{% set x = [0] %}{% with y = 1 %}{% do x.append(y) %}{% endwith %}{{ x }}`, "[0, 1]"),
	Entry("append() in a macro", `{% set x = [0] %}{% macro add(n) %}{% do x.append(n) %}{% endmacro %}{{ add(1) }}{{ x }}`, "[0, 1]"),
	Entry("append() to a list of the caller", `{% for n in range(2) %}{% do numbers.append(n) %}{% endfor %}{{ numbers }}`, "[1, 2, 0, 1]"),
	Entry("append() to a list in a namespace", `{% set ns = namespace(x=[]) %}{% for n in numbers %}{% do ns.x.append(n) %}{% endfor %}{{ ns.x }}`, "[1, 2]"),
	Entry("append() to a list of the loop", `{% for n in numbers %}{% set x = [] %}{% do x.append(n) %}{{ x }}{% endfor %}{{ x is defined }}`, "[1][2]False"),
	Entry("update() in a for loop", `{% set x = {} %}{% for u in users %}{% do x.update({u.name: u.team}) %}{% endfor %}{{ x }}`, "{'ann': 'red', 'bob': 'blue', 'cid': 'red'}"),
	Entry("update() replaces values", `{% set x = {"a": 1, "b": 2} %}{% do x.update({"a": 3}, c=none) %}{{ x }}`, "{'a': 3, 'b': 2, 'c': None}"),
	Entry("update() with pairs", `{% set x = {"a": 1} %}{% do x.update([["b", 2]]) %}{{ x }}`, "{'a': 1, 'b': 2}"),
	Entry("update() of a nested dict", `{% set x = {"y": {"a": 1}} %}{% do x.y.update(b=2) %}{{ x }}`, "{'y': {'a': 1, 'b': 2}}"),
	Entry("update() of a dict with two names", `{% set x = {} %}{% set y = x %}{% do y.update(a=1) %}{{ x }}`, "{'a': 1}"),
	Entry("update() of a dict of the caller", `{% do options.update(c=3) %}{{ options }}{{ options.c }}{{ options|length }}`, "{'a': 2, 'b': 1, 'c': 3}33"),
	Entry("update() of a loop variable", `{% for u in users %}{% do u.update(n=loop.index) %}{{ u.name }}{{ u.n }}{% endfor %}`, "ann1bob2cid3"),
	Entry("pop()", `{% set x = {"a": 1, "b": 2} %}{{ x.pop("a") }}{{ x.pop("a", 5) }}{{ x }}`, "15{'b': 2}"),
	Entry("pop() from a dict of the caller", `{{ options.pop("a") }}{{ options }}`, "2{'b': 1}"),
	Entry("setdefault() to group items", `{% set x = {} %}{% for u in users %}{% do x.setdefault(u.team, []).append(u.name) %}{% endfor %}{{ x }}`, "{'red': ['ann', 'cid'], 'blue': ['bob']}"),
	Entry("setdefault() keeps an existing value", `{% set x = {"a": 1} %}{{ x.setdefault("a", 2) }}{{ x }}`, "1{'a': 1}"),
	Entry("clear()", `{% set x = {"a": 1} %}{% do x.clear() %}{{ x }}{{ x|length }}`, "{}0"),
)
