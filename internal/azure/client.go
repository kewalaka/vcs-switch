package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
)

// Client defines the interface for Azure CLI interactions.
type Client interface {
	// CheckInstalled verifies that the az CLI is installed.
	CheckInstalled(ctx context.Context) error
	// GetAccountInfo returns detailed account info.
	GetAccountInfo(ctx context.Context) (*AccountInfo, error)
}

// CLIClient implements Client using the az CLI.
type CLIClient struct {
	runner CommandRunner
}

// CommandRunner is an interface for running commands, to facilitate testing.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// OSCommandRunner implements CommandRunner using os/exec.
type OSCommandRunner struct{}

func (r *OSCommandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output() // Output() returns stdout, and error if exit code != 0
}

// NewClient creates a new Azure CLI client.
func NewClient() *CLIClient {
	return &CLIClient{
		runner: &OSCommandRunner{},
	}
}

// CheckInstalled verifies that the az CLI is installed.
func (c *CLIClient) CheckInstalled(ctx context.Context) error {
	_, err := c.runner.Run(ctx, "az", "--version")
	if err != nil {
		return fmt.Errorf("azure cli is not installed or not in PATH: %w", err)
	}
	return nil
}

// AccountInfo represents basic Azure account info.
type AccountInfo struct {
	TenantId string `json:"tenantId"`
	Name     string `json:"name"`
	User     struct {
		Name string `json:"name"`
	} `json:"user"`
}

// GetAccountInfo returns detailed account info.
func (c *CLIClient) GetAccountInfo(ctx context.Context) (*AccountInfo, error) {
	// az account show --query "{Tenant:tenantId, Subscription:name, User:user.name}" -o table
	// We'll use json for safer parsing
	out, err := c.runner.Run(ctx, "az", "account", "show", "-o", "json")
	if err != nil {
		return nil, err
	}
	var info AccountInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("failed to parse account info: %w", err)
	}
	return &info, nil
}
