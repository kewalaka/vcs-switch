package config

// Config represents the top-level configuration structure.
type Config struct {
	Profiles       map[string]Profile `yaml:"profiles"`
	AutoSwitch     map[string]string  `yaml:"auto_switch"`
	DefaultProfile string             `yaml:"default_profile,omitempty"`
}

// Profile represents a specific VCS identity/context.
type Profile struct {
	Description string            `yaml:"description"`
	User        GitUser           `yaml:"user"`
	GitConfig   map[string]string `yaml:"git_config,omitempty"`

	// Extensions
	ADO *ADOConfig `yaml:"ado,omitempty"`
}

// ADOConfig holds Azure DevOps specific configuration.
type ADOConfig struct {
	TenantID      string   `yaml:"tenant_id"`
	Organizations []string `yaml:"organizations"`
}

// GitUser holds the git user configuration.
type GitUser struct {
	Name       string `yaml:"name"`
	Email      string `yaml:"email"`
	SigningKey string `yaml:"signing_key,omitempty"`
}
