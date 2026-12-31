package integration_test

import (
	"github.com/MakeNowJust/heredoc"
	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Context("strings", func() {
	var (
		identifier = new(string)

		environment   = new(*exec.Environment)
		loader        = new(loaders.Loader)
		configuration = new(*config.Config)

		context = new(*exec.Context)

		returnedResult = new(string)
		returnedErr    = new(error)
	)
	BeforeEach(func() {
		*identifier = "/test"
		*environment = gonja.DefaultEnvironment
		*loader = loaders.MustNewMemoryLoader(nil)
		*configuration = config.New()
	})
	JustBeforeEach(func() {
		var t *exec.Template
		t, *returnedErr = exec.NewTemplate(*identifier, *configuration, *loader, *environment)
		if *returnedErr != nil {
			return
		}
		*returnedResult, *returnedErr = t.ExecuteToString(*context)
	})
	Context("when getting a character by index", func() {
		Context("default", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: heredoc.Doc(`
					[]:    {{ value[]    }}
					[4]:   {{ value[4]   }}
					[-3]:  {{ value[-3]  }}
					[256]: {{ value[256] }}
					[-99]: {{ value[-99] }}
				`),
				})
				(*environment).Context.Set("value", "testing is fun!")
			})

			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				expected := heredoc.Doc(`
					[]:    
					[4]:   i
					[-3]:  u
					[256]: 
					[-99]: `)
				AssertPrettyDiff(expected, *returnedResult)
			})
		})
	})
	Context("when getting a character of a multi-byte string by index", func() {
		BeforeEach(func() {
			*loader = loaders.MustNewMemoryLoader(map[string]string{
				*identifier: `{{ value[1] }}|{{ value[-4] }}`,
			})
			(*environment).Context.Set("value", "héllo")
		})
		It("indexes by character rather than by byte", func() {
			By("not returning any error")
			Expect(*returnedErr).To(BeNil())
			By("returning the expected result")
			AssertPrettyDiff("é|é", *returnedResult)
		})
	})
	Context("when iterating over a string with multi-byte characters", func() {
		BeforeEach(func() {
			*loader = loaders.MustNewMemoryLoader(map[string]string{
				*identifier: `{% for c in value %}{{ loop.index }}/{{ loop.length }}={{ c }};{% endfor %}|{{ value|reverse }}`,
			})
			(*environment).Context.Set("value", "héllo")
		})
		It("iterates by character rather than by byte", func() {
			By("not returning any error")
			Expect(*returnedErr).To(BeNil())
			By("returning the expected result")
			AssertPrettyDiff("1/5=h;2/5=é;3/5=l;4/5=l;5/5=o;|olléh", *returnedResult)
		})
	})
	Context("when getting a substring with '[...]' notation", func() {
		Context("default", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: heredoc.Doc(`
					[]:    {{ value[]    }}
					[:]:   {{ value[:]   }}
					[2:]:  {{ value[2:]  }}
					[:3]:  {{ value[:3]  }}
					[:-2]: {{ value[:-2] }}
					[-5:]: {{ value[-5:] }}
				`),
				})
				(*environment).Context.Set("value", "testing is fun!")
			})

			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				expected := heredoc.Doc(`
					[]:    
					[:]:   testing is fun!
					[2:]:  sting is fun!
					[:3]:  tes
					[:-2]: testing is fu
					[-5:]:  fun!`)
				AssertPrettyDiff(expected, *returnedResult)
			})
		})

		Context("when the multi-byte string is shorter than the slice bounds", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: `{{ value[:10] }}`,
				})
				(*environment).Context.Set("value", "héllo")
			})
			It("clamps to rune count rather than panicking", func() {
				AssertPrettyDiff("héllo", *returnedResult)
			})
		})

		Context("when accessing a raw string literal", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: `{{ "testing is fun!"[0:4] }}`,
				})
			})
			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				AssertPrettyDiff("test", *returnedResult)
			})
		})
	})
	Context("when using native python methods", func() {
		var (
			shouldRender = func(template, result string) {
				Context(template, func() {
					BeforeEach(func() {
						*loader = loaders.MustNewMemoryLoader(map[string]string{
							*identifier: template,
						})
					})
					It("should return the expected rendered content", func() {
						By("not returning any error")
						Expect(*returnedErr).To(BeNil())
						By("returning the expected result")
						AssertPrettyDiff(result, *returnedResult)
					})
				})
			}
			shouldFail = func(template, err string) {
				Context(template, func() {
					BeforeEach(func() {
						*loader = loaders.MustNewMemoryLoader(map[string]string{
							*identifier: template,
						})
					})
					It("should return the expected error", func() {
						Expect(*returnedErr).ToNot(BeNil())
						Expect((*returnedErr).Error()).To(MatchRegexp(err))
					})
				})
			}
		)
		Context("upper", func() {
			shouldRender("{{ 'test'.upper() }}", "TEST")
			shouldFail("{{ 'test'.upper('unexpected') }}", "received 1 unexpected positional argument")
			shouldFail("{{ 'test'.upper(unexpected='even more') }}", "received 1 unexpected keyword argument: 'unexpected'")
		})
		Context("startswith", func() {
			shouldRender("{{ 'test123'.startswith('test') }}", "True")
			shouldRender("{{ 'test123'.startswith('foo') }}", "False")
			shouldRender("{{ 'test123'.startswith('123', 4) }}", "True")
			shouldRender("{{ 'test123'.startswith('st', 2, 4) }}", "True")
			shouldRender("{{ 'test123'.startswith('st123', 2, 4) }}", "False")
			shouldRender("{{ 'test123'.startswith('23', -2) }}", "True")
			shouldRender("{{ 'test123'.startswith('23', -2, 56) }}", "True")
			shouldRender("{{ 'test123'.startswith('test', -42, 56) }}", "True")
			shouldRender("{{ 'test123'.startswith('st', 2, -1) }}", "True")
			shouldRender("{{ 'test123'.startswith('st', 2, -54) }}", "False")
			shouldRender("{{ 'test123'.startswith('', 1, 3) }}", "True")
			shouldRender("{{ 'test123'.startswith('', 3, 1) }}", "False")
			shouldRender("{{ 'test123'.startswith(()) }}", "False")
			shouldRender("{{ 'test123'.startswith([]) }}", "False")
			shouldRender("{{ 'test123'.startswith(('test')) }}", "True")
			shouldRender("{{ 'test123'.startswith(['test']) }}", "True")
			shouldRender("{{ 'test123'.startswith(['foo', 'test']) }}", "True")
			shouldFail("{{ 'test123'.startswith(prefix='') }}", "missing required 1st positional argument 'prefix'")
		})
		Context("find and rfind", func() {
			shouldRender("{% set text = '問題: hello' %}{{ text[:text.find(':')] }}", "問題")
			shouldRender("{{ 'abcabc'.find('b', 2) }}", "4")
			shouldRender("{{ '猫🐾猫'.rfind('猫', -2, 3) }}", "2")
			shouldRender("{{ '猫🐾猫'.find('猫', 1, 2) }}", "-1")
			shouldRender("{{ '猫🐾猫'.rfind('', 1, 2) }}", "2")
			shouldRender("{{ 'abc'.find('', 2, 2) }}", "2")
			shouldRender("{{ 'abc'.rfind('', 2, 1) }}", "-1")
			shouldRender("{{ ''.find('x') }}", "-1")
		})
		Context("count", func() {
			shouldRender("{{ 'abcabc'.count('b') }}", "2")
			shouldRender("{{ 'aaaa'.count('a') }}", "4")
			shouldRender("{{ 'abcabc'.count('bc') }}", "2")
			shouldRender("{{ 'abcabc'.count('z') }}", "0")
			shouldRender("{{ 'aaa'.count('') }}", "4")
			shouldRender("{{ ''.count('') }}", "1")
			shouldRender("{{ ''.count('a') }}", "0")
			shouldRender("{{ 'aaaaa'.count('a', 1, 3) }}", "2")
			shouldRender("{{ 'aaaaa'.count('a', 1) }}", "4")
			shouldRender("{{ 'aaaaa'.count('a', 0, -1) }}", "4")
			shouldRender("{{ 'abcabc'.count('b', 2) }}", "1")
			shouldRender("{{ 'abcabc'.count('b', 0, 57) }}", "2")
			shouldRender("{{ 'abcabc'.count('b', -42, 57) }}", "2")
			shouldRender("{{ 'abcabc'.count('b', 2, -54) }}", "0")
			shouldFail("{{ 'abcabc'.count() }}", "missing required 1st positional argument 'sub'")
		})
		Context("expandtabs", func() {
			shouldRender("{{ '01\t012\t0123\t01234'.expandtabs() }}", "01      012     0123    01234")
			shouldRender("{{ '01\t012\t0123\t01234'.expandtabs(4) }}", "01  012 0123    01234")
			shouldRender("{{ '01\t012\t0123\t01234'.expandtabs(tabsize=4) }}", "01  012 0123    01234")
			shouldRender("{{ 'a\tb\n\tc'.expandtabs(0) }}", "ab\nc")
			shouldRender("{{ 'a\tb'.expandtabs(-1) }}", "ab")
			shouldRender("{{ 'a\tb'.expandtabs().upper() }}", "A       B")
			shouldFail("{{ 'a\tb'.expandtabs('4') }}", "failed to validate argument 'tabsize'")
			shouldFail("{{ 'a\tb'.expandtabs(4, 5) }}", "received 1 unexpected positional argument")
		})
		Context("center", func() {
			shouldRender("{{ 'abc'.center(7) }}", "  abc  ")
			shouldRender("{{ 'abc'.center(7, '*') }}", "**abc**")
		})
		Context("ljust", func() {
			shouldRender("{{ 'abc'.ljust(5) }}|", "abc  |")
			shouldRender("{{ 'abc'.ljust(5, '*') }}", "abc**")
		})
		Context("rjust", func() {
			shouldRender("{{ 'abc'.rjust(5) }}", "  abc")
			shouldRender("{{ 'abc'.rjust(5, '*') }}", "**abc")
		})
		Context("lstrip", func() {
			shouldRender("{{ '  abc  '.lstrip() }}|", "abc  |")
			shouldRender("{{ 'xxabcxx'.lstrip('x') }}", "abcxx")
		})
		Context("rstrip", func() {
			shouldRender("|{{ '  abc  '.rstrip() }}", "|  abc")
			shouldRender("{{ 'xxabcxx'.rstrip('x') }}", "xxabc")
		})
		Context("rsplit", func() {
			shouldRender("{{ '  a b  c '.rsplit() }}", "['a', 'b', 'c']")
			shouldRender("{{ 'a,b,,c'.rsplit(',') }}", "['a', 'b', '', 'c']")
			shouldRender("{{ 'a,b,c'.rsplit(',', 0) }}", "['a,b,c']")
			shouldRender("{{ 'a,b,c'.rsplit(',', 1) }}", "['a,b', 'c']")
			shouldRender("{{ 'a,b,c'.rsplit(',', 5) }}", "['a', 'b', 'c']")
			shouldRender("{{ 'a::b::c'.rsplit('::', 1) }}", "['a::b', 'c']")
		})
		Context("split", func() {
			shouldRender("{{ '  a b  c '.split() }}", "['a', 'b', 'c']")
			shouldRender("{{ 'a,b,,c'.split(',') }}", "['a', 'b', '', 'c']")
			shouldRender("{{ 'a,b,c'.split(',', 0) }}", "['a,b,c']")
			shouldRender("{{ 'a,b,c'.split(',', 1) }}", "['a', 'b,c']")
			shouldRender("{{ 'a,b,c'.split(',', 2) }}", "['a', 'b', 'c']")
			shouldRender("{{ 'a::b::c'.split('::', 1) }}", "['a', 'b::c']")
		})
		Context("encode", func() {
			shouldRender("{{ 'test123'.encode() }}", "b'test123'")
			shouldRender("{{ 'test123'.encode(encoding='utf8') }}", "b'test123'")
			shouldRender("{{ 'test123'.encode('latin_1') }}", "b'test123'")
			shouldRender("{{ 'test123'.encode(errors='ignore') }}", "b'test123'")
			shouldRender("{{ 'test123'.encode('iso8859-1', 'ignore') }}", "b'test123'")
			shouldFail("{{ 'test123'.encode('iso8859-1', encoding='utf8') }}", "received 1 unexpected keyword argument: 'encoding'")
		})
		Context("encode", func() {
			shouldRender("{{ ';'.join(['s', 'b', '3']) }}", "s;b;3")
		})
		Context("format", func() {
			shouldRender("{{ 'foo={:,=-10.5G}'.format(77.11121111111112) }}", "foo=,,,,77.111")
		})
		Context("when concatenating strings with the '+' operator", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: `{{ "one" + " " + "two" }}`,
				})
			})
			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				AssertPrettyDiff("one two", *returnedResult)
			})
		})
		Context("https://github.com/NikolaLohinski/gonja/issues/25", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: heredoc.Doc(`
					{%- set ns = namespace(found=false) -%}
					{%- for v in ["a", "b", "c"] -%}
					      {%- if v.startswith("b") -%}
					        {% set ns.found=true -%}
					      {%- endif -%}
					{%- endfor -%}
					{{ ns.found }}
					{{ name }}
					`),
				})
				(*environment).Context.Set("name", "bob")
			})

			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				expected := heredoc.Doc(`
				True
				bob`)
				AssertPrettyDiff(expected, *returnedResult)
			})
		})
		Context("https://github.com/NikolaLohinski/gonja/issues/45", func() {
			BeforeEach(func() {
				*loader = loaders.MustNewMemoryLoader(map[string]string{
					*identifier: heredoc.Doc(`
						{%- if name.startswith('b') -%}
						hello world
						{%- endif -%}
					`),
				})
				(*configuration).StrictUndefined = true
				(*environment).Context.Set("name", "bob")
			})

			It("should return the expected rendered content", func() {
				By("not returning any error")
				Expect(*returnedErr).To(BeNil())
				By("returning the expected result")
				expected := "hello world"
				AssertPrettyDiff(expected, *returnedResult)
			})
		})
	})
})
