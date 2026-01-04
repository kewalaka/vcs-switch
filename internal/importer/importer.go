package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gitconfig "github.com/go-git/go-git/v5/plumbing/format/config"
	"github.com/kewalaka/vcs-switch/internal/config"
	"github.com/kewalaka/vcs-switch/internal/git"
)

// Run executes the import process.
func Run(ctx context.Context) error {
	loader, err := config.NewLoader()
	if err != nil {
		return err
	}
	cfg, err := loader.Load()
	if err != nil {
		return err
	}

	gitClient := git.NewClient()
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	gitconfigPath := filepath.Join(home, ".gitconfig")

	// 1. Scan the main .gitconfig for a global identity
	fmt.Println("🔍 Scanning ~/.gitconfig for global identity...")
	mainConfigMap, err := gitClient.ListConfig(context.Background(), gitconfigPath)
	if err == nil {
		globalUser := config.GitUser{
			Name:  mainConfigMap["user.name"],
			Email: mainConfigMap["user.email"],
		}
		if globalUser.Name != "" || globalUser.Email != "" {
			profile := config.Profile{
				Description: "Global Git Identity",
				User:        globalUser,
				GitConfig:   make(map[string]string),
			}
			// Extract signing key if present
			if sk := mainConfigMap["user.signingkey"]; sk != "" {
				profile.User.SigningKey = sk
			}

			// Try to infer tenant ID for global account too
			if tid := inferTenantID(home, globalUser.Email); tid != "" {
				profile.ADO = &config.ADOConfig{TenantID: tid}
			}

			cfg.Profiles["personal"] = profile
			fmt.Printf("  ✅ Found global identity: %s <%s>\n", globalUser.Name, globalUser.Email)

			// Heuristic: If we are currently in a directory that isn't covered by an includeIf,
			// let's try to link its parent to 'personal'
			cwd, _ := os.Getwd()
			if cwd != "" {
				// If CWD is under ~/src/, find the second level (e.g., ~/src/kewalaka)
				srcPrefix := filepath.Join(home, "src")
				if strings.HasPrefix(cwd, srcPrefix) {
					rel, _ := filepath.Rel(srcPrefix, cwd)
					parts := strings.Split(rel, string(filepath.Separator))
					if len(parts) >= 1 && parts[0] != "" {
						pattern := fmt.Sprintf("~/src/%s/**", parts[0])
						cfg.AutoSwitch[pattern] = "personal"
						fmt.Printf("    🔗 Linked pattern '%s' -> personal\n", pattern)
					}
				}
			}
		}
	}

	// 2. Scan for includeIf directives
	fmt.Println("🔍 Scanning ~/.gitconfig for includes...")

	includes, err := findIncludes(gitconfigPath)
	if err != nil {
		return fmt.Errorf("failed to parse ~/.gitconfig: %w", err)
	}

	if len(includes) == 0 {
		fmt.Println("No [includeIf] directives found in ~/.gitconfig.")
		return nil
	}

	paramsUpdated := false
	fmt.Printf("Found %d includes. Processing...\n", len(includes))

	for _, inc := range includes {
		// Infer profile name from filename: .gitconfig-work -> work
		base := filepath.Base(inc.path)
		profileName := strings.TrimPrefix(base, ".gitconfig-")
		if profileName == base {
			profileName = strings.TrimPrefix(base, ".")
		}

		fmt.Printf("  • Found profile '%s' (dir: %s)\n", profileName, inc.gitdir)

		// Resolve path (handle ~ and relative paths)
		absPath := inc.path
		if strings.HasPrefix(absPath, "~/") {
			absPath = filepath.Join(home, absPath[2:])
		} else if !filepath.IsAbs(absPath) {
			absPath = filepath.Join(home, absPath)
		}

		// Parse the config file
		// We still use gitClient (exec) here for the *values* because go-git parser
		// might not handle system-level value resolution exactly like native git in all edge cases,
		// and we want exact compatibility for value extraction.
		configMap, err := gitClient.ListConfig(ctx, absPath)
		if err != nil {
			fmt.Printf("    ⚠️  Failed to read config file %s: %v. Skipping.\n", absPath, err)
			continue
		}

		// Build Profile
		profile := config.Profile{
			Description: fmt.Sprintf("Imported from %s", base),
			GitConfig:   make(map[string]string),
		}

		// Extract Known Fields
		if name, ok := configMap["user.name"]; ok {
			profile.User.Name = name
			delete(configMap, "user.name")
		}
		if email, ok := configMap["user.email"]; ok {
			profile.User.Email = email
			delete(configMap, "user.email")
		}

		// Detect ADO configuration from credential settings
		var adoOrgs []string
		for k := range configMap {
			// Look for credential."https://dev.azure.com/org-name".usehttppath
			// The key format is: credential.https://dev.azure.com/org-name.usehttppath=true
			if strings.HasPrefix(k, "credential.https://dev.azure.com/") {
				// Extract the URL between "credential." and the next property (e.g., ".usehttppath")
				// Remove "credential." prefix
				withoutPrefix := strings.TrimPrefix(k, "credential.")

				// Find the last dot which separates the URL from the property name
				lastDot := strings.LastIndex(withoutPrefix, ".")
				if lastDot > 0 {
					orgURL := withoutPrefix[:lastDot]
					if !contains(adoOrgs, orgURL) {
						adoOrgs = append(adoOrgs, orgURL)
					}
				}
			}
		}

		// If we found ADO orgs, create ADO config
		if len(adoOrgs) > 0 {
			// Try to infer tenant ID from Azure CLI profile
			tenantID := inferTenantID(home, profile.User.Email)

			profile.ADO = &config.ADOConfig{
				TenantID:      tenantID,
				Organizations: adoOrgs,
			}
			fmt.Printf("    🔵 Detected ADO organization(s): %v\n", adoOrgs)
			if tenantID != "" {
				fmt.Printf("    ✅ Inferred tenant ID: %s\n", tenantID)
			} else {
				fmt.Printf("    ⚠️  Could not infer tenant_id - set manually in config\n")
			}
		}

		for k, v := range configMap {
			profile.GitConfig[k] = v
		}

		// Merge into Config
		if _, exists := cfg.Profiles[profileName]; exists {
			fmt.Printf("    ⚠️  Profile '%s' already exists. Skipping overwrite.\n", profileName)
		} else {
			cfg.Profiles[profileName] = profile
			fmt.Printf("    ✅ Imported profile '%s'\n", profileName)
			paramsUpdated = true
		}

		// Link AutoSwitch
		if inc.gitdir != "" {
			pattern := inc.gitdir
			if strings.HasSuffix(pattern, "/") {
				pattern += "**"
			} else if !strings.HasSuffix(pattern, "**") {
				pattern += "/**"
			}

			if existingProfile, exists := cfg.AutoSwitch[pattern]; exists {
				if existingProfile != profileName {
					fmt.Printf("    ⚠️  Pattern '%s' is already mapped to '%s'. Skipping.\n", pattern, existingProfile)
				}
			} else {
				cfg.AutoSwitch[pattern] = profileName
				fmt.Printf("    🔗 Linked pattern '%s' -> %s\n", pattern, profileName)
				paramsUpdated = true
			}
		}
	}

	if paramsUpdated {
		if err := loader.Save(cfg); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}
		fmt.Println("\n✨ Configuration updated successfully!")
	} else {
		fmt.Println("\nNo changes made.")
	}

	return nil
}

