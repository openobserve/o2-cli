package commands

import (
	"github.com/spf13/cobra"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get OpenObserve resources",
		Long:  longGet,
		Example: `  o2 get template StandardAlert
  o2 get destination slack-webhook
  o2 get pipeline my-pipeline
  o2 get alert high-error-rate -o crd --config-ref openobserve-prod > alert.yaml`,
	}

	// Add resource-specific get commands
	cmd.AddCommand(newGetOrganizationCmd())
	cmd.AddCommand(newGetTemplateCmd())
	cmd.AddCommand(newGetDestinationCmd())
	cmd.AddCommand(newGetPipelineCmd())
	cmd.AddCommand(newGetFunctionCmd())
	cmd.AddCommand(newGetDashboardCmd())
	cmd.AddCommand(newGetAlertCmd())
	cmd.AddCommand(newGetFolderCmd())

	return cmd
}

func newGetFunctionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "function <function-name>",
		Aliases: []string{"functions", "func"},
		Short:   "Get a function",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionGet(args[0])
		},
	}
}

func newGetTemplateCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "template <template-name>",
		Aliases: []string{"templates"},
		Short:   "Get a template",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTemplateGet(args[0])
		},
	}
}

func newGetDestinationCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "destination <destination-name>",
		Aliases: []string{"destinations", "dest"},
		Short:   "Get a destination",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDestinationGet(args[0])
		},
	}
}

func newGetPipelineCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "pipeline <pipeline-name>",
		Aliases: []string{"pipelines", "pipe"},
		Short:   "Get a pipeline",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineGet(args[0])
		},
	}
}

func newGetDashboardCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "dashboard <dashboard-id>",
		Aliases: []string{"dashboards", "dash"},
		Short:   "Get a dashboard",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDashboardGet(args[0])
		},
	}
}

func newGetOrganizationCmd() *cobra.Command {
	var showSummary bool

	cmd := &cobra.Command{
		Use:     "organization <org-name>",
		Aliases: []string{"organizations", "org", "orgs"},
		Short:   "Get organization details or summary",
		Long:    longOrganizationGet,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			orgName := args[0]
			if showSummary {
				return runOrganizationSummary(orgName)
			}
			return runOrganizationGet(orgName)
		},
	}

	cmd.Flags().BoolVar(&showSummary, "summary", false, "show organization summary statistics")

	return cmd
}

func newGetAlertCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:     "alert <alert-name>",
		Aliases: []string{"alerts"},
		Short:   "Get an alert",
		Long:    longAlertLookup,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertGet(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (service accounts may need this)")
	return cmd
}

func newGetFolderCmd() *cobra.Command {
	var folderType string
	var byID bool

	cmd := &cobra.Command{
		Use:     "folder <folder-name-or-id>",
		Aliases: []string{"folders"},
		Short:   "Get folder details",
		Long:    longGetFolder,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderGet(args[0], folderType, byID)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().BoolVar(&byID, "by-id", false, "only look the argument up as a folder ID (default: ID first, then name)")

	return cmd
}
