package commands

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"golang.org/x/term"
)

// configKeys are the profile settings that `configure get` and `configure set` accept
var configKeys = []string{"endpoint", "organization", "username", "password", "token", "tls_verify"}

// secretKeys are never echoed back by `configure get`
var secretKeys = map[string]bool{"password": true, "token": true}

// stdinReader is shared by every prompt so input buffered by one prompt is not lost to the next
var stdinReader = bufio.NewReader(os.Stdin)

func newConfigureCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "configure",
		Short: "Configure O2 CLI settings and credentials",
		Long: `Configure OpenObserve connection settings and credentials.

This command sets up a profile with endpoint, organization, and credentials,
and saves it to ~/.o2/config.yaml (or --config) readable by the owner only.`,
		Example: `  o2 configure                                          # Interactive setup for default profile
  o2 configure --profile dev                            # Setup dev profile
  o2 configure set endpoint https://o2.example.com --profile dev
  o2 configure get endpoint                             # Show one value (secrets are masked)
  o2 configure list                                     # List all profiles`,
		RunE: runConfigure,
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List all configured profiles",
		RunE:  listProfiles,
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "get <key>",
		Short: "Get a configuration value (password and token are masked)",
		Long:  "Get a value from the selected profile. Keys: " + strings.Join(configKeys, ", "),
		Args:  cobra.ExactArgs(1),
		RunE:  getConfigValue,
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a configuration value",
		Long:  "Set a value in the selected profile. Keys: " + strings.Join(configKeys, ", "),
		Args:  cobra.ExactArgs(2),
		RunE:  setConfigValue,
	})

	return cmd
}

func runConfigure(cmd *cobra.Command, args []string) error {
	if configErr != nil {
		return configErr
	}
	name := activeProfileName()
	fmt.Printf("Configuring O2 CLI for profile: %s\n", name)
	fmt.Println()

	endpoint, err := promptInput("OpenObserve Endpoint URL", "https://api.openobserve.ai")
	if err != nil {
		return err
	}
	organization, err := promptInput("Organization", "default")
	if err != nil {
		return err
	}
	username, err := promptInput("Username", "")
	if err != nil {
		return err
	}

	fmt.Println("\nAccount type:")
	fmt.Println("1. User account (uses password)")
	fmt.Println("2. Service account (uses token)")
	accountType, err := promptInput("Select account type (1 or 2)", "1")
	if err != nil {
		return err
	}
	secretLabel := "Password"
	if accountType == "2" {
		secretLabel = "Service Account Token"
	}
	secret, err := promptSecret(secretLabel)
	if err != nil {
		return err
	}

	profileKey := fmt.Sprintf("profiles.%s", name)
	if old := viper.GetString(profileKey + ".endpoint"); old != "" && !config.SameEndpoint(old, endpoint) {
		// A tls_verify: false was chosen for the old host, not for this one.
		viper.Set(profileKey+".tls_verify", true)
	}
	viper.Set(profileKey+".endpoint", endpoint)
	viper.Set(profileKey+".organization", organization)
	viper.Set(profileKey+".username", username)
	if accountType == "2" {
		viper.Set(profileKey+".token", secret)
		viper.Set(profileKey+".password", "")
		fmt.Println("\nConfigured as SERVICE ACCOUNT (using token for authentication)")
	} else {
		viper.Set(profileKey+".password", secret)
		viper.Set(profileKey+".token", "")
		fmt.Println("\nConfigured as USER ACCOUNT (using password for authentication)")
	}

	path, err := saveConfig()
	if err != nil {
		return err
	}

	fmt.Printf("\nConfiguration saved to %s\n", path)
	fmt.Printf("Profile '%s' configured successfully!\n", name)
	return nil
}

func listProfiles(cmd *cobra.Command, args []string) error {
	if configErr != nil {
		return configErr
	}
	profiles := config.ListProfiles()
	if len(profiles) == 0 {
		fmt.Println("No profiles configured. Run 'o2 configure' to setup.")
		return nil
	}
	sort.Strings(profiles)

	fmt.Println("Configured profiles:")
	for _, name := range profiles {
		endpoint := viper.GetString(fmt.Sprintf("profiles.%s.endpoint", name))
		org := viper.GetString(fmt.Sprintf("profiles.%s.organization", name))
		username := viper.GetString(fmt.Sprintf("profiles.%s.username", name))
		hasToken := viper.GetString(fmt.Sprintf("profiles.%s.token", name)) != ""
		hasPassword := viper.GetString(fmt.Sprintf("profiles.%s.password", name)) != ""

		accountType := "Unknown"
		if hasToken {
			accountType = "Service Account"
		} else if hasPassword {
			accountType = "User Account"
		}

		fmt.Printf("  %s:\n", name)
		fmt.Printf("    Type: %s\n", accountType)
		fmt.Printf("    Endpoint: %s\n", shownEndpoint(endpoint))
		fmt.Printf("    Organization: %s\n", org)
		fmt.Printf("    Username: %s\n", username)
	}
	return nil
}

