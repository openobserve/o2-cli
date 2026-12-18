package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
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
		Long: `Manage OpenObserve folders for alerts, dashboards, and reports.

Folders help organize resources and control access for service accounts.`,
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
	var folderType string
	var description string

	cmd := &cobra.Command{
		Use:   "create <folder-name>",
		Short: "Create a new folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderCreate(args[0], folderType, description)
		},
	}

	cmd.Flags().StringVarP(&folderType, "type", "t", "alerts", folderTypeHelp)
	cmd.Flags().StringVarP(&description, "description", "d", "", "folder description")

	return cmd
}

func newFolderUpdateCmd() *cobra.Command {
	var folderType string
	var newName string
	var description string

	cmd := &cobra.Command{
		Use:   "update <folder-id>",
		Short: "Update folder details",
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

	return output.PrintFolder(folder, outputFormat)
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
