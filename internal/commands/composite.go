package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// compositeTimeout bounds one composite command, which may resolve several children
const compositeTimeout = 2 * time.Minute

func newAlertCompositeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "composite",
		Aliases: []string{"composites"},
		Short:   "Create, update, show and delete composite alerts",
		Long:    longComposite,
	}
	cmd.AddCommand(newCompositeCreateCmd())
	cmd.AddCommand(newCompositeUpdateCmd())
	get := newCompositeGetCmd()
	addCRDFlags(get)
	cmd.AddCommand(get)
	cmd.AddCommand(newCompositeDeleteCmd())
	return cmd
}

func newCompositeCreateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create composite alerts from a file",
		Long:  longCompositeCreate,
		Example: `  o2 alert composite create -f composite.json --folder Production
  o2 alert composite create -f composite.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCompositeCreate(file, folder, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "composite file: raw API JSON, or CompositeAlert CRD YAML with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "alerts folder (name or ID) to create in, created when missing; wins over the file's")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newCompositeUpdateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [composite-name-or-id]",
		Short: "Replace a composite alert, keeping its ID",
		Long:  longCompositeUpdate,
		Example: `  o2 alert composite update checkout-down -f composite.json
  o2 alert composite update -f composite.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return runCompositeUpdate(ref, folder, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "composite file: raw API JSON, or a CompositeAlert CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "folder (name or ID) the composite is in, when its name is used in several")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newCompositeGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <composite-name-or-id>",
		Short: "Show a composite alert with its expression and children",
		Long: `Show a composite alert, given by ID or name, with its expression and the
names of its child alerts. With -o crd it is printed as the CompositeAlert CRD
the OpenObserve operator applies, its children named by alert ID.`,
		Example: `  o2 alert composite get checkout-down
  o2 alert composite get checkout-down -o crd --config-ref openobserve-prod`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCompositeGet(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "folder (name or ID) the composite is in, when its name is used in several")
	return cmd
}

func newCompositeDeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "delete <composite-name-or-id>",
		Short: "Delete a composite alert; its children are kept",
		Example: `  o2 alert composite delete checkout-down
  o2 alert composite delete 3NdsTxWt4WZfdK4wBKxdIVXJqjt`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCompositeDelete(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "folder (name or ID) the composite is in, when its name is used in several")
	return cmd
}

func runCompositeCreate(file, folder string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), compositeTimeout)
	defer cancel()
	if !crd {
		body, raw, err := readRawObject(file)
		if err != nil {
			return err
		}
		name, _ := body["name"].(string)
		if name == "" || body["composite_condition"] == nil {
			return fmt.Errorf("%s needs name and composite_condition", file)
		}
		s, err := openSession(ctx)
		if err != nil {
			return err
		}
		if folder == "" {
			folder = rawFolderID(body)
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folder)
		if err != nil {
			return err
		}
		if err := refuseTakenAlertName(s, folderID, name); err != nil {
			return err
		}
		if raw, err = withJSONField(raw, "alert_type", "composite"); err != nil {
			return err
		}
		if raw, err = setAlertFolderID(raw, folderID); err != nil {
			return err
		}
		resp, err := s.client.CreateAlertRaw(ctx, s.org, folderID, raw)
		if err != nil {
			err = withCompositeHint(err)
			return fail(err, fmt.Sprintf("Failed to create composite alert '%s': %v", name, err))
		}
		output.PrintSuccess(fmt.Sprintf("Composite alert '%s' created with ID %s", name, resp.ID))
		return nil
	}
	objs, refs, err := readCompositeCRDs(file)
	if err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for _, obj := range objs {
		spec := obj.Spec
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folder != "" {
			folderRef = folder
		}
		body, err := compositeWrite(ctx, s.client, s.org, &spec, refs.in(obj.Namespace))
		if err != nil {
			return fmt.Errorf("composite alert '%s': %w", spec.Name, err)
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folderRef)
		if err != nil {
			return err
		}
		if err := refuseTakenAlertName(s, folderID, spec.Name); err != nil {
			return err
		}
		id, err := writeComposite(ctx, s.client, s.org, folderID, nil, body)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to create composite alert '%s': %v", spec.Name, err))
		}
		output.PrintSuccess(fmt.Sprintf("Composite alert '%s' created with ID %s", spec.Name, id))
	}
	return nil
}

// refuseTakenAlertName fails when the folder already holds an alert named name
func refuseTakenAlertName(s *session, folderID, name string) error {
	existing, err := s.client.FindAlertByNameInFolder(s.org, folderID, name)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list alerts: %v", err))
	}
	if existing != nil {
		return fail(errors.New("alert exists"), fmt.Sprintf("an alert named '%s' already exists in the folder with ID %s (use 'o2 alert composite update' or 'o2 apply')", name, existing.AlertID))
	}
	return nil
}

