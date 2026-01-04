package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/kewalaka/vcs-switch/internal/azure"
	"github.com/kewalaka/vcs-switch/internal/config"
	"github.com/kewalaka/vcs-switch/internal/doctor"
	"github.com/kewalaka/vcs-switch/internal/git"
	"github.com/kewalaka/vcs-switch/internal/importer"
	"github.com/kewalaka/vcs-switch/internal/provider"
	"github.com/kewalaka/vcs-switch/internal/provider/ado"
	"github.com/kewalaka/vcs-switch/internal/shell"
	"github.com/urfave/cli/v3"
)

func main() {
	var version = "dev"

	cmd := &cli.Command{
		Name:    "vcssw",
		Version: version,
		Usage:   "Manage multiple Git/Azure DevOps identities and contexts",
		Commands: []*cli.Command{
			{
				Name:   "init",
				Usage:  "Initialize configuration",
				Action: initAction,
			},
			{
				Name:   "doctor",
				Usage:  "Check environment health",
				Action: doctorAction,
			},
			{
				Name:   "list",
				Usage:  "List available profiles",
				Action: listAction,
			},
			{
				Name:  "use",
				Usage: "Switch to a specific profile",
				Arguments: []cli.Argument{
					&cli.StringArg{Name: "profile"},
				},
				Action: useAction,
			},
			{
				Name:   "auto",
				Usage:  "Auto-detect and switch profile based on current directory",
				Action: autoAction,
			},
			{
				Name:   "status",
				Usage:  "Show current status",
				Action: statusAction,
			},
			{
				Name:  "generate-git",
				Usage: "Generate gitconfig include files",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Overwrite existing files even if not auto-generated"},
				},
				Action: generateGitAction,
			},
			{
				Name:  "import",
				Usage: "Import profiles from ~/.gitconfig",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return importer.Run(ctx)
				},
			},
			{
				Name:  "login",
				Usage: "Authenticate current Azure DevOps profile (runs az login)",
				Action: loginAction,
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func initAction(ctx context.Context, cmd *cli.Command) error {
	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	// Check if exists
	configPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(configPath); err == nil {
		fmt.Println("Configuration already exists.")
		return nil
	}

	// Save empty default
	cfg := &config.Config{
		Profiles:   make(map[string]config.Profile),
		AutoSwitch: make(map[string]string),
	}
	if err := loader.Save(cfg); err != nil {
		return err
	}
	fmt.Println("Initialized empty configuration.")
	return nil
}

func doctorAction(ctx context.Context, cmd *cli.Command) error {
	azClient := azure.NewClient()
	gitClient := git.NewClient()
	doc := doctor.New(azClient, gitClient)

	results := doc.CheckAll(ctx)
	fmt.Print(doctor.HumanString(results))

	// Fail if any check failed
	for _, r := range results {
		if !r.Passed {
			return fmt.Errorf("health checks failed")
		}
	}
	return nil
}

func listAction(ctx context.Context, cmd *cli.Command) error {
	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	if len(cfg.Profiles) == 0 {
		fmt.Println("No profiles configured.")
		return nil
	}

	fmt.Println("Available Profiles:")
	keys := make([]string, 0, len(cfg.Profiles))
	for k := range cfg.Profiles {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, name := range keys {
		prof := cfg.Profiles[name]
		fmt.Printf("  %s: %s\n", name, prof.Description)
		if prof.ADO != nil {
			fmt.Printf("    Tenant: %s\n", prof.ADO.TenantID)
		} else {
			fmt.Printf("    Type:   Git Only\n")
		}
		fmt.Printf("    User:   %s <%s>\n", prof.User.Name, prof.User.Email)
		fmt.Println()
	}
	return nil
}

func useAction(ctx context.Context, cmd *cli.Command) error {
	profileName := cmd.StringArg("profile")
	if profileName == "" {
		return fmt.Errorf("profile name required")
	}

	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	prof, ok := cfg.Profiles[profileName]
	if !ok {
		return fmt.Errorf("profile '%s' not found", profileName)
	}

	return performSwitch(ctx, profileName, prof)
}

func autoAction(ctx context.Context, cmd *cli.Command) error {
	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current working directory: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}

	// Sort patterns by specificity (longest first) to ensure more specific patterns match first
	patterns := make([]string, 0, len(cfg.AutoSwitch))
	for pattern := range cfg.AutoSwitch {
		patterns = append(patterns, pattern)
	}
	sort.Slice(patterns, func(i, j int) bool {
		// Sort by length descending (longer = more specific)
		return len(patterns[i]) > len(patterns[j])
	})

	var matchedProfile string
	for _, pattern := range patterns {
		profile := cfg.AutoSwitch[pattern]
		
		// Expand ~ to home directory
		expandedPattern := pattern
		if strings.HasPrefix(pattern, "~/") {
			expandedPattern = filepath.Join(home, pattern[2:])
		}

		// Use doublestar for recursive globbing support
		matched, err := doublestar.Match(expandedPattern, cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: invalid pattern '%s': %v\n", pattern, err)
			continue
		}
		if matched {
			matchedProfile = profile
			break
		}
	}

	if matchedProfile == "" {
		if cfg.DefaultProfile == "" {
			return nil
		}
		matchedProfile = cfg.DefaultProfile
	}

	// Check if already active
	if os.Getenv("ADO_CONTEXT") == matchedProfile {
		return nil
	}

	prof, ok := cfg.Profiles[matchedProfile]
	if !ok {
		fmt.Fprintf(os.Stderr, "Warning: Profile '%s' is not defined.\n", matchedProfile)
		return nil
	}

	return performSwitch(ctx, matchedProfile, prof)
}

// performSwitch handles the logic of switching to a profile (login + exports)
func performSwitch(ctx context.Context, name string, prof config.Profile) error {
	fmt.Fprintf(os.Stderr, "Switching to profile: %s...\n", name)

	providers := []provider.Provider{
		ado.New(),
	}

	allEnvVars := map[string]string{
		"ADO_CONTEXT": name,
	}

	for _, p := range providers {
		if p.IsEnabled(prof) {
			if err := p.OnUse(ctx, name, prof); err != nil {
				return fmt.Errorf("provider %s failed: %w", p.Name(), err)
			}
			vars, err := p.GetEnvVars(name, prof)
			if err != nil {
				return fmt.Errorf("failed to get env vars from provider %s: %w", p.Name(), err)
			}
			for k, v := range vars {
				allEnvVars[k] = v
			}
		}
	}

	gen := shell.NewPosixGenerator()
	fmt.Print(gen.GenerateEnvExports(allEnvVars))

	fmt.Fprintf(os.Stderr, "Switched to %s\n", name)
	return nil
}

func statusAction(ctx context.Context, cmd *cli.Command) error {
	currentProfile := os.Getenv("ADO_CONTEXT")
	fmt.Println("Context Status:")
	if currentProfile != "" {
		fmt.Printf("  Active Profile: %s\n", currentProfile)
		fmt.Printf("  Organization:   %s\n", os.Getenv("ADO_ORG_URL"))
	} else {
		fmt.Println("  No active profile set (use 'vcs-switch use <profile>')")
	}

	// We could also iterate providers here for status, but for now just keep ADO check if installed
	// Or make it conditional.
	fmt.Println("\nAzure CLI Status:")
	azClient := azure.NewClient()
	// Only check if installed first
	if err := azClient.CheckInstalled(ctx); err == nil {
		info, err := azClient.GetAccountInfo(ctx)
		if err != nil {
			fmt.Printf("  Not logged in or error: %v\n", err)
		} else {
			fmt.Printf("  User:   %s\n", info.User.Name)
			fmt.Printf("  Tenant: %s\n", info.TenantId)
		}
	} else {
		fmt.Println("  Not installed.")
	}

	return nil
}

func loginAction(ctx context.Context, cmd *cli.Command) error {
	currentProfile := os.Getenv("ADO_CONTEXT")
	if currentProfile == "" {
		return fmt.Errorf("no active profile set. Run 'vcssw use <profile>' first")
	}

	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	prof, ok := cfg.Profiles[currentProfile]
	if !ok {
		return fmt.Errorf("current profile '%s' not found in config", currentProfile)
	}

	if prof.ADO == nil {
		return fmt.Errorf("profile '%s' has no Azure DevOps configuration", currentProfile)
	}

	azureConfigDir := os.Getenv("AZURE_CONFIG_DIR")
	if azureConfigDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get home directory: %w", err)
		}
		azureConfigDir = filepath.Join(home, ".vcssw", "azure", currentProfile)
	}

	fmt.Fprintf(os.Stderr, "Setting up Azure authentication for profile: %s\n", currentProfile)
	fmt.Fprintf(os.Stderr, "Config directory: %s\n", azureConfigDir)
	fmt.Fprintf(os.Stderr, "Tenant ID: %s\n", prof.ADO.TenantID)

	azClient := azure.NewClient()
	if err := azClient.CheckInstalled(ctx); err != nil {
		return fmt.Errorf("azure cli is not installed: %w", err)
	}

	fmt.Fprintf(os.Stderr, "\nRunning: az login --tenant %s\n", prof.ADO.TenantID)
	loginCmd := exec.CommandContext(ctx, "az", "login", "--tenant", prof.ADO.TenantID)
	loginCmd.Stdin = os.Stdin
	loginCmd.Stdout = os.Stderr
	loginCmd.Stderr = os.Stderr
	if err := loginCmd.Run(); err != nil {
		return fmt.Errorf("az login failed: %w", err)
	}

	if len(prof.ADO.Organizations) > 0 {
		primaryOrg := prof.ADO.Organizations[0]
		fmt.Fprintf(os.Stderr, "\nSetting default organization: %s\n", primaryOrg)
		configCmd := exec.CommandContext(ctx, "az", "devops", "configure", "--defaults", "organization="+primaryOrg, "--use-git-aliases", "true")
		configCmd.Stdin = os.Stdin
		configCmd.Stdout = os.Stderr
		configCmd.Stderr = os.Stderr
		if err := configCmd.Run(); err != nil {
			return fmt.Errorf("az devops configure failed: %w", err)
		}
	}

	fmt.Fprintf(os.Stderr, "\n✓ Azure authentication configured for profile '%s'\n", currentProfile)
	return nil
}

