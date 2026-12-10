package gonja_test

import (
	"testing"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
)

type scriptStringer struct{}

func (scriptStringer) String() string { return "<script>st</script>" }

func TestAutoEscapeNonStringValues(t *testing.T) {
	previous := gonja.DefaultConfig
	t.Cleanup(func() { gonja.DefaultConfig = previous })
	gonja.DefaultConfig = config.New()
	gonja.DefaultConfig.AutoEscape = true

	tpl, err := gonja.FromString(`S={{ s }} ST={{ st }} L={{ l }} M={{ m }} B={{ b }}`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tpl.ExecuteToString(exec.NewContext(map[string]any{
		"s":  "<s>",
		"st": scriptStringer{},
		"l":  []string{"<script>l</script>"},
		"m":  map[string]string{"k": "<script>m</script>"},
		"b":  []byte("<script>b</script>"),
	}))
	if err != nil {
		t.Fatal(err)
	}

	want := `S=&lt;s&gt; ST=&lt;script&gt;st&lt;/script&gt; L=[&#39;&lt;script&gt;l&lt;/script&gt;&#39;] M={&#39;k&#39;: &#39;&lt;script&gt;m&lt;/script&gt;&#39;} B=b&#39;&lt;script&gt;b&lt;/script&gt;&#39;`
	if out != want {
		t.Fatalf("rendered %q, want %q", out, want)
	}
}
