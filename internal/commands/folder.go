package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// folderTypeHelp lists the folder types the server accepts
const folderTypeHelp = "folder type (alerts, dashboards, reports, synthetics, workflows, prompts, downtimes)"

// newFolderCmd creates the folder command
func newFolderCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "folder",
		Short: "Manage OpenObserve folders",
		Long:  longFolder,
	}

	cmd.AddCommand(newFolderListCmd())
	cmd.AddCommand(newFolderGetCmd())
	cmd.AddCommand(newFolderCreateCmd())
	cmd.AddCommand(newFolderUpdateCmd())
	cmd.AddCommand(newFolderDeleteCmd())

	return cmd
}

func newFolderListCmd() *cobra.Command {
	var folderType string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List folders",
		Long:  "List all folders of a specific type (alerts, dashboards, or reports)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderList(folderType)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)

	return cmd
}

func newFolderGetCmd() *cobra.Command {
	var folderType string
	var byID bool

	cmd := &cobra.Command{
		Use:   "get <folder-name-or-id>",
		Short: "Get folder details",
		Long:  longGetFolder,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderGet(args[0], folderType, byID)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().BoolVar(&byID, "by-id", false, "only look the argument up as a folder ID (default: ID first, then name)")

	return cmd
}

func newFolderCreateCmd() *cobra.Command {
	var folderType, description, file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "create [folder-name]",
		Short: "Create a new folder",
		Long:  longCreateFolder,
		Example: `  o2 folder create Production --type dashboards --description "Prod dashboards"
  o2 folder create -f folder.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderCreateCmd(args, file, crd, folderType, description)
		},
	}

	addFolderCreateFlags(cmd, &folderType, &description, &file, &crd)

	return cmd
}

// addFolderCreateFlags adds the flags of both folder create forms
func addFolderCreateFlags(cmd *cobra.Command, folderType, description, file *string, crd *bool) {
	cmd.Flags().StringVarP(folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().StringVarP(description, "description", "d", "", "folder description")
	cmd.Flags().StringVarP(file, "file", "f", "", "Folder CRD file to create the folders of, instead of a name (needs --crd)")
	cmd.Flags().BoolVar(crd, "crd", false, "read --file as Kubernetes CRD YAML")
}

// runFolderCreateCmd creates the named folder, or the folders of a CRD file
func runFolderCreateCmd(args []string, file string, crd bool, folderType, description string) error {
	switch {
	case file != "" && len(args) > 0:
		return fmt.Errorf("give a folder name or --file, not both")
	case file != "" && !crd:
		return fmt.Errorf("a folder file must be a Folder CRD: pass --crd")
	case file != "":
		return runFolderCreateFile(file)
	case len(args) == 0:
		return fmt.Errorf("give a folder name or --file")
	}
	return runFolderCreate(args[0], folderType, description)
}

// runFolderCreateFile creates every Folder of a CRD file, refusing one that already exists
func runFolderCreateFile(file string) error {
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	p, err := newPlanner(ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if doc.kind.name != "folder" {
			return fmt.Errorf("%s is a %s, not a Folder", doc.source, doc.kind.kind)
		}
		plan, err := p.plan(doc)
		if err != nil {
			return fail(err, fmt.Sprintf("%s: %v", doc.source, err))
		}
		if plan.exists {
			return fail(errors.New("folder exists"), fmt.Sprintf("%s already exists (use 'o2 apply' to update it)", plan.label))
		}
		if err := plan.create(ctx); err != nil {
			return fail(err, fmt.Sprintf("Failed to create %s: %v", plan.label, err))
		}
		output.PrintSuccess(fmt.Sprintf("Created %s", plan.label))
	}
	return nil
}

func newFolderUpdateCmd() *cobra.Command {
	var folderType string
	var newName string
	var description string

	cmd := &cobra.Command{
		Use:   "update <folder-id>",
		Short: "Update folder details",
		Long:  longUpdateFolder,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var newDescription *string
			if cmd.Flags().Changed("description") {
				newDescription = &description
			}
			if newName == "" && newDescription == nil {
				return fmt.Errorf("nothing to update: set --name and/or --description")
			}
			return runFolderUpdate(args[0], folderType, newName, newDescription)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().StringVar(&newName, "name", "", "new folder name")
	cmd.Flags().StringVarP(&description, "description", "d", "", "new folder description")

	return cmd
}

func newFolderDeleteCmd() *cobra.Command {
	var folderType string

	cmd := &cobra.Command{
		Use:   "delete <folder-id>",
		Short: "Delete a folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderDelete(args[0], folderType)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)

	return cmd
}

// Implementation functions

func runFolderList(folderType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	folders, err := client.ListFolders(ctx, org, folderType)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list folders: %v", err))
	}

	return output.PrintFolders(folders, folderType, outputFormat)
}

func runFolderGet(folderNameOrID string, folderType string, byID bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	folder, err := client.GetFolderByID(ctx, org, folderType, folderNameOrID)
	if !byID && (err != nil || folder == nil) {
		folder, err = client.GetFolderByName(ctx, org, folderType, folderNameOrID)
	}

	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}

	if folder == nil {
		return fail(fmt.Errorf("folder not found"), fmt.Sprintf("Folder '%s' not found", folderNameOrID))
	}

	if outputFormat == "crd" {
		// The default folder always exists and cannot be created or deleted, so it has no CRD.
		if folder.FolderID == "default" {
			return fail(errors.New("not found"), fmt.Sprintf("folder '%s' not found", folderNameOrID))
		}
		spec := openobserve.FolderSpecFromServer(*folder, folderType)
		spec.ConfigRef = o2types.ConfigReference{Name: crdConfigRef}
		return writeExport([]exportedObject{{kind: kindOf("folder"), name: folderType + "-" + folder.Name, spec: spec}}, exportOptions{namespace: crdNamespace})
	}
	return output.PrintFolder(folder, folderType, outputFormat)
}

func runFolderCreate(name string, folderType string, description string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	folder, err := client.CreateFolder(ctx, org, folderType, name, description)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create folder: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Folder '%s' created successfully with ID: %s", name, folder.FolderID))
	return nil
}

func runFolderUpdate(folderID string, folderType string, newName string, newDescription *string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	current, err := client.GetFolderByID(ctx, org, folderType, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}
	if current == nil {
		return fail(nil, fmt.Sprintf("Folder '%s' not found", folderID))
	}
	name, desc := mergeFolderUpdate(current, newName, newDescription)
	err = client.UpdateFolder(ctx, org, folderType, folderID, name, desc)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update folder: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Folder '%s' updated successfully", folderID))
	return nil
}

func runFolderDelete(folderID string, folderType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	err = client.DeleteFolder(ctx, org, folderType, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete folder: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Folder '%s' deleted successfully", folderID))
	return nil
}

// mergeFolderUpdate applies the flags that were given onto the current folder, since the server replaces both fields
func mergeFolderUpdate(current *openobserve.FolderResponse, newName string, newDescription *string) (string, string) {
	name, desc := current.Name, current.Description
	if newName != "" {
		name = newName
	}
	if newDescription != nil {
		desc = *newDescription
	}
	return name, desc
}