func generateGitAction(ctx context.Context, cmd *cli.Command) error {
	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	gitClient := git.NewClient()
	force := cmd.Bool("force")
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	fmt.Println("Generating git configurations...")

	// keys for sorting
	keys := make([]string, 0, len(cfg.Profiles))
	for k := range cfg.Profiles {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, name := range keys {
		prof := cfg.Profiles[name]
		fname := fmt.Sprintf(".gitconfig-%s", name)
		path := filepath.Join(home, fname)

		var orgs []string
		if prof.ADO != nil {
			orgs = prof.ADO.Organizations
		}

		includeCfg := git.IncludeConfig{
			Name:          prof.User.Name,
			Email:         prof.User.Email,
			Organizations: orgs,
			ExtraConfig:   prof.GitConfig,
		}

		if err := gitClient.GenerateIncludeFile(path, includeCfg, force); err != nil {
			fmt.Printf("❌ Failed to generate %s: %v\n", fname, err)
		} else {
			fmt.Printf("✅ Generated %s\n", path)
		}
	}

	fmt.Println("\nUpdate your ~/.gitconfig with the following [includeIf] directives:")

	// Create a map of profile -> []dirs
	profDirs := make(map[string][]string)
	for dir, prof := range cfg.AutoSwitch {
		profDirs[prof] = append(profDirs[prof], dir)
	}

	for _, name := range keys {
		dirs := profDirs[name]
		for _, dir := range dirs {
			fmt.Printf("\n[includeIf \"gitdir:%s\"]\n", dir)
			fmt.Printf("    path = ~/.gitconfig-%s\n", name)
		}
	}

	return nil
}
