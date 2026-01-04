package shell

import (
	"strings"
	"testing"
)

func TestPosixGenerator_GenerateEnvExports(t *testing.T) {
	g := NewPosixGenerator()
	vars := map[string]string{
		"FOO": "bar",
		"BAZ": "qux 'quote'",
	}

	out := g.GenerateEnvExports(vars)

	expected := []string{
		"export FOO='bar'",
		"export BAZ='qux '\\''quote'\\'''", // Expected escaping: ' -> '\''
	}

	for _, exp := range expected {
		if !strings.Contains(out, exp) {
			t.Errorf("GenerateEnvExports() missing %q. Got:\n%s", exp, out)
		}
	}
}

func TestPosixGenerator_GenerateUnset(t *testing.T) {
	g := NewPosixGenerator()
	out := g.GenerateUnset([]string{"FOO", "BAR"})
	if strings.TrimSpace(out) != "unset FOO BAR" {
		t.Errorf("GenerateUnset() = %q, want 'unset FOO BAR'", out)
	}
}
