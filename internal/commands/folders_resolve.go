package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// findFolder looks ref up as a folder ID first and then as a name; nil means no such folder
func findFolder(ctx context.Context, client *openobserve.Client, org, folderType, ref string) (*openobserve.FolderResponse, error) {
	if ref == "" || ref == "default" {
		return &openobserve.FolderResponse{FolderID: "default", Name: "default"}, nil
	}
	byID, idErr := client.GetFolderByID(ctx, org, folderType, ref)
	switch {
	case idErr == nil && byID != nil:
		return byID, nil
	case errors.Is(idErr, errRepeatedCredentials), idErr != nil && openobserve.HTTPStatus(idErr)/100 != 4:
		// The folder may well exist under this ID, so a failed or cut lookup never tries its name in its place.
		return nil, fmt.Errorf("failed to look up %s folder '%s': %w", folderType, ref, idErr)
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

// fileFolderRef confines a delete from a file to --folder, else the file's first folder selector; a flag naming another folder is refused
func fileFolderRef(ctx context.Context, client *openobserve.Client, org, folderType, flag string, fileRefs ...string) (string, error) {
	fileRef := ""
	for _, ref := range fileRefs {
		if ref != "" {
			fileRef = ref
			break
		}
	}
	if flag == "" {
		return fileRef, nil
	}
	if fileRef == "" || fileRef == flag {
		return flag, nil
	}
	flagID, err := requireFolderID(ctx, client, org, folderType, flag)
	if err != nil {
		return "", err
	}
	fileFolder, err := findFolder(ctx, client, org, folderType, fileRef)
	if err != nil {
		return "", err
	}
	if fileFolder == nil || fileFolder.FolderID != flagID {
		return "", fmt.Errorf("--folder '%s' and the file's folder '%s' are different folders; drop --folder or edit the file", flag, fileRef)
	}
	return flag, nil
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
