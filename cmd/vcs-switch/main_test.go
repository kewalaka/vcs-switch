package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInit verifies the init command creates a config file
func TestInit(t *testing.T) {
	tmpHome := t.TempDir()
	configDir := filepath.Join(tmpHome, ".config", "vcs-switch")

	cmd := exec.Command("../../bin/vcssw", "init")
	cmd.Env = append(os.Environ(), "HOME="+tmpHome)
	output, err := cmd.CombinedOutput()

	require.NoError(t, err, "init command should succeed")
	assert.Contains(t, string(output), "Initialized empty configuration")

	// Verify config file was created
	configPath := filepath.Join(configDir, "config.yaml")
	_, err = os.Stat(configPath)
	assert.NoError(t, err, "config file should exist")
}

// TestInitIdempotent verifies running init twice doesn't error
func TestInitIdempotent(t *testing.T) {
	tmpHome := t.TempDir()

	// First init
	cmd := exec.Command("../../bin/vcssw", "init")
	cmd.Env = append(os.Environ(), "HOME="+tmpHome)
	_, err := cmd.CombinedOutput()
	require.NoError(t, err)

	// Second init should be idempotent
	cmd = exec.Command("../../bin/vcssw", "init")
	cmd.Env = append(os.Environ(), "HOME="+tmpHome)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err)
	assert.Contains(t, string(output), "Configuration already exists")
}

// TestList verifies the list command with different profile types
func TestList(t *testing.T) {
	tests := []struct {
		name           string
		configFixture  string
		expectedOutput []string
	}{
		{
			name:          "ADO Profile",
			configFixture: "../../testdata/configs/ado-profile.yaml",
			expectedOutput: []string{
				"work: Work Profile",
				"Tenant: test-tenant-123",
				"Work User <work@example.com>",
			},
		},
		{
			name:          "Git Only Profile",
			configFixture: "../../testdata/configs/git-only.yaml",
			expectedOutput: []string{
				"personal: Personal Git Profile",
				"Type:   Git Only",
				"Personal User <personal@example.com>",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpHome := t.TempDir()
			configDir := filepath.Join(tmpHome, ".config", "vcs-switch")
			require.NoError(t, os.MkdirAll(configDir, 0755))

			// Copy fixture to temp config location
			fixtureData, err := os.ReadFile(tt.configFixture)
			require.NoError(t, err)
			configPath := filepath.Join(configDir, "config.yaml")
			require.NoError(t, os.WriteFile(configPath, fixtureData, 0644))

			// Run list command
			cmd := exec.Command("../../bin/vcssw", "list")
			cmd.Env = append(os.Environ(), "HOME="+tmpHome)
			output, err := cmd.CombinedOutput()

			require.NoError(t, err, "list command should succeed")
			for _, expected := range tt.expectedOutput {
				assert.Contains(t, string(output), expected)
			}
		})
	}
}

// TestImport verifies the import command scans gitconfig
func TestImport(t *testing.T) {
	tmpHome := t.TempDir()
	configDir := filepath.Join(tmpHome, ".config", "vcs-switch")
	require.NoError(t, os.MkdirAll(configDir, 0755))

	// Setup .gitconfig and included files
	gitconfigSrc, err := os.ReadFile("../../testdata/gitconfigs/sample.gitconfig")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(tmpHome, ".gitconfig"), gitconfigSrc, 0644))

	gitconfigWorkSrc, err := os.ReadFile("../../testdata/gitconfigs/.gitconfig-work")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(tmpHome, ".gitconfig-work"), gitconfigWorkSrc, 0644))

	// Initialize empty config first
	initCmd := exec.Command("../../bin/vcssw", "init")
	initCmd.Env = append(os.Environ(), "HOME="+tmpHome)
	_, err = initCmd.CombinedOutput()
	require.NoError(t, err)

	// Run import
	cmd := exec.Command("../../bin/vcssw", "import")
	cmd.Env = append(os.Environ(), "HOME="+tmpHome)
	output, err := cmd.CombinedOutput()

	require.NoError(t, err, "import command should succeed")
	assert.Contains(t, string(output), "Imported profile 'work'")
	assert.Contains(t, string(output), "Configuration updated successfully")

	// Verify imported profile appears in list
	listCmd := exec.Command("../../bin/vcssw", "list")
	listCmd.Env = append(os.Environ(), "HOME="+tmpHome)
	listOutput, err := listCmd.CombinedOutput()
	require.NoError(t, err)
	assert.Contains(t, string(listOutput), "work:")
	assert.Contains(t, string(listOutput), "Work User")
}

// TestGenerateGit verifies gitconfig generation
func TestGenerateGit(t *testing.T) {
	tmpHome := t.TempDir()
	configDir := filepath.Join(tmpHome, ".config", "vcs-switch")
	require.NoError(t, os.MkdirAll(configDir, 0755))

	// Copy fixture
	fixtureData, err := os.ReadFile("../../testdata/configs/git-only.yaml")
	require.NoError(t, err)
	configPath := filepath.Join(configDir, "config.yaml")
	require.NoError(t, os.WriteFile(configPath, fixtureData, 0644))

	// Run generate-git
	cmd := exec.Command("../../bin/vcssw", "generate-git")
	cmd.Env = append(os.Environ(), "HOME="+tmpHome)
	output, err := cmd.CombinedOutput()

	require.NoError(t, err, "generate-git should succeed")
	assert.Contains(t, string(output), "Generated")

	// Verify .gitconfig-personal was created
	gitconfigPath := filepath.Join(tmpHome, ".gitconfig-personal")
	content, err := os.ReadFile(gitconfigPath)
	require.NoError(t, err, "generated gitconfig should exist")
	assert.Contains(t, string(content), "Personal User")
	assert.Contains(t, string(content), "personal@example.com")
}
