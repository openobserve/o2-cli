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
		Example: `  o2 update template -f template.yaml
  o2 update destination -f destination.yaml
  o2 update pipeline -f pipeline.yaml`,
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

			return runFunctionUpdate(functionName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "function YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdateTemplateCmd() *cobra.Command {
	var file string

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

			return runTemplateUpdate(templateName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "template YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdateDestinationCmd() *cobra.Command {
	var file string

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

			return runDestinationUpdate(destName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "destination YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdatePipelineCmd() *cobra.Command {
	var file string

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

			return runPipelineUpdate(pipelineName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "pipeline YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdateAlertCmd() *cobra.Command {
	var file string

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

			return runAlertUpdate(alertName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "alert YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdateDashboardCmd() *cobra.Command {
	var file string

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
			return runDashboardUpdate(dashboardID, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "dashboard YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newUpdateFolderCmd() *cobra.Command {
	cmd := newFolderUpdateCmd()
	cmd.Use = "folder <folder-id>"
	cmd.Aliases = []string{"folders"}
	return cmd
}
