package output

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"gopkg.in/yaml.v3"
)

// FolderItem represents a folder in the output
type FolderItem struct {
	FolderID    string `json:"folder_id" yaml:"folder_id"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Type        string `json:"type" yaml:"type"`
}

// PrintFolders prints a list of folders
func PrintFolders(folders []openobserve.FolderResponse, folderType string, format string) error {
	items := make([]FolderItem, 0, len(folders))
	for _, f := range folders {
		items = append(items, FolderItem{
			FolderID:    f.FolderID,
			Name:        f.Name,
			Description: f.Description,
			Type:        folderType,
		})
	}

	switch format {
	case "json":
		return printFoldersJSON(items)
	case "yaml":
		return printFoldersYAML(items)
	case "wide":
		return printFoldersWide(items)
	default:
		return printFoldersTable(items)
	}
}

// PrintFolder prints a single folder of folderType
func PrintFolder(folder *openobserve.FolderResponse, folderType string, format string) error {
	item := FolderItem{
		FolderID:    folder.FolderID,
		Name:        folder.Name,
		Description: folder.Description,
		Type:        folderType,
	}

	switch format {
	case "json":
		data, err := json.MarshalIndent(item, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(Stdout, string(data))
	case "yaml":
		data, err := yaml.Marshal(item)
		if err != nil {
			return err
		}
		fmt.Fprint(Stdout, string(data))
	default:
		w := tabwriter.NewWriter(Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "FOLDER ID\tNAME\tDESCRIPTION")
		fmt.Fprintf(w, "%s\t%s\t%s\n", item.FolderID, item.Name, item.Description)
		w.Flush()
	}

	return nil
}

func printFoldersTable(items []FolderItem) error {
	if len(items) == 0 {
		fmt.Fprintln(Stderr, "No folders found")
		return nil
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FOLDER ID\tNAME")
	for _, item := range items {
		fmt.Fprintf(w, "%s\t%s\n", item.FolderID, item.Name)
	}
	return w.Flush()
}

func printFoldersWide(items []FolderItem) error {
	if len(items) == 0 {
		fmt.Fprintln(Stderr, "No folders found")
		return nil
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FOLDER ID\tNAME\tDESCRIPTION")
	for _, item := range items {
		fmt.Fprintf(w, "%s\t%s\t%s\n", item.FolderID, item.Name, item.Description)
	}
	return w.Flush()
}

func printFoldersJSON(items []FolderItem) error {
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(Stdout, string(data))
	return nil
}

func printFoldersYAML(items []FolderItem) error {
	data, err := yaml.Marshal(items)
	if err != nil {
		return err
	}
	fmt.Fprint(Stdout, string(data))
	return nil
}
