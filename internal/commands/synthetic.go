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
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
	"github.com/spf13/cobra"
)

// syntheticTimeout bounds one synthetic command
const syntheticTimeout = time.Minute

// syntheticFolderHelp describes --folder of the synthetic commands
const syntheticFolderHelp = "synthetics folder (name or ID) the check is in, when its name is used in several"

func newSyntheticCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "synthetic",
		Aliases: []string{"synthetics"},
		Short:   "Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)",
		Long:    longSynthetic,
	}
	cmd.AddCommand(newSyntheticListCmd())
	cmd.AddCommand(newSyntheticGetCmd())
	cmd.AddCommand(newSyntheticCreateCmd())
	cmd.AddCommand(newSyntheticUpdateCmd())
	cmd.AddCommand(newSyntheticDeleteCmd())
	cmd.AddCommand(newSyntheticToggleCmd(true))
	cmd.AddCommand(newSyntheticToggleCmd(false))
	cmd.AddCommand(newSyntheticMoveCmd())
	cmd.AddCommand(newSyntheticLocationsCmd())
	return cmd
}

func newSyntheticListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List synthetic checks",
		Example: `  o2 synthetic list
  o2 synthetic list --folder Production -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticList(folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "only checks in this synthetics folder (name or ID)")
	return cmd
}

func newSyntheticGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <check-name-or-id>",
		Short: "Show a synthetic check, its credentials redacted",
		Long: `Show a synthetic check, given by ID or name. Credentials (auth password or
token, cookie and variable values, header values in config, the target URL's
password and credential query values) are printed as REDACTED_BY_O2_EXPORT, so the output can be saved and edited: an update keeps
the server's value for a field that still holds the placeholder. With -o crd
the check is printed as the Synthetic CRD the OpenObserve operator applies.`,
		Example: `  o2 synthetic get homepage -o json > homepage.json
  o2 synthetic get homepage -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticGet(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", syntheticFolderHelp)
	return cmd
}

func newSyntheticCreateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create synthetic checks from a file",
		Long:  longSyntheticCreate,
		Example: `  o2 synthetic create -f check.json --folder Production
  o2 synthetic create -f check.yaml --crd
  cat check.json | o2 synthetic create -f -`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticCreate(file, folder, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "check file: raw API JSON, or Synthetic CRD YAML (with its Secrets) with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "synthetics folder (name or ID) to create in, created when missing; wins over the file's")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSyntheticUpdateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [check-name-or-id]",
		Short: "Replace a synthetic check, keeping its ID",
		Long:  longSyntheticUpdate,
		Example: `  o2 synthetic update homepage -f check.json
  o2 synthetic update -f check.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return runSyntheticUpdate(ref, folder, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "check file: raw API JSON, or a Synthetic CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", syntheticFolderHelp)
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSyntheticDeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "delete <check-name-or-id>",
		Short: "Delete a synthetic check",
		Example: `  o2 synthetic delete homepage
  o2 synthetic delete 3Nj6XD7fC4s4KuD5oKaskOrQCSj`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticDelete(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", syntheticFolderHelp)
	return cmd
}

func newSyntheticToggleCmd(enable bool) *cobra.Command {
	var folder string
	use, short := "disable", "Pause a synthetic check, keeping its configuration"
	if enable {
		use, short = "enable", "Run a synthetic check on its schedule"
	}
	cmd := &cobra.Command{
		Use:     use + " <check-name-or-id>",
		Short:   short,
		Example: "  o2 synthetic " + use + " homepage",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticToggle(args[0], folder, enable)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", syntheticFolderHelp)
	return cmd
}

func newSyntheticMoveCmd() *cobra.Command {
	var folder, toFolder string
	cmd := &cobra.Command{
		Use:   "move <check-name-or-id>",
		Short: "Move a synthetic check to another synthetics folder, keeping its ID",
		Long: `Move a synthetic check to another synthetics folder; updates never move a
check. The target folder must exist (create it with 'o2 folder create NAME
--type synthetics').`,
		Example: `  o2 synthetic move homepage --to-folder Production`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticMove(args[0], folder, toFolder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", syntheticFolderHelp)
	cmd.Flags().StringVar(&toFolder, "to-folder", "", "synthetics folder (name or ID) to move to (required)")
	_ = cmd.MarkFlagRequired("to-folder")
	return cmd
}

func newSyntheticLocationsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "locations",
		Short: "List the locations checks can probe from",
		Long: `List the locations synthetic checks of the organization can probe from, with
the check types each serves and whether it is online. A check's locations
field takes these IDs.`,
		Example: `  o2 synthetic locations
  o2 synthetic locations -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyntheticLocations()
		},
	}
}

func runSyntheticList(folder string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	folderID := ""
	if folder != "" {
		if folderID, err = requireFolderID(ctx, s.client, s.org, "synthetics", folder); err != nil {
			return err
		}
	}
	list, err := s.client.ListSyntheticChecks(ctx, s.org, folderID)
	if err != nil {
		return syntheticFail(err, "Failed to list synthetics")
	}
	if len(list) == 0 {
		output.PrintWarning("No synthetic checks found")
		return nil
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	for i := range list {
		list[i].Target = redactedTarget(list[i].Target)
	}
	if printed, err := printAPIObject(list); printed || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tTYPE\tTARGET\tFOLDER\tENABLED\tSTATUS")
	for _, c := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%t\t%s\n", c.ID, c.Name, c.Type, c.Target, orDefaultFolder(c.FolderID), c.Enabled, c.Status)
	}
	return nil
}

// syntheticFail explains the catch-all 404 of a server whose synthetics are switched off
func syntheticFail(err error, what string) error {
	if openobserve.IsSyntheticsDisabled(err) {
		return fail(err, what+": synthetics are switched off on this server (ZO_SYNTHETICS_ENABLED)")
	}
	return fail(err, fmt.Sprintf("%s: %v", what, err))
}

func runSyntheticGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{folder: folder, configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		item, err := lookupSynthetic(ctx, &session{client: e.client, org: e.org}, ref, folder)
		if err != nil {
			return err
		}
		objs, err := e.synthetics(item.ID)
		if err != nil {
			return syntheticFail(err, fmt.Sprintf("Failed to export synthetic '%s'", ref))
		}
		if len(objs) == 0 {
			return fail(errors.New("not found"), fmt.Sprintf("synthetic '%s' not found", ref))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupSynthetic(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	check, body, err := readSyntheticStored(ctx, s.client, s.org, openobserve.SyntheticListItem{ID: item.ID, Name: item.Name, FolderID: item.FolderID})
	if err != nil {
		return syntheticFail(err, "Failed to get synthetic")
	}
	openobserve.RedactSyntheticCredentials(body)
	if printed, err := output.PrintObject(body, outputFormat); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nFolder:      %s\nType:        %s\nTarget:      %s\nEnabled:     %t\nLocations:   %s\n",
		check.ID, check.Name, orDefaultFolder(check.FolderID), check.Type, redactedTarget(check.Target), check.Enabled, strings.Join(check.Locations, ", "))
	schedule := fmt.Sprintf("every %d %s", check.Frequency.Interval, check.Frequency.Type)
	if check.Frequency.Type == "cron" {
		schedule = "cron " + check.Frequency.Cron
	}
	fmt.Fprintf(output.Stdout, "Schedule:    %s\n", schedule)
	if check.Auth != nil {
		fmt.Fprintf(output.Stdout, "Auth:        %s (credentials not shown)\n", check.Auth.Type)
	}
	return nil
}

func runSyntheticCreate(file, folder string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	checks, folders, err := readSyntheticFile(file, crd)
	if err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for i, body := range checks {
		name, _ := body["name"].(string)
		if err := openobserve.KeepSyntheticCredentials(body, nil); err != nil {
			return syntheticCredentialError(fmt.Errorf("synthetic '%s': %w", name, err), crd)
		}
		existing, err := s.client.FindSynthetics(ctx, s.org, name)
		if err != nil {
			return syntheticFail(err, "Failed to list synthetics")
		}
		if len(existing) > 0 {
			return fail(errors.New("check exists"), fmt.Sprintf("a synthetic named '%s' already exists with ID %s (use 'o2 synthetic update' or 'o2 apply')", name, existing[0].ID))
		}
		folderRef := folders[i]
		if folder != "" {
			folderRef = folder
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		id, err := writeSynthetic(ctx, s.client, s.org, folderRef, nil, raw)
		if err != nil {
			return syntheticFail(err, fmt.Sprintf("Failed to create synthetic '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Synthetic '%s' created with ID %s", name, id))
	}
	return nil
}

func runSyntheticUpdate(ref, folder, file string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	checks, folders, err := readSyntheticFile(file, crd)
	if err != nil {
		return err
	}
	if len(checks) != 1 {
		return fmt.Errorf("%s holds %d synthetics; update one at a time, or use 'o2 apply'", file, len(checks))
	}
	body := checks[0]
	if ref == "" {
		ref, _ = body["name"].(string)
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupSynthetic(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	current, stored, err := readSyntheticStored(ctx, s.client, s.org, openobserve.SyntheticListItem{ID: item.ID, Name: item.Name, FolderID: item.FolderID})
	if err != nil {
		return syntheticFail(err, "Failed to get synthetic")
	}
	if err := openobserve.KeepSyntheticCredentials(body, stored); err != nil {
		return syntheticCredentialError(err, crd)
	}
	// A raw file keeps the check in its folder; a CRD moves it to the spec's folder.
	folderRef := orDefaultFolder(current.FolderID)
	if crd && folders[0] != "" {
		folderRef = folders[0]
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if _, err := writeSynthetic(ctx, s.client, s.org, folderRef, current, raw); err != nil {
		return syntheticFail(err, fmt.Sprintf("Failed to update synthetic '%s'", current.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Synthetic '%s' (ID %s) updated", current.Name, current.ID))
	return nil
}

func runSyntheticDelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupSynthetic(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.DeleteSyntheticStrict(ctx, s.org, item.ID, item.FolderID); err != nil {
		return syntheticFail(err, fmt.Sprintf("Failed to delete synthetic '%s'", item.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Synthetic '%s' (ID %s) deleted", item.Name, item.ID))
	return nil
}

func runSyntheticToggle(ref, folder string, enable bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupSynthetic(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.SetSyntheticEnabled(ctx, s.org, item.ID, item.FolderID, enable); err != nil {
		return syntheticFail(err, fmt.Sprintf("Failed to update synthetic '%s'", item.Name))
	}
	state := "paused"
	if enable {
		state = "enabled"
	}
	output.PrintSuccess(fmt.Sprintf("Synthetic '%s' (ID %s) %s", item.Name, item.ID, state))
	return nil
}

func runSyntheticMove(ref, folder, toFolder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupSynthetic(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	to, err := requireFolderID(ctx, s.client, s.org, "synthetics", toFolder)
	if err != nil {
		return err
	}
	if o2plan.SameFolderID(item.FolderID, to) {
		output.PrintInfo(fmt.Sprintf("Synthetic '%s' is already in folder '%s'", item.Name, toFolder))
		return nil
	}
	if err := s.client.MoveSynthetic(ctx, s.org, item.ID, orDefaultFolder(item.FolderID), to); err != nil {
		return syntheticFail(err, fmt.Sprintf("Failed to move synthetic '%s'", item.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Synthetic '%s' (ID %s) moved to folder '%s'", item.Name, item.ID, toFolder))
	return nil
}

func runSyntheticLocations() error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), syntheticTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListSyntheticLocations(ctx, s.org)
	if err != nil {
		return syntheticFail(err, "Failed to list synthetic locations")
	}
	if len(list) == 0 {
		output.PrintWarning("No synthetic locations; an administrator registers them")
		return nil
	}
	if printed, err := printAPIObject(list); printed || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tLABEL\tKIND\tREGION\tTYPES\tENABLED\tSTATUS")
	for _, l := range list {
		status := l.Status
		if status == "" {
			status = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%t\t%s\n", l.ID, l.Label, l.Kind, l.Region, strings.Join(l.Types, ","), l.Enabled, status)
	}
	return nil
}

// redactedTarget is a check's target URL without its password, lone user name or credential query values
func redactedTarget(target string) string {
	body := map[string]interface{}{"target": target}
	openobserve.RedactSyntheticCredentials(body)
	redacted, _ := body["target"].(string)
	return redacted
}

// lookupSynthetic finds a check by ID, else by name (in folder when given); a name several checks share is an error
func lookupSynthetic(ctx context.Context, s *session, ref, folder string) (*openobserve.SyntheticCheckSummary, error) {
	folderID := ""
	if folder != "" {
		var err error
		if folderID, err = requireFolderID(ctx, s.client, s.org, "synthetics", folder); err != nil {
			return nil, err
		}
	}
	list, err := s.client.ListSyntheticChecks(ctx, s.org, folderID)
	if err != nil {
		return nil, syntheticFail(err, "Failed to list synthetics")
	}
	var named []openobserve.SyntheticCheckSummary
	for _, c := range list {
		if c.ID == ref {
			return &c, nil
		}
		if c.Name == ref {
			named = append(named, c)
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("synthetic '%s' not found", ref))
	case 1:
		return &named[0], nil
	}
	return nil, fmt.Errorf("%d synthetics are named '%s'; pass --folder or the check ID", len(named), ref)
}

// readSyntheticFile reads one raw check, or the Synthetic documents of a CRD file with their credentials resolved from
// the Secret documents of the file; it returns each check's body and folder reference
func readSyntheticFile(file string, crd bool) ([]map[string]interface{}, []string, error) {
	if !crd {
		body, _, err := readRawObject(file)
		if err != nil {
			return nil, nil, err
		}
		name, _ := body["name"].(string)
		if name == "" || body["type"] == nil || body["target"] == nil {
			return nil, nil, fmt.Errorf("%s needs name, type and target", file)
		}
		return []map[string]interface{}{body}, []string{rawFolderID(body)}, nil
	}
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, nil, err
	}
	refs, docs, err := collectRefs(docs)
	if err != nil {
		return nil, nil, err
	}
	var bodies []map[string]interface{}
	var folders []string
	for _, doc := range docs {
		if doc.kind.name != "synthetic" {
			continue
		}
		var obj o2types.OpenObserveSynthetic
		if err := decodeCRD(doc, &obj); err != nil {
			return nil, nil, err
		}
		if err := requireName(doc, obj.Spec.Name); err != nil {
			return nil, nil, err
		}
		scoped := refs.in(obj.Namespace)
		body, err := openobserve.SyntheticBody(openobserve.SyntheticFromSpec(&obj.Spec, scoped.secret))
		if err == nil {
			err = scoped.lookupErr()
		}
		if err != nil {
			return nil, nil, err
		}
		bodies = append(bodies, body)
		folders = append(folders, specFolderRef(obj.Spec.FolderName, obj.Spec.FolderID))
	}
	if len(bodies) == 0 {
		return nil, nil, fmt.Errorf("%s holds no Synthetic", file)
	}
	return bodies, folders, nil
}
