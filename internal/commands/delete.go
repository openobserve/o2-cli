package commands

import (
	"fmt"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/spf13/cobra"
)

// deleteTarget is the object a delete command names, with the organization and folders its file gives when it comes from a file
type deleteTarget struct {
	name    string
	org     string
	folders []string
}

// orgName is --org, then the file's organization, then the profile's: the precedence create and update use
func (t deleteTarget) orgName(prof *config.Profile) string {
	switch {
	case orgOverride != "":
		return orgOverride
	case t.org != "":
		return t.org
	}
	return prof.Organization
}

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
			target, err := functionDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runFunctionDelete(target)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract function name and organization from file")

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
			target, err := templateDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runTemplateDelete(target.name)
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
			target, err := destinationDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runDestinationDelete(target)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract destination name and organization from file")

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
			target, err := pipelineDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runPipelineDelete(target)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract pipeline name and organization from file")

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
			target, err := dashboardDeleteTarget(args, file)
			if err != nil {
				return err
			}
			if file == "" {
				return runDashboardDelete(target.name, folder)
			}
			return runDashboardDeleteByTitle(target, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract dashboard title, organization and folder from file and lookup ID")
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
			target, err := alertDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runAlertDeleteWithFolder(target, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract alert name, organization and folder from file")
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

// deleteTargetOf is the object args or file names, where what names the argument; both at once is refused, since the file's organization and folder would not bound the argument
func deleteTargetOf(args []string, file, what string, fromFile func(string) (deleteTarget, error)) (deleteTarget, error) {
	switch {
	case len(args) > 0 && file != "":
		return deleteTarget{}, fmt.Errorf("pass either the %s or --file, not both", what)
	case len(args) > 0:
		return deleteTarget{name: args[0]}, nil
	case file == "":
		return deleteTarget{}, fmt.Errorf("either %s or --file must be provided", what)
	}
	target, err := fromFile(file)
	if err != nil {
		return deleteTarget{}, fmt.Errorf("failed to parse %s file: %w", strings.Fields(what)[0], err)
	}
	return target, nil
}

func alertDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "alert name", func(file string) (deleteTarget, error) {
		a, err := parseAlertFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: a.Spec.Name, org: a.Spec.Org, folders: []string{a.Spec.FolderName, a.Spec.FolderID}}, nil
	})
}

// dashboardDeleteTarget's name is the argument's dashboard ID, or the file's title
func dashboardDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "dashboard ID", func(file string) (deleteTarget, error) {
		d, err := parseDashboardFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: d.Spec.Title, org: d.Spec.Org, folders: []string{d.Spec.FolderName}}, nil
	})
}

func destinationDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "destination name", func(file string) (deleteTarget, error) {
		d, err := parseDestinationFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: d.Spec.Name, org: d.Spec.Org}, nil
	})
}

func functionDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "function name", func(file string) (deleteTarget, error) {
		f, err := parseFunctionFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: f.Spec.Name, org: f.Spec.Org}, nil
	})
}

func pipelineDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "pipeline name", func(file string) (deleteTarget, error) {
		p, err := parsePipelineFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: p.Spec.Name, org: p.Spec.Org}, nil
	})
}

// templateDeleteTarget leaves the file's organization out, as template create and update do
func templateDeleteTarget(args []string, file string) (deleteTarget, error) {
	return deleteTargetOf(args, file, "template name", func(file string) (deleteTarget, error) {
		t, err := parseTemplateFile(file)
		if err != nil {
			return deleteTarget{}, err
		}
		return deleteTarget{name: t.Spec.Name}, nil
	})
}
