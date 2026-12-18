package commands

import (
	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List OpenObserve resources",
		Long:  `List various OpenObserve resources like dashboards, alerts, pipelines, etc.`,
		Example: `  o2 list organizations         # List all organizations
  o2 list dashboard             # List dashboards
  o2 list alert                 # List alerts
  o2 list pipeline              # List pipelines
  o2 list function              # List functions
  o2 list destination           # List destinations
  o2 list template              # List alert templates
  o2 list folder                # List folders`,
	}

	// Add resource-specific list commands
	cmd.AddCommand(newListOrganizationsCmd())
	cmd.AddCommand(newListDashboardsCmd())
	cmd.AddCommand(newListAlertsCmd())
	cmd.AddCommand(newListPipelinesCmd())
	cmd.AddCommand(newListFunctionsCmd())
	cmd.AddCommand(newListDestinationsCmd())
	cmd.AddCommand(newListTemplatesCmd())
	cmd.AddCommand(newListFoldersCmd())

	return cmd
}

// Wrapper commands that call the actual list implementations

func newListOrganizationsCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "organizations",
		Aliases: []string{"orgs", "org"},
		Short:   "List all organizations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOrganizationList()
		},
	}
}

func newListDashboardsCmd() *cobra.Command {
	var folder string

	cmd := &cobra.Command{
		Use:     "dashboard",
		Aliases: []string{"dashboards", "dash"},
		Short:   "List dashboards",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDashboardList(folder)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "default", "filter by folder name")

	return cmd
}

func newListAlertsCmd() *cobra.Command {
	var folder string
	var enabledOnly bool

	cmd := &cobra.Command{
		Use:     "alert",
		Aliases: []string{"alerts"},
		Short:   "List alerts",
		Long:    longListAlert,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertList(folder, enabledOnly)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "filter by folder")
	cmd.Flags().BoolVar(&enabledOnly, "enabled-only", false, "show only enabled alerts")

	return cmd
}

func newListPipelinesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "pipeline",
		Aliases: []string{"pipelines", "pipe"},
		Short:   "List pipelines",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineList()
		},
	}
}

func newListFunctionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "function",
		Aliases: []string{"functions", "func"},
		Short:   "List functions",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionList()
		},
	}
}

func newListDestinationsCmd() *cobra.Command {
	var destType string

	cmd := &cobra.Command{
		Use:     "destination",
		Aliases: []string{"destinations", "dest"},
		Short:   "List destinations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDestinationList(destType)
		},
	}

	cmd.Flags().StringVar(&destType, "type", "", "filter by type (http|email|sns)")

	return cmd
}

func newListTemplatesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "template",
		Aliases: []string{"templates"},
		Short:   "List alert templates",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTemplateList()
		},
	}
}

func newListFoldersCmd() *cobra.Command {
	var folderType string

	cmd := &cobra.Command{
		Use:     "folder",
		Aliases: []string{"folders"},
		Short:   "List folders",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderList(folderType)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)

	return cmd
}
