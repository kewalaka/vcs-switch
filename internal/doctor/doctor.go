package doctor

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/kewalaka/vcs-switch/internal/azure"
	"github.com/kewalaka/vcs-switch/internal/git"
)

// CheckResult represents the result of a single check.
type CheckResult struct {
	Name    string
	Passed  bool
	Message string
	FixCmd  string
}

// Doctor performs health checks on the environment.
type Doctor struct {
	azClient  azure.Client
	gitClient git.Client
}

// New creates a new Doctor.
func New(az azure.Client, g git.Client) *Doctor {
	return &Doctor{
		azClient:  az,
		gitClient: g,
	}
}

// CheckAll runs all health checks.
func (d *Doctor) CheckAll(ctx context.Context) []CheckResult {
	var results []CheckResult

	// Check 1: Azure CLI installed
	results = append(results, d.checkAzureCLI(ctx))

	// Check 2: Git Credential Manager installed
	results = append(results, d.checkGCM(ctx))

	// Check 3: GPG Installed & Keys
	results = append(results, d.checkGPG(ctx))

	// Check 4: Credential Helper (macOS only)
	results = append(results, d.checkCredentialHelper(ctx))

	return results
}

func (d *Doctor) checkCredentialHelper(ctx context.Context) CheckResult {
	res := CheckResult{Name: "Git Credential Helper"}

	if runtime.GOOS != "darwin" {
		res.Passed = true
		res.Message = "Skipped (Not macOS)"
		return res
	}

	helpers, err := d.gitClient.GetGlobalCredentialHelper(ctx)
	if err != nil {
		res.Passed = false
		res.Message = fmt.Sprintf("Failed to get credential helper: %v", err)
		return res
	}

	found := false
	for _, h := range helpers {
		if h == "manager" || h == "git-credential-manager" {
			found = true
			break
		}
	}

	if found {
		res.Passed = true
		res.Message = "Configured (manager)"
	} else {
		res.Passed = false
		res.Message = fmt.Sprintf("Git Credential Manager not found (current: %v)", helpers)
		res.FixCmd = "git config --global --replace-all credential.helper manager"
	}

	return res
}

func (d *Doctor) checkGPG(ctx context.Context) CheckResult {
	res := CheckResult{Name: "GnuPG"}

	if err := d.gitClient.CheckGPGInstalled(ctx); err != nil {
		res.Passed = false
		res.Message = "Not installed"
		res.FixCmd = "brew install gnupg"
		return res
	}

	keys, err := d.gitClient.ListGPGKeys(ctx)
	if err != nil {
		res.Passed = false
		res.Message = fmt.Sprintf("Failed to list keys: %v", err)
		return res
	}

	if len(keys) == 0 {
		res.Passed = true // Passed strictly because GPG is there, but warning
		res.Message = "Installed (No secret keys found)"
	} else {
		res.Passed = true
		var msg strings.Builder
		msg.WriteString(fmt.Sprintf("Installed (%d keys found)", len(keys)))
		for _, k := range keys {
			email := k.Email
			if email == "" {
				email = "no email"
			}
			msg.WriteString(fmt.Sprintf("\n      🔑 %s (%s)", k.ID, email))
		}
		res.Message = msg.String()
	}

	return res
}

func (d *Doctor) checkAzureCLI(ctx context.Context) CheckResult {
	res := CheckResult{Name: "Azure CLI"}
	if err := d.azClient.CheckInstalled(ctx); err != nil {
		res.Passed = false
		res.Message = fmt.Sprintf("Not found: %v", err)
		res.FixCmd = "brew install azure-cli"
	} else {
		res.Passed = true
		res.Message = "Installed"
	}
	return res
}

func (d *Doctor) checkGCM(ctx context.Context) CheckResult {
	res := CheckResult{Name: "Git Credential Manager"}
	if err := d.gitClient.CheckGCMInstalled(ctx); err != nil {
		res.Passed = false
		res.Message = fmt.Sprintf("Not found: %v", err)
		res.FixCmd = "brew install git-credential-manager"
	} else {
		res.Passed = true
		res.Message = "Installed"
	}
	return res
}

// HumanString formats the results for display.
func HumanString(results []CheckResult) string {
	var sb strings.Builder
	for _, r := range results {
		icon := "✅"
		if !r.Passed {
			icon = "❌"
		}
		fmt.Fprintf(&sb, "%s %s: %s\n", icon, r.Name, r.Message)
		if !r.Passed && r.FixCmd != "" {
			fmt.Fprintf(&sb, "   Fix: %s\n", r.FixCmd)
		}
	}
	return sb.String()
}
