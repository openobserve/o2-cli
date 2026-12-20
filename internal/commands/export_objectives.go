package commands

import (
	"errors"
	"fmt"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// errFeatureOff marks a kind whose routes the server does not have, which a full export skips
var errFeatureOff = errors.New("switched off on this server")

// compositeAlerts exports the composites in --folder or every folder the account can see, or the one only refers to
func (e *exporter) compositeAlerts(only string) ([]exportedObject, error) {
	names, err := e.folderNames("alerts")
	if err != nil {
		return nil, err
	}
	var ids []string
	if only != "" {
		item, err := lookupAlert(e.ctx, e.client, e.org, only, e.opts.folder)
		if err != nil {
			return nil, err
		}
		if item == nil {
			return nil, fmt.Errorf("%s", alertNotFoundMessage(only, e.opts.folder))
		}
		ids = []string{item.AlertID}
	} else {
		list, err := e.typedAlerts()
		if err != nil {
			return nil, err
		}
		for _, a := range list {
			if a.AlertType == "composite" && e.keep(a.Name) {
				ids = append(ids, a.AlertID)
			}
		}
	}
	var out []exportedObject
	for _, id := range ids {
		ca, err := e.client.GetCompositeAlert(e.ctx, e.org, id)
		if err != nil {
			return nil, err
		}
		if ca == nil {
			continue
		}
		spec, notes := openobserve.CompositeAlertSpecFromServer(ca, names[orDefaultFolder(ca.FolderID)])
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("composite-alert"), name: ca.Name, spec: spec, notes: notes})
	}
	return out, nil
}

// typedAlerts lists the alerts of --folder, or of the organization folder by folder when the organization-wide list is refused
func (e *exporter) typedAlerts() ([]openobserve.TypedAlert, error) {
	if e.opts.folder != "" {
		folderID, err := requireFolderID(e.ctx, e.client, e.org, "alerts", e.opts.folder)
		if err != nil {
			return nil, err
		}
		return e.client.ListTypedAlerts(e.ctx, e.org, folderID)
	}
	list, err := e.client.ListTypedAlerts(e.ctx, e.org, "")
	if err == nil || !isRefused(err) {
		return list, err
	}
	folders, err := e.client.ListFolders(e.ctx, e.org, "alerts")
	if err != nil {
		return nil, fmt.Errorf("listing alert folders: %w", err)
	}
	if !hasFolder(folders, "default") {
		folders = append(folders, openobserve.FolderResponse{FolderID: "default", Name: "default"})
	}
	seen := map[string]bool{}
	var all []openobserve.TypedAlert
	for _, f := range folders {
		got, err := e.client.ListTypedAlerts(e.ctx, e.org, f.FolderID)
		if err != nil {
			return nil, fmt.Errorf("listing alerts in folder '%s': %w", f.FolderID, err)
		}
		for _, a := range got {
			if !seen[a.AlertID] {
				seen[a.AlertID] = true
				all = append(all, a)
			}
		}
	}
	return all, nil
}

// slos exports the SLOs of --folder or of the organization, or the one whose ID or name is only
func (e *exporter) slos(only string) ([]exportedObject, error) {
	names, err := e.folderNames("alerts")
	if err != nil {
		return nil, err
	}
	folderID := ""
	if e.opts.folder != "" {
		if folderID, err = requireFolderID(e.ctx, e.client, e.org, "alerts", e.opts.folder); err != nil {
			return nil, err
		}
	}
	list, err := e.client.ListSLOs(e.ctx, e.org, folderID)
	if err != nil {
		if openobserve.IsNotFoundError(err) {
			return nil, fmt.Errorf("SLOs are %w (%v)", errFeatureOff, err)
		}
		return nil, err
	}
	var out []exportedObject
	for i := range list {
		s := &list[i]
		if (only != "" && s.ID != only && s.Name != only) || !e.keep(s.Name) {
			continue
		}
		spec, err := openobserve.SLOSpecFromServer(s, names[orDefaultFolder(s.FolderID)])
		if err != nil {
			if err := e.skip("SLO", s.Name, err); err != nil {
				return nil, err
			}
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("slo"), name: s.Name, spec: spec})
	}
	return out, nil
}

// synthetics exports the checks of --folder or of the organization, or the one whose ID or name is only; credentials
// become placeholders
func (e *exporter) synthetics(only string) ([]exportedObject, error) {
	folderID := ""
	if e.opts.folder != "" {
		var err error
		if folderID, err = requireFolderID(e.ctx, e.client, e.org, "synthetics", e.opts.folder); err != nil {
			return nil, err
		}
	}
	list, err := e.client.ListSyntheticChecks(e.ctx, e.org, folderID)
	if err != nil {
		if openobserve.IsSyntheticsDisabled(err) {
			return nil, fmt.Errorf("synthetics are %w (%v)", errFeatureOff, err)
		}
		return nil, err
	}
	names, err := e.folderNames("synthetics")
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, item := range list {
		if (only != "" && item.ID != only && item.Name != only) || !e.keep(item.Name) {
			continue
		}
		// The list leaves out each check's config.
		check, err := e.client.GetSynthetic(e.ctx, e.org, item.ID)
		if err != nil {
			return nil, fmt.Errorf("reading synthetic '%s': %w", item.Name, err)
		}
		if check == nil {
			continue
		}
		spec, notes, err := openobserve.SyntheticSpecFromServer(check, names[orDefaultFolder(check.FolderID)])
		if err != nil {
			return nil, err
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("synthetic"), name: check.Name, spec: spec, notes: notes})
	}
	return out, nil
}

// skipFeatureOff turns a kind the server does not have into a warning when every kind is exported
func skipFeatureOff(k crdKind, err error, explicit bool) error {
	if !explicit && errors.Is(err, errFeatureOff) {
		output.PrintWarning(fmt.Sprintf("skipping %s: %v", k.plural, err))
		return nil
	}
	return err
}

// explicitKinds reports whether --kind was given, rather than the default kinds
func explicitKinds(kinds []string) bool {
	return strings.Join(kinds, ",") != strings.Join(allKindNames(), ",")
}

// allKindNames are the kinds a plain export writes: every kind but those exported only when named
func allKindNames() []string {
	out := make([]string, 0, len(crdKinds))
	for _, k := range crdKinds {
		if k.defaultExport {
			out = append(out, k.name)
		}
	}
	return out
}
