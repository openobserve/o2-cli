package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update OpenObserve resources",
		Long:  longUpdate,
		Example: `  o2 update template -f template.json
  o2 update alert high-error-rate -f alert.json
  o2 update dashboard 7417863561566760960 -f dashboard.json --folder production
  o2 update pipeline -f pipeline.yaml --crd`,
	}

	// Add resource-specific update commands
	cmd.AddCommand(newUpdateTemplateCmd())
	cmd.AddCommand(newUpdateDestinationCmd())
	cmd.AddCommand(newUpdatePipelineCmd())
	cmd.AddCommand(newUpdateFunctionCmd())
	cmd.AddCommand(newUpdateAlertCmd())
	cmd.AddCommand(newUpdateDashboardCmd())
	cmd.AddCommand(newUpdateFolderCmd())

	return cmd
}

func newUpdateFunctionCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "function [function-name]",
		Aliases: []string{"functions", "func"},
		Short:   "Update a function",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var functionName string
			if len(args) > 0 {
				functionName = args[0]
			}

			return pick(crd, func() error { return runFunctionUpdate(functionName, file) }, func() error { return runFunctionUpdateRaw(functionName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "function")

	return cmd
}

func newUpdateTemplateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "template [template-name]",
		Aliases: []string{"templates"},
		Short:   "Update a template",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var templateName string
			if len(args) > 0 {
				templateName = args[0]
			}

			return pick(crd, func() error { return runTemplateUpdate(templateName, file) }, func() error { return runTemplateUpdateRaw(templateName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "template")

	return cmd
}

func newUpdateDestinationCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "destination [destination-name]",
		Aliases: []string{"destinations", "dest"},
		Short:   "Update a destination",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var destName string
			if len(args) > 0 {
				destName = args[0]
			}

			return pick(crd, func() error { return runDestinationUpdate(destName, file) }, func() error { return runDestinationUpdateRaw(destName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "destination")

	return cmd
}

func newUpdatePipelineCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "pipeline [pipeline-name]",
		Aliases: []string{"pipelines", "pipe"},
		Short:   "Update a pipeline",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var pipelineName string
			if len(args) > 0 {
				pipelineName = args[0]
			}

			return pick(crd, func() error { return runPipelineUpdate(pipelineName, file) }, func() error { return runPipelineUpdateRaw(pipelineName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "pipeline")

	return cmd
}

func newUpdateAlertCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "alert [alert-name]",
		Aliases: []string{"alerts"},
		Short:   "Update an alert",
		Long:    longUpdateAlert,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var alertName string
			if len(args) > 0 {
				alertName = args[0]
			}

			return pick(crd, func() error { return runAlertUpdate(alertName, file) }, func() error { return runAlertUpdateRaw(alertName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "alert")

	return cmd
}

func newUpdateDashboardCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:     "dashboard <dashboard-id>",
		Aliases: []string{"dashboards", "dash"},
		Short:   "Update a dashboard",
		Long:    longUpdateDashboard,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			dashboardID := args[0]
			return pick(crd, func() error { return runDashboardUpdate(dashboardID, file, folder) }, func() error { return runDashboardUpdateRaw(dashboardID, file, folder) })
		},
	}

	addFileFlags(cmd, &file, &crd, "dashboard")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID to move the dashboard to (with --crd, overrides folderName in the file)")

	return cmd
}

func newUpdateFolderCmd() *cobra.Command {
	cmd := newFolderUpdateCmd()
	cmd.Use = "folder <folder-id>"
	cmd.Aliases = []string{"folders"}
	return cmd
}
