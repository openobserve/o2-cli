package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete OpenObserve resources",
		Long:  longDelete,
		Example: `  o2 delete template MyTemplate
  o2 delete template -f template.yaml
  o2 delete destination slack-webhook
  o2 delete pipeline my-pipeline`,
	}

	// Add resource-specific delete commands
	cmd.AddCommand(newDeleteTemplateCmd())
	cmd.AddCommand(newDeleteDestinationCmd())
	cmd.AddCommand(newDeletePipelineCmd())
	cmd.AddCommand(newDeleteFunctionCmd())
	cmd.AddCommand(newDeleteDashboardCmd())
	cmd.AddCommand(newDeleteAlertCmd())
	cmd.AddCommand(newDeleteFolderCmd())

	return cmd
}

func newDeleteFunctionCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:     "function [function-name]",
		Aliases: []string{"functions", "func"},
		Short:   "Delete a function",
		Long:    longDeleteFunction,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var functionName string
			if len(args) > 0 {
				functionName = args[0]
			} else if file != "" {
				functionData, err := parseFunctionFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse function file: %w", err)
				}
				functionName = functionData.Spec.Name
			} else {
				return fmt.Errorf("either function name or --file must be provided")
			}

			return runFunctionDelete(functionName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract function name from file")

	return cmd
}

func newDeleteTemplateCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:     "template [template-name]",
		Aliases: []string{"templates"},
		Short:   "Delete a template",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var templateName string
			if len(args) > 0 {
				templateName = args[0]
			} else if file != "" {
				templateData, err := parseTemplateFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse template file: %w", err)
				}
				templateName = templateData.Spec.Name
			} else {
				return fmt.Errorf("either template name or --file must be provided")
			}

			return runTemplateDelete(templateName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract template name from file")

	return cmd
}

func newDeleteDestinationCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:     "destination [destination-name]",
		Aliases: []string{"destinations", "dest"},
		Short:   "Delete a destination",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var destName string
			if len(args) > 0 {
				destName = args[0]
			} else if file != "" {
				destData, err := parseDestinationFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse destination file: %w", err)
				}
				destName = destData.Spec.Name
			} else {
				return fmt.Errorf("either destination name or --file must be provided")
			}

			return runDestinationDelete(destName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract destination name from file")

	return cmd
}

func newDeletePipelineCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:     "pipeline [pipeline-name]",
		Aliases: []string{"pipelines", "pipe"},
		Short:   "Delete a pipeline",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var pipelineName string
			if len(args) > 0 {
				pipelineName = args[0]
			} else if file != "" {
				pipelineData, err := parsePipelineFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse pipeline file: %w", err)
				}
				pipelineName = pipelineData.Spec.Name
			} else {
				return fmt.Errorf("either pipeline name or --file must be provided")
			}

			return runPipelineDelete(pipelineName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract pipeline name from file")

	return cmd
}

func newDeleteDashboardCmd() *cobra.Command {
	var file string
	var folder string

	cmd := &cobra.Command{
		Use:     "dashboard [dashboard-id]",
		Aliases: []string{"dashboards", "dash"},
		Short:   "Delete a dashboard (by ID or title from file)",
		Long:    longDeleteDashboard,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				// Delete by ID
				dashboardID := args[0]
				return runDashboardDelete(dashboardID, folder)
			} else if file != "" {
				// Extract title from file, lookup ID, then delete
				dashboardData, err := parseDashboardFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse dashboard file: %w", err)
				}
				return runDashboardDeleteByTitle(dashboardData.Spec.Title, dashboardData.Spec.FolderName, folder)
			} else {
				return fmt.Errorf("either dashboard ID or --file must be provided")
			}
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract dashboard title from file and lookup ID")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID (default: found by searching; with --file, the file's folder, and another folder is refused)")

	return cmd
}

func newDeleteAlertCmd() *cobra.Command {
	var file string
	var folder string

	cmd := &cobra.Command{
		Use:     "alert [alert-name]",
		Aliases: []string{"alerts"},
		Short:   "Delete an alert",
		Long:    longAlertLookup,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			alertName, fileFolders, err := alertDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runAlertDeleteWithFolder(alertName, folder, fileFolders...)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract alert name from file")
	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (with --file, default the file's folderName or folderId, and another folder is refused)")

	return cmd
}

func newDeleteFolderCmd() *cobra.Command {
	var folderType string

	cmd := &cobra.Command{
		Use:     "folder <folder-id>",
		Aliases: []string{"folders"},
		Short:   "Delete a folder",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderDelete(args[0], folderType)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)

	return cmd
}

// alertDeleteTarget is the alert a delete names, with the file's folderName and folderId when it comes from a file
func alertDeleteTarget(args []string, file string) (string, []string, error) {
	if len(args) > 0 {
		return args[0], nil, nil
	}
	if file == "" {
		return "", nil, fmt.Errorf("either alert name or --file must be provided")
	}
	alertData, err := parseAlertFile(file)
	if err != nil {
		return "", nil, fmt.Errorf("failed to parse alert file: %w", err)
	}
	return alertData.Spec.Name, []string{alertData.Spec.FolderName, alertData.Spec.FolderID}, nil
}
