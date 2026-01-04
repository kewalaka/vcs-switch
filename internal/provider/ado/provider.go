package ado

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kewalaka/vcs-switch/internal/config"
)

type Provider struct{}

func New() *Provider {
	return &Provider{}
}

func (p *Provider) Name() string {
	return "ado"
}

func (p *Provider) IsEnabled(profile config.Profile) bool {
	return profile.ADO != nil
}

func (p *Provider) OnUse(ctx context.Context, profileName string, profile config.Profile) error {
	if !p.IsEnabled(profile) {
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}

	azureConfigDir := filepath.Join(home, ".vcssw", "azure", profileName)
	if err := os.MkdirAll(azureConfigDir, 0755); err != nil {
		return fmt.Errorf("failed to create azure config directory: %w", err)
	}

	return nil
}

func (p *Provider) GetEnvVars(profileName string, profile config.Profile) (map[string]string, error) {
	if !p.IsEnabled(profile) {
		return nil, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}

	azureConfigDir := filepath.Join(home, ".vcssw", "azure", profileName)

	cfg := profile.ADO
	vars := map[string]string{
		"AZURE_CONFIG_DIR":     azureConfigDir,
		"ADO_TENANT_ID":        cfg.TenantID,
		"AZURE_DEVOPS_EXT_PAT": "", // Force OAuth
	}
	if len(cfg.Organizations) > 0 {
		vars["ADO_ORG_URL"] = cfg.Organizations[0]
	}
	return vars, nil
}
