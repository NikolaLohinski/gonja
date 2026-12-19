package gonja

import (
	"testing"

	"github.com/nikolalohinski/gonja/v2/exec"
)

func TestTruncateWordBoundary(t *testing.T) {
	tmpl, err := FromString("{{ text|truncate(10) }}")
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct{ text, want string }{
		{"标题\r\n请总结这段文字并翻译成英文", "标题\r\n请总结..."},
		{"one\ttwo\tthree\tfour", "one\ttwo..."},
		{"one  two three four", "one ..."},
		{"one two three four", "one..."},
	} {
		got, err := tmpl.ExecuteToString(exec.NewContext(map[string]any{"text": tt.text}))
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("truncate(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}
