package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// DefaultConfigPath returns the default configuration path (~/.config/vcs-switch/config.yaml).
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get user home dir: %w", err)
	}
	return filepath.Join(home, ".config", "vcs-switch", "config.yaml"), nil
}

// Loader handles loading and saving of configuration.
type Loader struct {
	path string
}

// Option defines a functional option for the Loader.
type Option func(*Loader)

// NewLoader creates a new configuration loader with the given options.
func NewLoader(opts ...Option) (*Loader, error) {
	defaultPath, err := DefaultConfigPath()
	if err != nil {
		return nil, err
	}

	l := &Loader{
		path: defaultPath,
	}

	for _, opt := range opts {
		opt(l)
	}

	return l, nil
}

// WithPath sets a custom configuration file path.
func WithPath(path string) Option {
	return func(l *Loader) {
		l.path = path
	}
}

// Load reads the configuration from the file.
func (l *Loader) Load() (*Config, error) {
	if l.path == "" {
		return nil, fmt.Errorf("configuration path is empty")
	}

	data, err := os.ReadFile(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return default empty config if file doesn't exist
			return &Config{
				Profiles:   make(map[string]Profile),
				AutoSwitch: make(map[string]string),
			}, nil
		}
		return nil, fmt.Errorf("failed to read config file %s: %w", l.path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", l.path, err)
	}

	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]Profile)
	}
	if cfg.AutoSwitch == nil {
		cfg.AutoSwitch = make(map[string]string)
	}

	return &cfg, nil
}

// Save writes the configuration to the file.
func (l *Loader) Save(cfg *Config) error {
	if l.path == "" {
		return fmt.Errorf("configuration path is empty")
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	dir := filepath.Dir(l.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory %s: %w", dir, err)
	}

	if err := os.WriteFile(l.path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file %s: %w", l.path, err)
	}

	return nil
}
