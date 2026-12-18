package commands

import (
	"context"
	"fmt"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// findFolder looks ref up as a folder ID first and then as a name; nil means no such folder
func findFolder(ctx context.Context, client *openobserve.Client, org, folderType, ref string) (*openobserve.FolderResponse, error) {
	if ref == "" || ref == "default" {
		return &openobserve.FolderResponse{FolderID: "default", Name: "default"}, nil
	}
	byID, idErr := client.GetFolderByID(ctx, org, folderType, ref)
	if idErr == nil && byID != nil {
		return byID, nil
	}
	// An unknown ID can be refused rather than reported missing, so a by-ID error still falls through to the name.
	byName, err := client.GetFolderByName(ctx, org, folderType, ref)
	if err != nil {
		if idErr != nil {
			return nil, fmt.Errorf("failed to look up %s folder '%s': %w", folderType, ref, idErr)
		}
		return nil, fmt.Errorf("failed to look up %s folder '%s': %w", folderType, ref, err)
	}
	return byName, nil
}

// requireFolderID resolves ref to a folder ID and fails when the folder does not exist
func requireFolderID(ctx context.Context, client *openobserve.Client, org, folderType, ref string) (string, error) {
	folder, err := findFolder(ctx, client, org, folderType, ref)
	if err != nil {
		return "", err
	}
	if folder == nil {
		return "", fmt.Errorf("%s folder '%s' not found (create it with 'o2 folder create %s --type %s')", folderType, ref, ref, folderType)
	}
	return folder.FolderID, nil
}

// ensureFolderID resolves ref to a folder ID, creating a folder named ref when none exists; create paths only
func ensureFolderID(ctx context.Context, client *openobserve.Client, org, folderType, ref string) (string, error) {
	folder, err := findFolder(ctx, client, org, folderType, ref)
	if err != nil {
		return "", err
	}
	if folder != nil {
		return folder.FolderID, nil
	}
	created, err := client.CreateFolder(ctx, org, folderType, ref, "")
	if err != nil {
		return "", fmt.Errorf("failed to create %s folder '%s': %w", folderType, ref, err)
	}
	return created.FolderID, nil
}
