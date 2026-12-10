package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("control structure 'extends'", func() {
	renderMemory := func(entry string, files map[string]string, ctx map[string]any) (string, error) {
		loader := loaders.MustNewMemoryLoader(files)
		t, err := exec.NewTemplate(entry, gonja.DefaultConfig, loader, gonja.DefaultEnvironment)
		if err != nil {
			return "", err
		}
		if ctx == nil {
			return t.ExecuteToString(nil)
		}
		return t.ExecuteToString(exec.NewContext(ctx))
	}

	It("makes top-level import in a child template visible inside its blocks", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base":   "[{% block c %}{% endblock %}]",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/top":    `{% extends "/base" %}{% import "/macros" as m %}{% block c %}{{ m.b(1) }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[<1>]"))
	})

	It("makes top-level import placed after a block visible inside that block", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base":   "[{% block c %}{% endblock %}]",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/top":    `{% extends "/base" %}{% block c %}{{ m.b(1) }}{% endblock %}{% import "/macros" as m %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[<1>]"))
	})

	It("makes top-level from-import and local macro declarations in a child template visible inside blocks", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base":   "[{% block c %}{% endblock %}]",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/top": `{% extends "/base" %}` +
				`{% from "/macros" import b as bb %}` +
				`{% macro wrap(v) %}[{{ bb(v) }}]{% endmacro %}` +
				`{% block c %}{{ wrap(2) }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[[<2>]]"))
	})

	It("executes top-level set (expression and block-set) and do in child templates", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base": "[{% block c %}{% endblock %}]",
			"/top": `{% set before = "pre" %}` +
				`{% extends "/base" %}` +
				`{% set after %}hi {{ "there" }}{% endset %}` +
				`{% set items = [] %}` +
				`{% do items.append("ok") %}` +
				`{% set ns = namespace(sum=0) %}` +
				`{% for i in [1, 2, 3] %}` + "\n  " + `{% set ns.sum = ns.sum + i %}{% endfor %}` +
				`{% block c %}{{ before }}|{{ after }}|{{ items|join(",") }}|{{ ns.sum }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[pre|hi there|ok|6]"))
	})

	It("propagates RuntimeError from failing top-level imports in child templates", func() {
		_, err := renderMemory("/top", map[string]string{
			"/base": "[{% block c %}{% endblock %}]",
			"/top":  `{% extends "/base" %}{% import "/does_not_exist" as m %}{% block c %}ok{% endblock %}`,
		}, nil)
		Expect(err).NotTo(BeNil())
		var runtimeErr *exec.RuntimeError
		Expect(errors.As(err, &runtimeErr)).To(BeTrue())
	})

	It("does not evaluate top-level output expressions in child templates (directly or inside if/for)", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base": "[{% block c %}{% endblock %}]",
			"/top": `{% extends "/base" %}IGNORED_TEXT{{ 1 // 0 }}` +
				`{% if true %}{{ 1 // 0 }}{% set x = 42 %}{% endif %}` +
				`{% set ns = namespace(sum=0) %}` +
				`{% for i in [1, 2, 3] %}{{ 1 // 0 }}{% set ns.sum = ns.sum + i %}{% endfor %}` +
				`{% block c %}{{ x }}|{{ ns.sum }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[42|6]"))
	})

	It("does not suppress blocks inside child-defined macros or top-level block-set", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base": "[{% block c %}{% endblock %}]",
			"/top": `{% extends "/base" %}` +
				`{% macro f() %}{% block z %}INSIDE{% endblock %}{% endmacro %}` +
				`{% set captured %}{% block w %}W{% endblock %}{% endset %}` +
				`{% block c %}{{ f() }}|{{ captured }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[INSIDE|W]"))
	})

	It("allows child-imported macros to use include, set, if, for, and with", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base": "[{% block c %}{% endblock %}]",
			"/part": "P",
			"/macros": `{% macro complex(items) %}` +
				`{% set acc = namespace(out="") %}` +
				`{% for x in items %}{% if x > 1 %}{% with y = x * 2 %}{% set acc.out = acc.out ~ y %}{% endwith %}{% endif %}{% endfor %}` +
				`{% include "/part" %}:{{ acc.out }}{% endmacro %}`,
			"/top": `{% extends "/base" %}{% import "/macros" as m %}{% block c %}{{ m.complex([1, 2, 3]) }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[P:46]"))
	})

	It("follows Jinja2 execution order (child -> parent -> root) across multi-level inheritance", func() {
		out, err := renderMemory("/top", map[string]string{
			"/m1":   "{% macro a(x) %}a<{{ x }}>{% endmacro %}",
			"/m2":   "{% macro b(x) %}b<{{ x }}>{% endmacro %}",
			"/base": "[{{ x }}|{% block c %}{{ x }}{% endblock %}|{% block d %}{% endblock %}]",
			"/mid":  `{% extends "/base" %}{% set x = "mid" %}{% import "/m1" as ma %}{% block d %}{{ ma.a(1) }}{% endblock %}`,
			"/top":  `{% extends "/mid" %}{% set x = "top" %}{% import "/m2" as mb %}{% block c %}{{ x }}/{{ super() }}/{{ ma.a(2) }},{{ mb.b(3) }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[mid|mid/mid/a<2>,b<3>|a<1>]"))
	})

	It("gives ancestor top-level bindings precedence over child bindings like Jinja2", func() {
		out, err := renderMemory("/top", map[string]string{
			"/m1":   "{% macro b(x) %}m1<{{ x }}>{% endmacro %}",
			"/m2":   "{% macro b(x) %}m2<{{ x }}>{% endmacro %}",
			"/base": `{% import "/m1" as m %}B:{{ m.b(0) }}|{% block c %}{{ m.b(1) }}{% endblock %}`,
			"/top":  `{% extends "/base" %}{% import "/m2" as m %}{% block c %}T:{{ m.b(2) }}|S:{{ super() }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("B:m1<0>|T:m1<2>|S:m1<1>"))
	})

	It("supports conditional top-level imports without leaking whitespace or executing nested blocks early", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base":   "{% set from_base = 'ok' %}before={{ ns.calls }}|[{% block c %}{% endblock %}]|after={{ ns.calls }}",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/top": `{% extends "/base" %}` +
				`{% set ns = namespace(calls=0) %}` +
				`{% if flag %}` + "\n  " + `{% import "/macros" as m %}` + "\n  " +
				`{% block c %}{% set ns.calls = ns.calls + 1 %}{{ 1 // 0 if from_base is undefined else m.b(from_base) }}{% endblock %}` + "\n" + `{% endif %}`,
		}, map[string]any{"flag": true})
		Expect(err).To(BeNil())
		Expect(out).To(Equal("before=0|[<ok>]|after=1"))
	})

	It("exposes child top-level imports to self.<block>() and preserves self across top-level include", func() {
		out, err := renderMemory("/top", map[string]string{
			"/base":   "[{% block c %}{% endblock %}|{{ self.c() }}|{{ call_self() }}]",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/inc":    "{% set inc_val = 'hi' %}discarded",
			"/top": `{% extends "/base" %}` +
				`{% import "/macros" as m %}` +
				`{% if true %}{% include "/inc" %}{% macro call_self() %}{{ self.c() }}{% endmacro %}{% endif %}` +
				`{% block c %}{{ m.b(inc_val) }}{% endblock %}`,
		}, nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[<hi>|<hi>|<hi>]"))
	})

	It("resolves relative imports per template directory in multi-level filesystem inheritance", func() {
		tmpDir := GinkgoT().TempDir()
		Expect(os.MkdirAll(filepath.Join(tmpDir, "pages"), 0o755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(tmpDir, "layouts"), 0o755)).To(Succeed())

		Expect(os.WriteFile(filepath.Join(tmpDir, "base.tpl"), []byte("[{% block c %}{% endblock %}|{% block d %}{% endblock %}]"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "layouts", "mid_macros.tpl"), []byte("{% macro lm(x) %}L<{{ x }}>{% endmacro %}"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "layouts", "mid.tpl"), []byte(`{% extends "../base.tpl" %}{% import "mid_macros.tpl" as lm %}{% block d %}{{ lm.lm(1) }}{% endblock %}`), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "pages", "page_macros.tpl"), []byte("{% macro pm(x) %}P<{{ x }}>{% endmacro %}"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "pages", "top.tpl"), []byte(`{% extends "../layouts/mid.tpl" %}{% import "page_macros.tpl" as pm %}{% block c %}{{ lm.lm(2) }},{{ pm.pm(3) }}{% endblock %}`), 0o644)).To(Succeed())

		loader := loaders.MustNewFileSystemLoader(filepath.Join(tmpDir, "pages"))
		t, err := exec.NewTemplate("top.tpl", gonja.DefaultConfig, loader, gonja.DefaultEnvironment)
		Expect(err).To(BeNil())

		out, err := t.ExecuteToString(nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[L<2>,P<3>|L<1>]"))
	})

	It("resolves relative imports when using ShiftedLoader extending a template in a subdirectory", func() {
		tmpDir := GinkgoT().TempDir()
		Expect(os.MkdirAll(filepath.Join(tmpDir, "layouts"), 0o755)).To(Succeed())

		Expect(os.WriteFile(filepath.Join(tmpDir, "base.tpl"), []byte("[{% block c %}{% endblock %}]"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "layouts", "mid_macros.tpl"), []byte("{% macro lm(x) %}S<{{ x }}>{% endmacro %}"), 0o644)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(tmpDir, "layouts", "mid.tpl"), []byte(`{% extends "../base.tpl" %}{% import "mid_macros.tpl" as lm %}`), 0o644)).To(Succeed())

		fsLoader := loaders.MustNewFileSystemLoader(tmpDir)
		shifted := loaders.MustNewShiftedLoader(
			"root",
			strings.NewReader(`{% extends "layouts/mid.tpl" %}{% block c %}{{ lm.lm(9) }}{% endblock %}`),
			fsLoader,
		)
		t, err := exec.NewTemplate("root", gonja.DefaultConfig, shifted, gonja.DefaultEnvironment)
		Expect(err).To(BeNil())
		out, err := t.ExecuteToString(nil)
		Expect(err).To(BeNil())
		Expect(out).To(Equal("[S<9>]"))
	})

	It("is safe for repeated and concurrent executions of the same template", func() {
		loader := loaders.MustNewMemoryLoader(map[string]string{
			"/base":   "[{% block c %}{% endblock %}]",
			"/macros": "{% macro b(x) %}<{{ x }}>{% endmacro %}",
			"/top":    `{% extends "/base" %}{% import "/macros" as m %}{% block c %}{{ m.b(v) }}{% endblock %}`,
		})
		t, err := exec.NewTemplate("/top", gonja.DefaultConfig, loader, gonja.DefaultEnvironment)
		Expect(err).To(BeNil())

		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(val int) {
				defer GinkgoRecover()
				defer wg.Done()
				out, execErr := t.ExecuteToString(exec.NewContext(map[string]any{"v": val}))
				Expect(execErr).To(BeNil())
				Expect(out).To(Equal(fmt.Sprintf("[<%d>]", val)))
			}(i)
		}
		wg.Wait()
	})
})
