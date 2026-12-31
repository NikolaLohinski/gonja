package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("template imports", func() {
	var (
		cfg   *config.Config
		env   exec.Environment
		files map[string]string
	)
	BeforeEach(func() {
		cfg = gonja.DefaultConfig.Inherit()
		env = *gonja.DefaultEnvironment
		env.Context = env.Context.Inherit()
		files = map[string]string{}
	})
	render := func(source string, data map[string]any) (string, error) {
		files["/main"] = source
		t, err := exec.NewTemplate("/main", cfg, loaders.MustNewMemoryLoader(files), &env)
		if err != nil {
			return "", err
		}
		return t.ExecuteToString(exec.NewContext(data))
	}

	DescribeTable("binds macros to the module that defines them",
		func(source string) {
			files["/forms"] = `{% set prefix = "Good morning" %}` + "\n" +
				`{% macro greet(name) -%}{{ prefix }}, {{ name }}{%- endmacro -%}`
			out, err := render(source, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(out).To(Equal("<p>Good morning, my friend</p>"))
		},
		Entry("from import", `{% from "/forms" import greet -%}<p>{{ greet("my friend") }}</p>`),
		Entry("import as", `{% import "/forms" as m %}<p>{{ m.greet("my friend") }}</p>`),
	)

	It("runs module setup, keeps its output private and resolves late definitions", func() {
		files["/mod"] = `discard {{ "me" }}{% set prefix %}P{% endset %}` +
			`{% if true %}{% set suffix = "old" %}{% macro show(v=suffix) %}{{ helper(v) }}{% endmacro %}{% endif %}` +
			`{% set suffix = "new" %}{% macro helper(v) %}{{ prefix }}:{{ v }}{% endmacro %}`
		out, err := render(`{% set prefix = "outer" %}{% from "/mod" import show, prefix as p %}`+
			`{{ show() }}|{{ p }}|{{ prefix }}|{{ suffix is defined }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("P:new|P|outer|False"))
	})

	It("exports public definitions but keeps private helpers and nested imports local", func() {
		files["/leaf"] = `{% macro leaf() %}L{% endmacro %}`
		files["/mod"] = `{% set _value = "V" %}{% import "/leaf" as lib %}{% from "/leaf" import leaf %}` +
			`{% macro _helper() %}{{ lib.leaf() }}{{ leaf() }}{{ _value }}{% endmacro %}` +
			`{% macro public() %}{{ _helper() }}{% endmacro %}`
		out, err := render(`{% import "/mod" as m %}{% from "/mod" import public as _p, leaf %}`+
			`{{ _p() }}|{{ m._value is defined }}|{{ m._helper is defined }}|{{ m.lib is defined }}|{{ leaf is defined }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("LLV|False|False|False|False"))
	})

	It("rejects private source names at parse time", func() {
		files["/main"] = `{% from "/mod" import _private as public %}`
		_, err := exec.NewTemplate("/main", cfg, loaders.MustNewMemoryLoader(files), &env)
		Expect(err).To(MatchError(ContainSubstring("underscore")))
	})

	It("uses the last binding to decide which definitions to export", func() {
		files["/leaf"] = `{% set x = "leaf" %}`
		files["/part"] = `{% set y = "part" %}{% set other = "part" %}`
		files["/mod"] = `{% set x = "old" %}{% if true %}{% from "/leaf" import x, x as y %}{% endif %}` +
			`{% set y = "new" %}{% include "/part" %}{% macro show() %}{{ x }}|{{ other is defined }}{% endmacro %}`
		out, err := render(`{% import "/mod" as m %}{{ m.x is defined }}|{{ m.y }}|{{ m.show() }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("False|new|leaf|False"))
	})

	It("uses globals by default and snapshots caller bindings only with context", func() {
		env.Context.Set("site", "global")
		files["/leaf"] = `{% macro leaf() %}{{ site }}{% endmacro %}`
		files["/mod"] = `{% from "/leaf" import leaf %}{% macro show() %}{{ site }}:{{ request }}:{{ leaf() }}{% endmacro %}`
		out, err := render(`{% set site = "local" %}{% import "/mod" as m %}`+
			`{% from "/mod" import show as plain without context %}{% from "/mod" import show with context %}`+
			`{% set site = "later" %}{{ m.show() }}|{{ plain() }}|{{ show() }}|{{ m.site is defined }}`,
			map[string]any{"request": "R"})
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("global::global|global::global|local:R:global|False"))
	})

	It("retains the globals of a new environment derived from a running template", func() {
		files["/mod"] = `{% macro show() %}{{ site }}:{{ request }}{% endmacro %}`
		files["/sub"] = `{% from "/mod" import show %}{{ show() }}`
		env.Context.Set("render_sub", func(e *exec.Evaluator, _ *exec.VarArgs) (string, error) {
			sub := *e.Environment
			sub.Context = sub.Context.Inherit()
			sub.Context.Set("site", "sub")
			t, err := exec.NewTemplate("/sub", cfg, loaders.MustNewMemoryLoader(files), &sub)
			if err != nil {
				return "", err
			}
			return t.ExecuteToString(exec.NewContext(map[string]any{"request": "R"}))
		})
		out, err := render(`{{ render_sub() }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("sub:"))
	})

	It("isolates direct renderers with shared or inherited globals", func() {
		env.Context.Set("site", "global")
		files["/mod"] = `{% macro show() %}{{ site }}:{{ local }}:{{ request }}{% endmacro %}`
		files["/main"] = `{% set local = "before" %}{% from "/mod" import show %}{% import "/mod" as m with context %}` +
			`{% set local = "after" %}{{ show() }}|{{ m.show() }}`
		loader := loaders.MustNewMemoryLoader(files)
		t, err := exec.NewTemplate("/main", cfg, loader, &env)
		Expect(err).NotTo(HaveOccurred())
		var out strings.Builder
		Expect(exec.NewRenderer(&env, &out, cfg, loader, t).Execute()).To(Succeed())
		Expect(out.String()).To(Equal("global::|global:before:"))
		Expect(env.Context.Has("local")).To(BeFalse())

		out.Reset()
		child := env
		child.Context = env.Context.Inherit()
		child.Context.Set("request", "R")
		Expect(exec.NewRenderer(&child, &out, cfg, loader, t).Execute()).To(Succeed())
		Expect(out.String()).To(Equal("global::|global:before:R"))

		// Nil globals on the template's environment must not panic in direct NewRenderer.
		nilGlobalsEnv := env
		nilGlobalsEnv.Context = nil
		nilTpl, err := exec.NewTemplate("/main", cfg, loader, &nilGlobalsEnv)
		Expect(err).NotTo(HaveOccurred())
		out.Reset()
		Expect(exec.NewRenderer(&child, &out, cfg, loader, nilTpl).Execute()).To(Succeed())
		Expect(out.String()).To(Equal("::|global:before:R"))

		// Direct Renderer struct literals keep globals, isolation and per-render state.
		execLiteral := func(e *exec.Environment, l loaders.Loader, tpl *exec.Template) string {
			out.Reset()
			Expect((&exec.Renderer{
				Config: cfg.Inherit(), Environment: e, Loader: l,
				Template: tpl, RootNode: tpl.Root(), Output: &out,
			}).Execute()).To(Succeed())
			return out.String()
		}
		Expect(execLiteral(&env, loader, t)).To(Equal("global::|global:before:"))
		Expect(env.Context.Has("local")).To(BeFalse())

		files["/part"] = `{% from "/mod" import show %}{{ show() }}`
		files["/inc"] = `{% include "/part" %}`
		incLoader := loaders.MustNewMemoryLoader(files)
		incTpl, err := exec.NewTemplate("/inc", cfg, incLoader, &env)
		Expect(err).NotTo(HaveOccurred())
		incChild := env
		incChild.Context = env.Context.Inherit()
		Expect(execLiteral(&incChild, incLoader, incTpl)).To(Equal("global::"))

		otherEnv := *gonja.DefaultEnvironment
		otherEnv.Context = otherEnv.Context.Inherit()
		otherEnv.Context.Set("site", "other")
		otherTpl, err := exec.NewTemplate("/main", cfg, loader, &otherEnv)
		Expect(err).NotTo(HaveOccurred())
		sharedRenderEnv := *gonja.DefaultEnvironment
		sharedRenderEnv.Context = exec.EmptyContext()
		Expect(execLiteral(&sharedRenderEnv, loader, t)).To(Equal("global::|:before:"))
		Expect(execLiteral(&sharedRenderEnv, loader, otherTpl)).To(Equal("other::|:before:"))
	})

	It("isolates nested direct renderers from outer globals, module exports and import cycles", func() {
		files["/mod"] = `{% macro show() %}{{ site }}{% endmacro %}`
		files["/sub"] = `{% set leaked = "sub" %}{% from "/mod" import show %}{{ show() }}`
		files["/outer"] = `{% set got = render_sub() %}{% from "/mod" import show %}{% macro out() %}{{ got }}:{{ show() }}{% endmacro %}`
		files["/cycle"] = `{% set _ = render_sub() %}{% from "/cycle" import f %}{% macro f() %}x{% endmacro %}`
		loader := loaders.MustNewMemoryLoader(files)

		subEnv := *gonja.DefaultEnvironment
		subEnv.Context = subEnv.Context.Inherit()
		subEnv.Context.Set("site", "sub")
		subTpl, err := exec.NewTemplate("/sub", cfg, loader, &subEnv)
		Expect(err).NotTo(HaveOccurred())

		env.Context.Set("site", "main")
		env.Context.Set("render_sub", func(e *exec.Evaluator, _ *exec.VarArgs) (string, error) {
			var buf strings.Builder
			if err := exec.NewRenderer(e.Environment, &buf, e.Config, e.Loader, subTpl).Execute(); err != nil {
				return "", err
			}
			return buf.String(), nil
		})

		out, err := render(`{% import "/outer" as o %}{{ o.out() }}|{{ o.leaked is defined }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("sub:main|False"))

		_, err = render(`{% from "/cycle" import f %}{{ f() }}`, nil)
		Expect(err).To(MatchError(ContainSubstring("circular import")))
	})

	It("passes each call block only to its target, including repeated calls in nested scopes", func() {
		files["/mod"] = `{% set tag = "b" %}{% macro helper() %}{{ caller is defined }}{% endmacro %}` +
			`{% macro wrap(x) %}<{{ tag }}>{{ x }}:{{ caller() }}</{{ tag }}>{% endmacro %}`
		out, err := render(`{% from "/mod" import wrap, helper %}{% import "/mod" as m with context %}`+
			`{% for v in [1,2] %}{% call wrap(helper()) %}{% call m.wrap(v) %}X{% endcall %}{% endcall %}{% endfor %}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("<b>False:<b>1:X</b></b><b>False:<b>2:X</b></b>"))
	})

	It("preserves ordinary keyword arguments named caller", func() {
		files["/mod"] = `{% macro show(**kw) %}{{ kw.caller }}{% endmacro %}`
		out, err := render(`{% from "/mod" import show %}{{ show(caller="ordinary") }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("ordinary"))
	})

	It("keeps block and call helpers out of with-context imports without hiding user super", func() {
		files["/base"] = `[{% block b %}base{% endblock %}]`
		files["/mod"] = `{% macro show() %}{{ super is defined }}:{{ caller is defined }}:{{ self.b is defined }}{% endmacro %}`
		out, err := render(`{% extends "/base" %}{% block b %}{% macro wrap() %}`+
			`{% from "/mod" import show with context %}{{ show() }}:{{ caller() }}{% endmacro %}`+
			`{% call wrap() %}body{% endcall %}{% endblock %}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("[False:False:False:body]"))

		files["/mod"] = `{% macro show() %}{{ super is defined }}:{{ super }}{% endmacro %}`
		out, err = render(`{% extends "/base" %}{% set super = "user" %}{% block b %}`+
			`{% from "/mod" import show with context %}{{ show() }}|{% set super = "local" %}`+
			`{% from "/mod" import show as inner with context %}{{ inner() }}{% endblock %}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("[True:user|True:local]"))
	})

	It("distinguishes missing exports from None and unexecuted definitions", func() {
		files["/mod"] = `{% set present = None %}{% if false %}{% macro hidden() %}x{% endmacro %}{% endif %}`
		out, err := render(`{% from "/mod" import present, hidden, missing %}`+
			`{{ present is none }}|{{ present is defined }}|{{ hidden is defined }}|{{ missing is defined }}`, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("True|True|False|False"))
		_, err = render(`{% from "/mod" import missing %}{{ missing() }}`, nil)
		Expect(err).To(HaveOccurred())
	})

	It("checks strict undefined paths before invoking the loader", func() {
		cfg.StrictUndefined = true
		_, err := render(`{% import missing_path as m %}`, nil)
		Expect(err).To(MatchError(ContainSubstring("missing_path is undefined")))
	})

	It("preserves globals through includes without leaking caller data to imports", func() {
		cfg.StrictUndefined = true
		files["/mod"] = `{% macro show() %}{{ secret }}{% endmacro %}`
		files["/part"] = `{% from "/mod" import show %}{{ show() }}`
		_, err := render(`{% set secret = "local" %}{% include "/part" %}`, nil)
		Expect(err).To(MatchError(ContainSubstring("undefined")))
	})

	DescribeTable("reports module initialization errors",
		func(module, message string) {
			files["/a"] = module
			files["/b"] = `{% from "/a" import f %}`
			_, err := render(`{% import "/a" as a %}`, nil)
			Expect(err).To(MatchError(ContainSubstring(message)))
			var runtimeErr *exec.RuntimeError
			Expect(errors.As(err, &runtimeErr)).To(BeTrue())
		},
		Entry("runtime error", `{% set bad = 1 // 0 %}`, "zero"),
		Entry("mutual imports", `{% from "/b" import g %}`, "circular import"),
		Entry("cycle through an include", `{% include "/b" %}`, "circular import"),
	)

	It("resolves imports inside a macro relative to the defining template", func() {
		dir := GinkgoT().TempDir()
		Expect(os.Mkdir(filepath.Join(dir, "lib"), 0o755)).To(Succeed())
		for name, source := range map[string]string{
			"main":     `{% from "lib/mod" import show %}{{ show() }}`,
			"lib/mod":  `{% macro show() %}{% from "leaf" import prefix %}{{ prefix }}{% endmacro %}`,
			"lib/leaf": `{% set prefix = "leaf" %}`,
		} {
			Expect(os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644)).To(Succeed())
		}
		t, err := exec.NewTemplate("main", cfg, loaders.MustNewFileSystemLoader(dir), &env)
		Expect(err).NotTo(HaveOccurred())
		out, err := t.ExecuteToString(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal("leaf"))
	})

	It("keeps module state local to each import and template execution", func() {
		files["/mod"] = `{% set ns = namespace(n=0) %}{% macro next() %}{% set ns.n = ns.n + 1 %}{{ label }}:{{ ns.n }}{% endmacro %}`
		files["/main"] = `{% import "/mod" as a with context %}{% import "/mod" as b with context %}` +
			`{{ a.next() }}|{{ a.next() }}|{{ b.next() }}`
		t, err := exec.NewTemplate("/main", cfg, loaders.MustNewMemoryLoader(files), &env)
		Expect(err).NotTo(HaveOccurred())
		var wg sync.WaitGroup
		for i := range 12 {
			wg.Add(1)
			go func() {
				defer GinkgoRecover()
				defer wg.Done()
				out, err := t.ExecuteToString(exec.NewContext(map[string]any{"label": i}))
				Expect(err).NotTo(HaveOccurred())
				Expect(out).To(Equal(fmt.Sprintf("%d:1|%d:2|%d:1", i, i, i)))
			}()
		}
		wg.Wait()
	})
})
