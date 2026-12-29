package main

import "testing"

func TestIsCompleteInput(t *testing.T) {
	tests := []struct {
		src  string
		want bool
	}{
		{`1 + 2`, true},
		{`function add(a, b) {`, false},
		{"function add(a, b) {\n  return a + b;\n}", true},
		{`const s = "unclosed {`, false},
		{`const s = "closed {";`, true},
		{`const arr = [1, 2,`, false},
		{`const arr = [1, 2];`, true},
		{`const x = 1; // comment with {`, true},
		{`/* open block comment`, false},
		{`/* closed block comment */ 1`, true},
	}

	for _, tc := range tests {
		if got := isCompleteInput(tc.src); got != tc.want {
			t.Errorf("isCompleteInput(%q) = %v, want %v", tc.src, got, tc.want)
		}
	}
}
