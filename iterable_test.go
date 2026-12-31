package gonja

import "testing"

func TestRangeIsIterableAndJoinable(t *testing.T) {
	tests := []struct {
		tpl  string
		want string
	}{
		{`{{ range(3)|join("-") }}`, "0-1-2"},
		{`{{ range(1, 4)|join(", ") }}`, "1, 2, 3"},
		{`{{ range(0)|join("-") }}`, ""},
		{`{{ range(3) is iterable }}`, "True"},
		{`{{ "abc"|join("-") }}`, "a-b-c"},
		{`{{ [1, 2]|join("-") }}`, "1-2"},
	}

	for _, tt := range tests {
		t.Run(tt.tpl, func(t *testing.T) {
			tmpl, err := FromString(tt.tpl)
			if err != nil {
				t.Fatalf("parse %q: %v", tt.tpl, err)
			}
			got, err := tmpl.ExecuteToString(DefaultContext)
			if err != nil {
				t.Fatalf("execute %q: %v", tt.tpl, err)
			}
			if got != tt.want {
				t.Fatalf("%s = %q, want %q", tt.tpl, got, tt.want)
			}
		})
	}
}
