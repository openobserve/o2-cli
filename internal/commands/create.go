package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCreateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create OpenObserve resources",
		Long:  longCreate,
		Example: `  o2 create template -f template.yaml
  o2 create destination -f destination.yaml
  o2 create pipeline -f pipeline.yaml`,
	}

	// Add resource-specific create commands
	cmd.AddCommand(newCreateOrganizationCmd())
	cmd.AddCommand(newCreateTemplateCmd())
	cmd.AddCommand(newCreateDestinationCmd())
	cmd.AddCommand(newCreatePipelineCmd())
	cmd.AddCommand(newCreateFunctionCmd())
	cmd.AddCommand(newCreateDashboardCmd())
	cmd.AddCommand(newCreateAlertCmd())
	cmd.AddCommand(newCreateFolderCmd())

	return cmd
}

func newCreateFunctionCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "function",
		Aliases: []string{"functions", "func"},
		Short:   "Create a function",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runFunctionCreate(file)
			}
			return runFunctionCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "function file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreateTemplateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "template",
		Aliases: []string{"templates"},
		Short:   "Create a template",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runTemplateCreate(file)
			}
			return runTemplateCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "template file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreateDestinationCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "destination",
		Aliases: []string{"destinations", "dest"},
		Short:   "Create a destination",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runDestinationCreate(file)
			}
			return runDestinationCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "destination file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreatePipelineCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:     "pipeline",
		Aliases: []string{"pipelines", "pipe"},
		Short:   "Create a pipeline",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runPipelineCreate(file)
			}
			return runPipelineCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "pipeline file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreateDashboardCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:     "dashboard",
		Aliases: []string{"dashboards", "dash"},
		Short:   "Create a dashboard",
		Long:    longCreateDashboard,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runDashboardCreate(file, folder)
			}
			return runDashboardCreateRaw(file, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "dashboard file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID (overrides folder in file)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreateAlertCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:     "alert",
		Aliases: []string{"alerts"},
		Short:   "Create an alert",
		Long:    longCreateAlert,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runAlertCreate(file, folder)
			}
			return runAlertCreateRaw(file, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "alert file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID (overrides folder_id in file)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func newCreateOrganizationCmd() *cobra.Command {
	var identifier string

	cmd := &cobra.Command{
		Use:     "organization <name>",
		Aliases: []string{"organizations", "org", "orgs"},
		Short:   "Create a new organization",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if identifier == "" {
				identifier = name
			}
			return runOrganizationCreate(name, identifier)
		},
	}

	cmd.Flags().StringVar(&identifier, "identifier", "", "organization identifier (defaults to name)")

	return cmd
}

func newCreateFolderCmd() *cobra.Command {
	var folderType string
	var description string

	cmd := &cobra.Command{
		Use:     "folder <folder-name>",
		Aliases: []string{"folders"},
		Short:   "Create a new folder",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderCreate(args[0], folderType, description)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().StringVarP(&description, "description", "d", "", "folder description")

	return cmd
}
