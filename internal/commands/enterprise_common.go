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

// partialWriteError is a failed write after an earlier write of the same command succeeded, so something did change
type partialWriteError struct {
	done string
	err  error
}

func (e *partialWriteError) Error() string { return e.done + ": " + e.err.Error() }

func (e *partialWriteError) Unwrap() error { return e.err }

// enterpriseFail is the one line printed for a failed Enterprise call, naming the server's edition or setting when that is the cause
func enterpriseFail(err error, action string) error {
	// The edition messages say nothing was changed, which is false once an earlier write went through.
	var partial *partialWriteError
	if errors.As(err, &partial) {
		return fail(err, fmt.Sprintf("Failed to %s: %s", action, oneLine(err.Error())))
	}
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

// index records a CRD document by kind, metadata.name and namespace for references between documents, refusing a second one
func (r *manifestRefs) index(doc manifestDoc) error {
	if !doc.crd || doc.kind.kind == secretKind.kind {
		return nil
	}
	name, ns := docMeta(doc)
	if name == "" {
		return nil
	}
	if r.named[doc.kind.name] == nil {
		r.named[doc.kind.name] = map[string]map[string]manifestDoc{}
	}
	if r.named[doc.kind.name][name] == nil {
		r.named[doc.kind.name][name] = map[string]manifestDoc{}
	}
	// Kubernetes holds one object per kind, namespace and name, so a reference to a repeated one could mean either.
	if first, dup := r.named[doc.kind.name][name][ns]; dup {
		return fmt.Errorf("%s: %s %s is in the files twice in namespace %q, also at %s; give each document its own metadata.name",
			doc.source, doc.kind.kind, name, ns, first.source)
	}
	r.named[doc.kind.name][name][ns] = doc
	return nil
}

// namedDoc decodes the document of kind whose metadata.name is name, seen from the references' namespace, into obj
func (r *manifestRefs) namedDoc(kind, name string, obj interface{}) (bool, error) {
	if r == nil || r.named == nil {
		return false, nil
	}
	doc, ok, err := inNamespace(r.named[kind][name], r.ns, kindOf(kind).kind+" "+name)
	if !ok {
		return false, err
	}
	return true, decodeCRD(doc, obj)
}

// docMeta is a CRD document's metadata.name and metadata.namespace, empty when it has none
func docMeta(doc manifestDoc) (string, string) {
	var meta struct {
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
	}
	if json.Unmarshal(doc.raw, &meta) != nil {
		return "", ""
	}
	return meta.Metadata.Name, meta.Metadata.Namespace
}

// docNamespace is a CRD document's metadata.namespace
func docNamespace(doc manifestDoc) string {
	_, ns := docMeta(doc)
	return ns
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
