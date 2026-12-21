package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// viewTypeHelp lists the saved view types
const viewTypeHelp = "view type (logs, traces, metrics_explorer)"

// savedViewFile is a saved view as the API reads and writes it; ViewType is empty when a raw file does not say
type savedViewFile struct {
	ViewID   string          `json:"view_id,omitempty"`
	ViewName string          `json:"view_name"`
	ViewType string          `json:"view_type,omitempty"`
	Data     json.RawMessage `json:"data"`
}

func newSavedViewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "saved-view",
		Aliases: []string{"savedview"},
		Short:   "Manage saved views of the logs, traces and metrics explorers",
		Long:    longSavedView,
	}
	cmd.AddCommand(newSavedViewListCmd())
	cmd.AddCommand(newSavedViewGetCmd())
	cmd.AddCommand(newSavedViewCreateCmd())
	cmd.AddCommand(newSavedViewUpdateCmd())
	cmd.AddCommand(newSavedViewDeleteCmd())
	return cmd
}

func newSavedViewListCmd() *cobra.Command {
	var viewType string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List saved views",
		Example: `  o2 saved-view list --type traces`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSavedViewList(viewType)
		},
	}
	cmd.Flags().StringVarP(&viewType, "type", "t", "", viewTypeHelp+"; default: every type")
	return cmd
}

func newSavedViewGetCmd() *cobra.Command {
	var viewType string
	cmd := &cobra.Command{
		Use:   "get <view-id-or-name>",
		Short: "Show a saved view with its data",
		Long: `Show a saved view, given by ID or by name (ignoring case, as the server compares
names). With -o crd it is printed as the SavedView CRD the OpenObserve operator
applies.`,
		Example: `  o2 saved-view get "Errors last hour" -o json
  o2 saved-view get 3NipRQXZKZNc3vL72LKGjYdBeoK -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSavedViewGet(args[0], viewType)
		},
	}
	cmd.Flags().StringVarP(&viewType, "type", "t", "", viewTypeHelp+", to pick among views of the same name")
	return cmd
}

func newSavedViewCreateCmd() *cobra.Command {
	var file string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create saved views from a file",
		Long: `Create a saved view from raw API JSON ({"view_name", "view_type", "data"}, as
'o2 saved-view get -o json' prints it), or the views of a SavedView CRD file
with --crd. A view whose name is taken is an error; use 'o2 apply' to create or
update.`,
		Example: `  o2 saved-view create -f view.json
  o2 saved-view create -f view.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSavedViewCreate(file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "view file: raw API JSON, or a SavedView CRD with --crd (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSavedViewUpdateCmd() *cobra.Command {
	var file, viewType string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [view-id-or-name]",
		Short: "Replace a saved view's name and data, keeping its ID",
		Long: `Replace a saved view's name and data from a file in the same forms as create.
The view keeps its ID and its type. Without an argument the view is found by
the file's name.`,
		Example: `  o2 saved-view update "Errors last hour" -f view.json
  o2 saved-view update -f view.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return runSavedViewUpdate(ref, viewType, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "view file: raw API JSON, or a SavedView CRD with --crd (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVarP(&viewType, "type", "t", "", viewTypeHelp+", to pick among views of the same name")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSavedViewDeleteCmd() *cobra.Command {
	var viewType string
	cmd := &cobra.Command{
		Use:     "delete <view-id-or-name>",
		Short:   "Delete a saved view",
		Example: `  o2 saved-view delete "Errors last hour"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSavedViewDelete(args[0], viewType)
		},
	}
	cmd.Flags().StringVarP(&viewType, "type", "t", "", viewTypeHelp+", to pick among views of the same name")
	return cmd
}

func runSavedViewList(viewType string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	views, err := s.client.ListSavedViews(ctx, s.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list saved views: %v", err))
	}
	var shown []openobserve.SavedView
	for _, v := range views {
		if viewType == "" || v.Type() == viewType {
			v.ViewType = v.Type()
			shown = append(shown, v)
		}
	}
	if len(shown) == 0 {
		output.PrintWarning("No saved views found")
		return nil
	}
	sort.SliceStable(shown, func(i, j int) bool { return strings.ToLower(shown[i].ViewName) < strings.ToLower(shown[j].ViewName) })
	if printed, err := printAPIObject(shown); printed || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "VIEW_ID\tNAME\tTYPE")
	for _, v := range shown {
		fmt.Fprintf(w, "%s\t%s\t%s\n", v.ViewID, v.ViewName, v.ViewType)
	}
	return nil
}

func runSavedViewGet(ref, viewType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		objs, err := e.savedViews(ref, viewType)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to export saved view '%s': %v", ref, err))
		}
		switch len(objs) {
		case 0:
			return fail(errors.New("not found"), fmt.Sprintf("saved view '%s' not found", ref))
		case 1:
			return writeExport(objs, exportOptions{namespace: crdNamespace})
		}
		return fmt.Errorf("%d saved views are named '%s'; pass --type or the view ID", len(objs), ref)
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	view, err := lookupSavedView(ctx, s, ref, viewType)
	if err != nil {
		return err
	}
	stored, err := s.client.GetSavedView(ctx, s.org, view.ViewID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get saved view: %v", err))
	}
	if stored == nil {
		return fail(errors.New("not found"), fmt.Sprintf("saved view '%s' not found", ref))
	}
	stored.ViewType = stored.Type()
	if printed, err := printAPIObject(stored); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:    %s\nName:  %s\nType:  %s\nData:\n", stored.ViewID, stored.ViewName, stored.ViewType)
	var data interface{}
	if err := json.Unmarshal(stored.Data, &data); err == nil {
		text, _ := json.MarshalIndent(data, "  ", "  ")
		fmt.Fprintf(output.Stdout, "  %s\n", text)
	}
	return nil
}

