package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// enterpriseTimeout bounds one command of the Enterprise kinds
const enterpriseTimeout = 2 * time.Minute

// enterpriseFail is the one line printed for a failed Enterprise call, naming the server's edition or setting when that is the cause
func enterpriseFail(err error, action string) error {
	var required *openobserve.EnterpriseRequiredError
	if errors.As(err, &required) {
		return fail(err, fmt.Sprintf("%s requires OpenObserve Enterprise; this server is the open source edition or an older release, so nothing was changed", required.Feature))
	}
	var disabled *openobserve.FeatureDisabledError
	if errors.As(err, &disabled) {
		return fail(err, fmt.Sprintf("%s is switched off on this OpenObserve server (%s), so nothing was changed", disabled.Feature, disabled.Hint))
	}
	return fail(err, fmt.Sprintf("Failed to %s: %s", action, oneLine(err.Error())))
}

// featureOff marks a server without the feature as errFeatureOff, which a full export skips
func featureOff(what string, err error) error {
	if openobserve.IsEnterpriseRequired(err) || openobserve.IsFeatureDisabled(err) {
		return fmt.Errorf("%s are %w (%v)", what, errFeatureOff, oneLine(err.Error()))
	}
	return err
}

// oneLine joins a multi-line server message, so a failure stays one line on stderr
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// index records a CRD document by kind and metadata.name for references between documents
func (r *manifestRefs) index(doc manifestDoc) {
	if !doc.crd || doc.kind.kind == secretKind.kind {
		return
	}
	var meta struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if json.Unmarshal(doc.raw, &meta) != nil || meta.Metadata.Name == "" {
		return
	}
	if r.named[doc.kind.name] == nil {
		r.named[doc.kind.name] = map[string]manifestDoc{}
	}
	r.named[doc.kind.name][meta.Metadata.Name] = doc
}

// namedDoc decodes the document of kind whose metadata.name is name into obj
func (r *manifestRefs) namedDoc(kind, name string, obj interface{}) (bool, error) {
	if r == nil || r.named == nil {
		return false, nil
	}
	doc, ok := r.named[kind][name]
	if !ok {
		return false, nil
	}
	return true, decodeCRD(doc, obj)
}

// exporting reports whether kind is exported in the same run
func (e *exporter) exporting(kind string) bool {
	for _, k := range e.kinds {
		if k.name == kind {
			return true
		}
	}
	return false
}

// readCRDsOf reads the documents of one kind from a CRD file, with the references the file holds
func readCRDsOf(file, kind string) ([]manifestDoc, *manifestRefs, error) {
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, nil, err
	}
	refs, docs, err := collectRefs(docs)
	if err != nil {
		return nil, nil, err
	}
	var out []manifestDoc
	for _, d := range docs {
		if d.kind.name == kind {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%s holds no %s", file, kindOf(kind).kind)
	}
	return out, refs, nil
}

// printList prints items for -o json|yaml, or reports an empty list; it returns true when nothing more is to be printed
func printList(items interface{}, n int, what string) (bool, error) {
	if err := checkListFormat(); err != nil {
		return true, err
	}
	if n == 0 {
		output.PrintWarning(fmt.Sprintf("No %s found", what))
		return true, nil
	}
	return printAPIObject(items)
}

// sortedJoin is a list as sorted comma-separated text, - for none
func sortedJoin(list []string) string {
	if len(list) == 0 {
		return "-"
	}
	c := append([]string(nil), list...)
	sort.Strings(c)
	return strings.Join(c, ",")
}

// microsText shows a microsecond timestamp as RFC 3339 UTC, - for none
func microsText(micros int64) string {
	if micros == 0 {
		return "-"
	}
	return time.UnixMicro(micros).UTC().Format(time.RFC3339)
}
