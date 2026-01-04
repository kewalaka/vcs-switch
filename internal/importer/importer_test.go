package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kewalaka/vcs-switch/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInferTenantID_SingleTenant(t *testing.T) {
	tmpHome := t.TempDir()

	// Setup Azure profile
	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))

	azureProfile := `{
		"subscriptions": [
			{
				"user": {"name": "test@example.com"},
				"tenantId": "tenant-123"
			}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	tenantID := inferTenantID(tmpHome, "test@example.com")
	assert.Equal(t, "tenant-123", tenantID)
}

func TestInferTenantID_MultipleTenants(t *testing.T) {
	tmpHome := t.TempDir()

	// Setup Azure profile with multiple tenants
	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))

	// User has 3 subs in tenant-aaa, 1 in tenant-bbb
	azureProfile := `{
		"subscriptions": [
			{"user": {"name": "contractor@example.com"}, "tenantId": "tenant-aaa"},
			{"user": {"name": "contractor@example.com"}, "tenantId": "tenant-aaa"},
			{"user": {"name": "contractor@example.com"}, "tenantId": "tenant-aaa"},
			{"user": {"name": "contractor@example.com"}, "tenantId": "tenant-bbb"}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	// Should pick tenant-aaa (3 subscriptions vs 1)
	tenantID := inferTenantID(tmpHome, "contractor@example.com")
	assert.Equal(t, "tenant-aaa", tenantID)
}

func TestInferTenantID_CaseInsensitive(t *testing.T) {
	tmpHome := t.TempDir()

	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))

	azureProfile := `{
		"subscriptions": [
			{"user": {"name": "Test.User@Example.COM"}, "tenantId": "tenant-123"}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	// Should match case-insensitively
	tenantID := inferTenantID(tmpHome, "test.user@example.com")
	assert.Equal(t, "tenant-123", tenantID)
}

func TestInferTenantID_NoAzureProfile(t *testing.T) {
	tmpHome := t.TempDir()

	// No .azure directory
	tenantID := inferTenantID(tmpHome, "test@example.com")
	assert.Equal(t, "", tenantID)
}

func TestInferTenantID_EmailNotFound(t *testing.T) {
	tmpHome := t.TempDir()

	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))

	azureProfile := `{
		"subscriptions": [
			{"user": {"name": "other@example.com"}, "tenantId": "tenant-123"}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	tenantID := inferTenantID(tmpHome, "notfound@example.com")
	assert.Equal(t, "", tenantID)
}

func TestInferTenantID_WithBOM(t *testing.T) {
	tmpHome := t.TempDir()

	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))

	// Add UTF-8 BOM (EF BB BF) before JSON
	azureProfile := "\xEF\xBB\xBF" + `{
		"subscriptions": [
			{"user": {"name": "test@example.com"}, "tenantId": "tenant-123"}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	// Should handle BOM correctly
	tenantID := inferTenantID(tmpHome, "test@example.com")
	assert.Equal(t, "tenant-123", tenantID)
}

func TestRun_ADODetection(t *testing.T) {
	tmpHome := t.TempDir()
	configDir := filepath.Join(tmpHome, ".config", "vcs-switch")
	require.NoError(t, os.MkdirAll(configDir, 0755))

	// Setup Azure profile
	azureDir := filepath.Join(tmpHome, ".azure")
	require.NoError(t, os.MkdirAll(azureDir, 0755))
	azureProfile := `{
		"subscriptions": [
			{"user": {"name": "test.user@work.com"}, "tenantId": "tenant-work-123"}
		]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(azureDir, "azureProfile.json"), []byte(azureProfile), 0644))

	// Setup .gitconfig with includeIf
	gitconfig := `[includeIf "gitdir:~/work/"]
	path = .gitconfig-work
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpHome, ".gitconfig"), []byte(gitconfig), 0644))

	// Setup included gitconfig with ADO credentials
	gitconfigWork := `[user]
	name = Test User
	email = test.user@work.com

[credential "https://dev.azure.com/test-org"]
	useHttpPath = true
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpHome, ".gitconfig-work"), []byte(gitconfigWork), 0644))

	// Override HOME for this test BEFORE creating loader
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpHome)
	defer os.Setenv("HOME", oldHome)

	// Initialize empty config
	loader, err := config.NewLoader()
	require.NoError(t, err)
	cfg := &config.Config{
		Profiles:   make(map[string]config.Profile),
		AutoSwitch: make(map[string]string),
	}

	require.NoError(t, loader.Save(cfg))

	// Run import
	err = Run(context.Background())
	require.NoError(t, err)

	// Verify profile was created with ADO config
	cfg, err = loader.Load()
	require.NoError(t, err)

	require.Contains(t, cfg.Profiles, "work")
	profile := cfg.Profiles["work"]

	// Should have ADO config
	require.NotNil(t, profile.ADO)
	assert.Equal(t, "tenant-work-123", profile.ADO.TenantID)
	assert.Contains(t, profile.ADO.Organizations, "https://dev.azure.com/test-org")

	// Should have user info
	assert.Equal(t, "Test User", profile.User.Name)
	assert.Equal(t, "test.user@work.com", profile.User.Email)
}
