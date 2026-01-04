package azure

import (
	"context"
	"fmt"
	"testing"
)

// MockRunner is a mock implementation of CommandRunner.
type MockRunner struct {
	CapturedName string
	CapturedArgs []string
	MockOutput   []byte
	MockError    error
}

func (m *MockRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	m.CapturedName = name
	m.CapturedArgs = args
	return m.MockOutput, m.MockError
}

func TestCheckInstalled(t *testing.T) {
	mock := &MockRunner{
		MockOutput: []byte("azure-cli 2.40.0"),
	}
	client := &CLIClient{runner: mock}

	if err := client.CheckInstalled(context.Background()); err != nil {
		t.Errorf("CheckInstalled() error = %v, want nil", err)
	}

	if mock.CapturedName != "az" {
		t.Errorf("expected command az, got %s", mock.CapturedName)
	}
}

func TestCheckInstalled_Error(t *testing.T) {
	mock := &MockRunner{
		MockError: fmt.Errorf("command not found"),
	}
	client := &CLIClient{runner: mock}

	if err := client.CheckInstalled(context.Background()); err == nil {
		t.Error("CheckInstalled() expected error, got nil")
	}
}

func TestGetAccountInfo(t *testing.T) {
	mockJSON := `{
		"tenantId": "0000-1111-2222-3333",
		"name": "Test Subscription",
		"user": {
			"name": "test@example.com"
		}
	}`
	mock := &MockRunner{
		MockOutput: []byte(mockJSON),
	}
	client := &CLIClient{runner: mock}

	info, err := client.GetAccountInfo(context.Background())
	if err != nil {
		t.Fatalf("GetAccountInfo() error = %v", err)
	}

	if info.TenantId != "0000-1111-2222-3333" {
		t.Errorf("TenantId = %s, want 0000-1111-2222-3333", info.TenantId)
	}
	if info.Name != "Test Subscription" {
		t.Errorf("Name = %s, want Test Subscription", info.Name)
	}
	if info.User.Name != "test@example.com" {
		t.Errorf("User.Name = %s, want test@example.com", info.User.Name)
	}
}
