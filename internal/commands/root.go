package commands

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/go-logr/logr"
	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
)

var (
	cfgFile      string
	profile      string
	outputFormat string
	orgOverride  string // Override organization from profile
	maxRPS       int
	maxRetries   int
	// configErr is why the config file could not be read; commands that use or save it fail with it
	configErr error

	// Version information (set by main package)
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"
)

// SetVersion sets version information from main
func SetVersion(v, commit, date string) {
	version = v
	gitCommit = commit
	buildDate = date
	rootCmd.Version = v
	rootCmd.SetVersionTemplate(fmt.Sprintf("o2 {{.Version}} (commit %s, built %s)\n", gitCommit, buildDate))
}

var rootCmd = &cobra.Command{
	Use:   "o2",
	Short: "OpenObserve CLI - Manage OpenObserve resources from the command line",
	Long: `O2 is a command-line interface for managing OpenObserve resources.

It creates, updates, deletes, and queries OpenObserve resources such as
dashboards, alerts, pipelines, and functions. It works with OpenObserve
open source, Enterprise, and Cloud.

Connection settings come from, highest priority first: command-line flags,
the OPENOBSERVE_ENDPOINT, OPENOBSERVE_USERNAME, OPENOBSERVE_PASSWORD and
OPENOBSERVE_ORG_ID environment variables, then the profile selected with
--profile or O2_PROFILE in ~/.o2/config.yaml.`,
	Example: `  o2 configure                       # Setup credentials
  o2 status                          # Check the connection and server edition
  o2 dashboard list                  # List dashboards in the default folder
  o2 dashboard create -f dash.json   # Create dashboard from file
  o2 alert list --enabled-only       # List enabled alerts`,
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Root returns the command tree, for generating documentation
func Root() *cobra.Command {
	return rootCmd
}

// Execute runs the CLI and prints a failure as one line on stderr; ExitCode gives the process status for the result
func Execute() error {
	refusedWrites.reset()
	cliRefusal.reset()
	cmd, err := rootCmd.ExecuteC()
	// A refused or cut reply always fails the command; the command's own error is kept, as it may name progress already made.
	if first := cliRefusal.get(); first != nil {
		// A silent outcome such as diff's "differences found" rests on replies the latch refused, so the refusal is the error.
		if silent := (*exitError)(nil); errors.As(err, &silent) && silent.silent {
			err = nil
		}
		err = withLatched(err, first)
	}
	if err == nil {
		return nil
	}
	var ee *exitError
	if !errors.As(err, &ee) && cmd != nil {
		if code, convErr := strconv.Atoi(cmd.Annotations[errorExitCodeAnnotation]); convErr == nil {
			ee = &exitError{code: code, err: err}
			err = ee
		}
	}
	if ee != nil && ee.silent {
		return err
	}
	path := rootCmd.CommandPath()
	if cmd != nil {
		path = cmd.CommandPath()
	}
	output.PrintError(errorMessage(path, err))
	return err
}

func init() {
	// Client code logs through controller-runtime; without a logger it warns on stderr after 30s.
	ctrllog.SetLogger(logr.Discard())
	output.MessageFilter = guardMessage
	cobra.OnInitialize(initConfig)

	// Global flags
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.o2/config.yaml)")
	rootCmd.PersistentFlags().StringVar(&profile, "profile", "default", "use a specific profile (env: O2_PROFILE)")
	rootCmd.PersistentFlags().StringVar(&orgOverride, "org", "", "organization identifier or name (env: OPENOBSERVE_ORG_ID)")
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "table", "output format (table|json|yaml|wide; get commands also take crd, an operator CRD)")
	rootCmd.PersistentFlags().IntVar(&maxRPS, "max-rps", 0, "most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)")
	rootCmd.PersistentFlags().IntVar(&maxRetries, "max-retries", 5, "times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES)")
	rootCmd.PersistentFlags().BoolVar(&readOnly, "read-only", false, "send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)")

	// Add subcommands
	rootCmd.AddCommand(newConfigureCmd())
	rootCmd.AddCommand(newStatusCmd())

	// kubectl-style verb commands
	rootCmd.AddCommand(newListCmd())   // o2 list <resource>
	rootCmd.AddCommand(newGetCmd())    // o2 get <resource> <name>
	rootCmd.AddCommand(newCreateCmd()) // o2 create <resource> -f file
	rootCmd.AddCommand(newUpdateCmd()) // o2 update <resource> -f file
	rootCmd.AddCommand(newDeleteCmd()) // o2 delete <resource> <name>

	// Keep existing structure for backwards compatibility
	rootCmd.AddCommand(newOrganizationCmd())
	rootCmd.AddCommand(newDashboardCmd())
	rootCmd.AddCommand(newAlertCmd())
	rootCmd.AddCommand(newPipelineCmd())
	rootCmd.AddCommand(newFunctionCmd())
	rootCmd.AddCommand(newDestinationCmd())
	rootCmd.AddCommand(newTemplateCmd())
	rootCmd.AddCommand(newFolderCmd())
	rootCmd.AddCommand(newPromRuleCmd())
	rootCmd.AddCommand(newRumTokenCmd())
	rootCmd.AddCommand(newStreamCmd())
	rootCmd.AddCommand(newSavedViewCmd())
	rootCmd.AddCommand(newReportCmd())
	rootCmd.AddCommand(newSLOCmd())
	rootCmd.AddCommand(newSyntheticCmd())

	// Operator CRD round trip: export to files, then apply or compare them
	rootCmd.AddCommand(newExportCmd())
	rootCmd.AddCommand(newApplyCmd())
	rootCmd.AddCommand(newDiffCmd())
	addRegisteredCommands(rootCmd)
	addCRDFlagsToGets(rootCmd)
}

func initConfig() {
	path, err := configFilePath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	// Viper is process-global, so an in-process rerun would otherwise keep the previous file's profiles.
	viper.Reset()
	viper.SetConfigFile(path)
	viper.SetConfigType("yaml")
	configErr = nil
	// The file is read once and parsed from memory, so a pipe is never opened twice; a missing file is fine.
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		configErr = fmt.Errorf("failed to read config file %s: %w; fix it, or pass --config with another file", path, yamlValueFreeError(err))
	default:
		if err := viper.ReadConfig(bytes.NewReader(data)); err != nil {
			configErr = fmt.Errorf("failed to read config file %w; fix it, or pass --config with another file", yamlFileError(path, data, err))
		}
	}
}

// configFilePath returns --config when given, else the default ~/.o2/config.yaml
func configFilePath() (string, error) {
	if cfgFile != "" {
		return cfgFile, nil
	}
	return config.DefaultConfigFile()
}