func runSavedViewCreate(file string, crd bool) error {
	views, err := readSavedViewFile(file, crd)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for _, v := range views {
		if v.ViewType == "" {
			v.ViewType = "logs"
		}
		existing, err := s.client.FindSavedView(ctx, s.org, v.ViewType, v.ViewName)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list saved views: %v", err))
		}
		if existing != nil {
			return fail(errors.New("view exists"), fmt.Sprintf("saved view '%s' already exists with ID %s (use 'o2 saved-view update' or 'o2 apply')", existing.ViewName, existing.ViewID))
		}
		id, err := s.client.SaveSavedView(ctx, s.org, "", v.ViewType, v.ViewName, v.Data)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to create saved view '%s': %v", v.ViewName, err))
		}
		output.PrintSuccess(fmt.Sprintf("Saved view '%s' (%s) created with ID %s", v.ViewName, v.ViewType, id))
	}
	return nil
}

func runSavedViewUpdate(ref, viewType, file string, crd bool) error {
	views, err := readSavedViewFile(file, crd)
	if err != nil {
		return err
	}
	if len(views) != 1 {
		return fmt.Errorf("%s holds %d saved views; update one at a time, or use 'o2 apply'", file, len(views))
	}
	v := views[0]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if ref == "" {
		ref, viewType = v.ViewName, v.ViewType
		if v.ViewID != "" {
			ref = v.ViewID
		}
	}
	current, err := lookupSavedView(ctx, s, ref, viewType)
	if err != nil {
		return err
	}
	if v.ViewType != "" && v.ViewType != current.Type() {
		return fmt.Errorf("saved view '%s' is a %s view and the server keeps a view's type; the file is a %s view", current.ViewName, current.Type(), v.ViewType)
	}
	if _, err := s.client.SaveSavedView(ctx, s.org, current.ViewID, current.Type(), v.ViewName, v.Data); err != nil {
		return fail(err, fmt.Sprintf("Failed to update saved view '%s': %v", current.ViewName, err))
	}
	output.PrintSuccess(fmt.Sprintf("Saved view '%s' (ID %s) updated", v.ViewName, current.ViewID))
	return nil
}

func runSavedViewDelete(ref, viewType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	view, err := lookupSavedView(ctx, s, ref, viewType)
	if err != nil {
		return err
	}
	if err := s.client.DeleteSavedView(ctx, s.org, view.ViewID); err != nil {
		return fail(err, fmt.Sprintf("Failed to delete saved view '%s': %v", view.ViewName, err))
	}
	output.PrintSuccess(fmt.Sprintf("Saved view '%s' (ID %s) deleted", view.ViewName, view.ViewID))
	return nil
}

// lookupSavedView finds a view by ID, else by name ignoring case, and fails when there is none or the name is ambiguous
func lookupSavedView(ctx context.Context, s *session, ref, viewType string) (*openobserve.SavedView, error) {
	views, err := s.client.ListSavedViews(ctx, s.org)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to list saved views: %v", err))
	}
	var named []openobserve.SavedView
	for _, v := range views {
		if v.ViewID == ref {
			return &v, nil
		}
		if strings.EqualFold(v.ViewName, ref) && (viewType == "" || v.Type() == viewType) {
			named = append(named, v)
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("saved view '%s' not found", ref))
	case 1:
		return &named[0], nil
	}
	var types []string
	for _, v := range named {
		types = append(types, v.Type())
	}
	return nil, fmt.Errorf("saved views of types %s are named '%s'; pass --type or the view ID", strings.Join(types, ", "), ref)
}

// readSavedViewFile reads one raw API view, or the SavedView documents of a CRD file
func readSavedViewFile(file string, crd bool) ([]savedViewFile, error) {
	if !crd {
		data, err := readManifestFile(file)
		if err != nil {
			return nil, err
		}
		var v savedViewFile
		if err := json.Unmarshal(data, &v); err != nil {
			if strings.Contains(string(data), "apiVersion:") {
				return nil, fmt.Errorf("%s is not JSON; it looks like a Kubernetes CRD, so pass --crd", file)
			}
			return nil, fmt.Errorf("%s is not a saved view JSON object: %w", file, err)
		}
		if v.ViewName == "" || len(v.Data) == 0 || string(v.Data) == "null" {
			return nil, fmt.Errorf("%s needs view_name and data", file)
		}
		return []savedViewFile{v}, nil
	}
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, err
	}
	var out []savedViewFile
	for _, doc := range docs {
		if doc.kind.name != "saved-view" {
			return nil, fmt.Errorf("%s is a %s, not a SavedView", doc.source, doc.kind.kind)
		}
		var obj o2types.OpenObserveSavedView
		if err := decodeCRD(doc, &obj); err != nil {
			return nil, err
		}
		if obj.Spec.Name == "" || len(obj.Spec.Data.Raw) == 0 {
			return nil, fmt.Errorf("%s needs spec.name and spec.data", doc.source)
		}
		viewType := obj.Spec.ViewType
		if viewType == "" {
			viewType = "logs"
		}
		out = append(out, savedViewFile{ViewName: obj.Spec.Name, ViewType: viewType, Data: json.RawMessage(obj.Spec.Data.Raw)})
	}
	return out, nil
}