func runCompositeUpdate(ref, folder, file string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), compositeTimeout)
	defer cancel()
	var objs []o2types.OpenObserveCompositeAlert
	var refs *manifestRefs
	var body map[string]interface{}
	var raw []byte
	var err error
	if crd {
		if objs, refs, err = readCompositeCRDs(file); err != nil {
			return err
		}
		if len(objs) != 1 {
			return fmt.Errorf("%s holds %d composite alerts; update one at a time, or use 'o2 apply'", file, len(objs))
		}
		if ref == "" {
			ref = objs[0].Spec.Name
		}
	} else {
		if body, raw, err = readRawObject(file); err != nil {
			return err
		}
		if ref == "" {
			ref, _ = body["name"].(string)
		}
	}
	if ref == "" {
		return fmt.Errorf("give the composite's name or ID, or a name in the file")
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := lookupComposite(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if crd {
		spec := objs[0].Spec
		w, err := compositeWrite(ctx, s.client, s.org, &spec, refs.in(objs[0].Namespace))
		if err != nil {
			return fmt.Errorf("composite alert '%s': %w", spec.Name, err)
		}
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folderRef == "" {
			folderRef = orDefaultFolder(current.FolderID)
		}
		if _, err := writeComposite(ctx, s.client, s.org, folderRef, current, w); err != nil {
			return fail(err, fmt.Sprintf("Failed to update composite alert '%s': %v", current.Name, err))
		}
	} else {
		folderID := orDefaultFolder(current.FolderID)
		if raw, err = withJSONField(raw, "alert_type", "composite"); err != nil {
			return err
		}
		if raw, err = setAlertFolderID(raw, folderID); err != nil {
			return err
		}
		if err := withCompositeHint(s.client.UpdateAlertRaw(ctx, s.org, current.ID, folderID, raw)); err != nil {
			return fail(err, fmt.Sprintf("Failed to update composite alert '%s': %v", current.Name, err))
		}
	}
	output.PrintSuccess(fmt.Sprintf("Composite alert '%s' (ID %s) updated", current.Name, current.ID))
	return nil
}

func runCompositeGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), compositeTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{folder: folder, configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		objs, err := e.compositeAlerts(ref)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to export composite alert '%s': %v", ref, err))
		}
		if len(objs) == 0 {
			return fail(errors.New("not found"), fmt.Sprintf("Composite alert '%s' not found", ref))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	ca, err := lookupComposite(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if printed, err := printAPIObject(ca); printed || err != nil {
		return err
	}
	desc := ""
	if ca.Description != nil {
		desc = *ca.Description
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nFolder:      %s\nEnabled:     %t\nDescription: %s\nExpression:  %s\n",
		ca.ID, ca.Name, orDefaultFolder(ca.FolderID), ca.Enabled, desc, ca.CompositeCondition.Expression)
	for _, c := range ca.Children {
		name := "(not readable)"
		if c.Name != nil {
			name = *c.Name
		}
		fmt.Fprintf(output.Stdout, "Child:       %s %s\n", c.AlertID, name)
	}
	return nil
}

func runCompositeDelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), compositeTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	ca, err := lookupComposite(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.DeleteAlertWithFolder(ctx, s.org, ca.ID, orDefaultFolder(ca.FolderID)); err != nil {
		err = withCompositeHint(err)
		return fail(err, fmt.Sprintf("Failed to delete composite alert '%s': %v", ca.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("Composite alert '%s' (ID %s) deleted", ca.Name, ca.ID))
	return nil
}

// lookupComposite finds a composite by ID or name and fails when there is none or the alert is of another type
func lookupComposite(ctx context.Context, s *session, ref, folder string) (*openobserve.CompositeAlert, error) {
	item, err := lookupAlert(ctx, s.client, s.org, ref, folder)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to get composite alert: %v", err))
	}
	if item == nil {
		return nil, fail(errors.New("not found"), strings.Replace(alertNotFoundMessage(ref, folder), "Alert", "Composite alert", 1))
	}
	ca, err := s.client.GetCompositeAlert(ctx, s.org, item.AlertID)
	if err != nil && strings.Contains(err.Error(), "not a composite alert") {
		return nil, fail(err, fmt.Sprintf("Alert '%s' is not a composite alert; use 'o2 alert get'", ref))
	}
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to get composite alert '%s': %v", ref, err))
	}
	if ca == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("Composite alert '%s' not found", ref))
	}
	if ca.FolderID == "" {
		ca.FolderID = item.FolderID
	}
	return ca, nil
}

// readCompositeCRDs reads the CompositeAlert documents of a file, with the Alerts and Secrets it holds for references
func readCompositeCRDs(file string) ([]o2types.OpenObserveCompositeAlert, *manifestRefs, error) {
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, nil, err
	}
	refs, docs, err := collectRefs(docs)
	if err != nil {
		return nil, nil, err
	}
	var out []o2types.OpenObserveCompositeAlert
	for _, doc := range docs {
		if doc.kind.name != "composite-alert" {
			continue
		}
		var obj o2types.OpenObserveCompositeAlert
		if err := decodeCRD(doc, &obj); err != nil {
			return nil, nil, err
		}
		if err := requireName(doc, obj.Spec.Name); err != nil {
			return nil, nil, err
		}
		out = append(out, obj)
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%s holds no CompositeAlert", file)
	}
	return out, refs, nil
}

// rawFolderID is the folder of a raw body, which composites name folderId and other objects folder_id
func rawFolderID(body map[string]interface{}) string {
	if id, _ := body["folder_id"].(string); id != "" {
		return id
	}
	id, _ := body["folderId"].(string)
	return id
}

// readRawObject reads one raw API JSON object from a file or stdin ("-")
func readRawObject(file string) (map[string]interface{}, []byte, error) {
	data, err := readManifestFile(file)
	if err != nil {
		return nil, nil, err
	}
	var body map[string]interface{}
	if err := json.Unmarshal(data, &body); err != nil {
		if strings.Contains(string(data), "apiVersion:") {
			return nil, nil, fmt.Errorf("%s is not JSON; it looks like a Kubernetes CRD, so pass --crd", file)
		}
		return nil, nil, fmt.Errorf("%s is not a JSON object: %w", file, jsonValueFreeError(err))
	}
	if body == nil {
		return nil, nil, fmt.Errorf("%s is not a JSON object: it holds null", file)
	}
	return body, data, nil
}
