package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoader_LoadSave(t *testing.T) {
	// Create a temporary directory for config
	tmpDir, err := os.MkdirTemp("", "vcs-switch-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configPath := filepath.Join(tmpDir, "config.yaml")

	// Initialize loader with custom path
	loader, err := NewLoader(WithPath(configPath))
	if err != nil {
		t.Fatalf("failed to create loader: %v", err)
	}

	// Test loading non-existent file (should return empty default config)
	cfg, err := loader.Load()
	if err != nil {
		t.Errorf("Load() error on non-existent file = %v, want nil", err)
	}
	if len(cfg.Profiles) != 0 {
		t.Errorf("Load() profiles = %v, want empty", cfg.Profiles)
	}

	// Prepare a sample config
	expectedCfg := &Config{
		Profiles: map[string]Profile{
			"work": {
				Description: "Work Config",
				ADO: &ADOConfig{
					TenantID:      "tenant-1",
					Organizations: []string{"org1"},
				},
				User: GitUser{
					Name:  "User 1",
					Email: "user1@example.com",
				},
			},
			"personal": {
				Description: "Personal Config",
				User: GitUser{
					Name:  "User 2",
					Email: "user2@example.com",
				},
			},
		},
		AutoSwitch: map[string]string{
			"/foo/bar": "work",
		},
	}

	// Save the config
	if err := loader.Save(expectedCfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Load it back
	loadedCfg, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Compare
	if !reflect.DeepEqual(expectedCfg, loadedCfg) {
		t.Errorf("Load() = %+v, want %+v", loadedCfg, expectedCfg)
	}
}
