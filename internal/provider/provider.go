package provider

import (
	"context"

	"github.com/kewalaka/vcs-switch/internal/config"
)

// Provider defines the interface for a VCS provider plugin.
type Provider interface {
	// Name returns the unique identifier for the provider (e.g. "ado")
	Name() string

	// IsEnabled checks if this provider is active for the given profile.
	IsEnabled(profile config.Profile) bool

	// OnUse performs any necessary side-effects when switching to this profile
	OnUse(ctx context.Context, profileName string, profile config.Profile) error

	// GetEnvVars returns a map of environment variables to export for the shell.
	GetEnvVars(profileName string, profile config.Profile) (map[string]string, error)
}
