package shell

import (
	"fmt"
	"strings"
)

// Generator defines the interface for generating shell commands.
type Generator interface {
	GenerateEnvExports(vars map[string]string) string
	GenerateUnset(vars []string) string
}

// PosixGenerator implements Generator for POSIX-compliant shells (bash, zsh).
type PosixGenerator struct{}

// NewPosixGenerator creates a new generator for POSIX shells.
func NewPosixGenerator() *PosixGenerator {
	return &PosixGenerator{}
}

// GenerateEnvExports generates export commands for the given variables.
func (g *PosixGenerator) GenerateEnvExports(vars map[string]string) string {
	var sb strings.Builder
	for k, v := range vars {
		// Escape single quotes in value
		// safe_val = 'value' where simple ' is replaced by '\''
		val := strings.ReplaceAll(v, "'", "'\\''")
		fmt.Fprintf(&sb, "export %s='%s'\n", k, val)
	}
	return sb.String()
}

// GenerateUnset generates unset commands.
func (g *PosixGenerator) GenerateUnset(vars []string) string {
	if len(vars) == 0 {
		return ""
	}
	return fmt.Sprintf("unset %s\n", strings.Join(vars, " "))
}