type includeDirective struct {
	gitdir string
	path   string
}

// findIncludes parses .gitconfig using go-git parser
func findIncludes(path string) ([]includeDirective, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	decoder := gitconfig.NewDecoder(f)
	cfg := &gitconfig.Config{}
	if err := decoder.Decode(cfg); err != nil {
		return nil, fmt.Errorf("failed to decode gitconfig: %w", err)
	}

	var includes []includeDirective

	for _, subsection := range cfg.Sections {
		// go-git parses [includeIf "condition"] as Section{Name: "includeIf", Subsections: ...}
		if subsection.Name != "includeIf" {
			continue
		}

		for _, sub := range subsection.Subsections {
			// sub.Name is the condition, e.g. "gitdir:~/code/"
			if !strings.HasPrefix(sub.Name, "gitdir:") {
				continue
			}

			gitdir := strings.TrimPrefix(sub.Name, "gitdir:")

			// Find the 'path' option inside this subsection
			for _, opt := range sub.Options {
				if opt.Key == "path" {
					includes = append(includes, includeDirective{
						gitdir: gitdir,
						path:   opt.Value,
					})
				}
			}
		}
	}

	return includes, nil
}

// azureSubscription represents a subscription entry in azureProfile.json
type azureSubscription struct {
	User struct {
		Name string `json:"name"`
	} `json:"user"`
	TenantID string `json:"tenantId"`
}

// azureProfile represents the structure of ~/.azure/azureProfile.json
type azureProfile struct {
	Subscriptions []azureSubscription `json:"subscriptions"`
}

// inferTenantID attempts to find the tenant ID for a given email from Azure CLI profile
// If multiple tenants are found, it selects the one with the most subscriptions (primary tenant)
func inferTenantID(homeDir, email string) string {
	if email == "" {
		return ""
	}

	azureProfilePath := filepath.Join(homeDir, ".azure", "azureProfile.json")
	data, err := os.ReadFile(azureProfilePath)
	if err != nil {
		// Azure CLI not configured or file doesn't exist
		return ""
	}

	// Strip BOM if present (Azure CLI sometimes adds it)
	data = stripBOM(data)

	var profile azureProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return ""
	}

	// Count subscriptions per tenant for this email
	tenantCounts := make(map[string]int)
	for _, sub := range profile.Subscriptions {
		if strings.EqualFold(sub.User.Name, email) {
			tenantCounts[sub.TenantID]++
		}
	}

	if len(tenantCounts) == 0 {
		return ""
	}

	// If only one tenant, return it
	if len(tenantCounts) == 1 {
		for tenantID := range tenantCounts {
			return tenantID
		}
	}

	// Multiple tenants found - pick the one with most subscriptions
	var primaryTenant string
	maxCount := 0
	for tenantID, count := range tenantCounts {
		if count > maxCount {
			maxCount = count
			primaryTenant = tenantID
		}
	}

	// Log all available tenants for transparency
	fmt.Printf("    ℹ️  Multiple tenants found for %s:\n", email)
	for tenantID, count := range tenantCounts {
		marker := "  "
		if tenantID == primaryTenant {
			marker = "→ "
		}
		fmt.Printf("       %s%s (%d subscription%s)\n", marker, tenantID, count, plural(count))
	}
	fmt.Printf("    ℹ️  Selected primary tenant (edit config to change)\n")

	return primaryTenant
}

// plural returns "s" if count != 1, otherwise empty string
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// contains checks if a string slice contains a value
func contains(slice []string, val string) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}

// stripBOM removes UTF-8 BOM from byte slice if present
func stripBOM(data []byte) []byte {
	// UTF-8 BOM is EF BB BF
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	return data
}
