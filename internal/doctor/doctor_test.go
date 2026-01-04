package doctor

import (
	"context"
	"fmt"
	"testing"

	"github.com/kewalaka/vcs-switch/internal/azure"
	"github.com/kewalaka/vcs-switch/internal/git"
)

// MockAzureClient is a mock for Azure Client
type MockAzureClient struct {
	InstallErr error
}

func (m *MockAzureClient) CheckInstalled(ctx context.Context) error { return m.InstallErr }
func (m *MockAzureClient) GetAccountInfo(ctx context.Context) (*azure.AccountInfo, error) {
	return &azure.AccountInfo{}, nil
}

// MockGitClient is a mock for Git Client
type MockGitClient struct {
	GCMErr error
}

func (m *MockGitClient) CheckGCMInstalled(ctx context.Context) error { return m.GCMErr }
func (m *MockGitClient) GenerateIncludeFile(path string, cfg git.IncludeConfig, force bool) error {
	return nil
}
func (m *MockGitClient) ListConfig(ctx context.Context, path string) (map[string]string, error) {
	return nil, nil
}
func (m *MockGitClient) CheckGPGInstalled(ctx context.Context) error { return nil }
func (m *MockGitClient) ListGPGKeys(ctx context.Context) ([]git.GPGKey, error) {
	return []git.GPGKey{{ID: "12345", Email: "test@example.com"}}, nil
}
func (m *MockGitClient) GetGlobalCredentialHelper(ctx context.Context) ([]string, error) {
	return []string{"osxkeychain"}, nil
}

func TestDoctor_CheckAll(t *testing.T) {
	tests := []struct {
		name       string
		azErr      error
		gcmErr     error
		wantPassed []bool // Order: Az, GCM
	}{
		{
			name:       "All Good",
			azErr:      nil,
			gcmErr:     nil,
			wantPassed: []bool{true, true, true, true},
		},
		{
			name:       "Az Missing",
			azErr:      fmt.Errorf("missing"),
			gcmErr:     nil,
			wantPassed: []bool{false, true, true, true},
		},
		{
			name:       "GCM Missing",
			azErr:      nil,
			gcmErr:     fmt.Errorf("missing"),
			wantPassed: []bool{true, false, true, true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := New(&MockAzureClient{InstallErr: tt.azErr}, &MockGitClient{GCMErr: tt.gcmErr})
			results := doc.CheckAll(context.Background())

			if len(results) != 4 {
				t.Fatalf("expected 4 results, got %d", len(results))
			}

			for i, r := range results {
				if r.Passed != tt.wantPassed[i] {
					t.Errorf("Check %s passed=%v, want %v", r.Name, r.Passed, tt.wantPassed[i])
				}
			}
		})
	}
}