func getConfigValue(cmd *cobra.Command, args []string) error {
	key := args[0]
	if err := checkConfigKey(key); err != nil {
		return err
	}
	if configErr != nil {
		return configErr
	}
	name := activeProfileName()
	value := viper.GetString(fmt.Sprintf("profiles.%s.%s", name, key))
	if value == "" {
		return fmt.Errorf("key '%s' not found in profile '%s'", key, name)
	}
	switch {
	case secretKeys[key]:
		value = "********"
	case key == "endpoint":
		value = shownEndpoint(value)
	}
	fmt.Println(value)
	return nil
}

func setConfigValue(cmd *cobra.Command, args []string) error {
	key, raw := args[0], args[1]
	if err := checkConfigKey(key); err != nil {
		return err
	}
	name := activeProfileName()
	profileKey := fmt.Sprintf("profiles.%s", name)

	var value interface{} = raw
	if key == "tls_verify" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("tls_verify must be true or false, got '%s'", raw)
		}
		value = b
	}
	if old := viper.GetString(profileKey + ".endpoint"); key == "endpoint" && old != "" && !config.SameEndpoint(old, raw) {
		// The stored secrets and a tls_verify: false were given for the old host; keeping them would send them to the new one.
		viper.Set(profileKey+".password", "")
		viper.Set(profileKey+".token", "")
		viper.Set(profileKey+".tls_verify", true)
		fmt.Fprintf(os.Stderr, "The endpoint changed, so profile '%s' no longer has a password or token and verifies TLS; set them again\n", name)
	}
	viper.Set(profileKey+"."+key, value)
	// A profile authenticates with one secret, so setting one clears the other; viper keeps a file value under a nil override, so blank it.
	switch key {
	case "password":
		viper.Set(profileKey+".token", "")
	case "token":
		viper.Set(profileKey+".password", "")
	}

	path, err := saveConfig()
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Set %s for profile '%s' in %s\n", key, name, path)
	return nil
}

func checkConfigKey(key string) error {
	for _, k := range configKeys {
		if k == key {
			return nil
		}
	}
	return fmt.Errorf("unknown key '%s': use one of %s", key, strings.Join(configKeys, ", "))
}

// saveConfig writes viper's settings to the active config file with owner-only permissions
func saveConfig() (string, error) {
	// Writing over a file that did not load would replace every profile in it with the one being set.
	if configErr != nil {
		return "", configErr
	}
	path, err := configFilePath()
	if err != nil {
		return "", err
	}
	if err := config.Write(path); err != nil {
		return "", err
	}
	if cfgFile == "" {
		// Only the default ~/.o2 is ours to tighten; a --config path may sit in a shared directory.
		if err := os.Chmod(filepath.Dir(path), config.DirPerm); err != nil {
			return "", fmt.Errorf("failed to restrict permissions on %s: %w", filepath.Dir(path), err)
		}
	}
	return path, nil
}

func promptInput(label, defaultValue string) (string, error) {
	if defaultValue != "" {
		fmt.Printf("%s [%s]: ", label, defaultValue)
	} else {
		fmt.Printf("%s: ", label)
	}
	line, err := readAnswer(label)
	if err != nil {
		return "", err
	}
	input := strings.TrimSpace(line)
	if input == "" {
		return defaultValue, nil
	}
	return input, nil
}

// promptSecret reads a secret without echoing it when stdin is a terminal
func promptSecret(label string) (string, error) {
	fmt.Printf("%s: ", label)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := readAnswer(label)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	secret, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", strings.ToLower(label), err)
	}
	return string(secret), nil
}

// readAnswer reads one line of stdin; input that ends before the line starts is an error, so nothing is saved from it
func readAnswer(label string) (string, error) {
	line, err := stdinReader.ReadString('\n')
	switch {
	case err == nil, errors.Is(err, io.EOF) && line != "":
		return line, nil
	case errors.Is(err, io.EOF):
		return "", fmt.Errorf("input ended before %s was given; nothing was saved", strings.ToLower(label))
	default:
		return "", fmt.Errorf("failed to read %s: %w", strings.ToLower(label), err)
	}
}
