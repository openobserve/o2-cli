package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"gopkg.in/yaml.v3"
)

// yamlCanary is a value of at most 10 characters, which the YAML libraries quote whole in their diagnostics
const yamlCanary = "Kq7vX2pLm"

// yamlNumberCanary is a number, which encoding/json quotes in a type error
const yamlNumberCanary = "9081726354"

// yamlTags are the explicit tags whose mismatch the YAML libraries report with the value
var yamlTags = []string{"!!int", "!!float", "!!bool", "!!timestamp"}

// captureWarnings sends warnings to a buffer for the rest of the test
func captureWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	saved := output.Stderr
	output.Stderr = &buf
	t.Cleanup(func() { output.Stderr = saved })
	return &buf
}

// canaryDocuments are manifests whose decoding fails on the canary: tag mismatches, a bare scalar and a number in a typed field
func canaryDocuments() map[string]string {
	docs := map[string]string{"bare scalar": yamlCanary + "\n"}
	for _, tag := range yamlTags {
		docs["CRD "+tag] = "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec:\n  name: f\n  function: " +
			tag + " " + yamlCanary + "\n"
		docs["Secret "+tag] = "apiVersion: v1\nkind: Secret\nmetadata: {name: s}\nstringData:\n  password: " + tag + " " + yamlCanary + "\n"
	}
	return docs
}

func TestSecurityYAMLErrorsNeverQuoteValuesThroughLoadManifests(t *testing.T) {
	warnings := captureWarnings(t)
	for name, text := range canaryDocuments() {
		_, err := loadManifests([]string{writeFile(t, "m.yaml", text)}, true)
		if err == nil {
			t.Fatalf("%s: the document was accepted", name)
		}
		if strings.Contains(err.Error(), yamlCanary) || strings.Contains(warnings.String(), yamlCanary) {
			t.Fatalf("%s: the error quotes the value: %v %s", name, err, warnings)
		}
		if !strings.Contains(err.Error(), "document 1") {
			t.Fatalf("%s: the error must name the document: %v", name, err)
		}
	}
}

func TestSecurityYAMLErrorsNeverQuoteValuesAtEveryParser(t *testing.T) {
	parsers := map[string]func(string) error{
		"destination": func(p string) error { _, err := parseDestinationFile(p); return err },
		"template":    func(p string) error { _, err := parseTemplateFile(p); return err },
		"function":    func(p string) error { _, err := parseFunctionFile(p); return err },
		"pipeline":    func(p string) error { _, err := parsePipelineFile(p); return err },
		"dashboard":   func(p string) error { _, err := parseDashboardFile(p); return err },
		"alert":       func(p string) error { _, err := parseAlertFile(p); return err },
		"promrule":    func(p string) error { _, err := loadPrometheusRulesFromFile(p); return err },
		"binding":     func(p string) error { _, err := loadBindingSpec(p); return err },
		"object":      func(p string) error { _, err := readJSONObject(p); return err },
		"org settings": func(p string) error {
			_, err := orgSettingsChange(p, nil)
			return err
		},
	}
	inputs := map[string]string{"bare scalar": yamlCanary + "\n",
		"number": "spec: {enabled: " + yamlNumberCanary + ", isDefault: " + yamlNumberCanary + ", skipTlsVerify: " + yamlNumberCanary + "}\n"}
	for _, tag := range yamlTags {
		inputs[tag] = "groups: " + tag + " " + yamlCanary + "\n"
	}
	for parser, parse := range parsers {
		for input, text := range inputs {
			err := parse(writeFile(t, "f.yaml", text))
			if input == "!!int" && err == nil {
				t.Fatalf("%s: a tag mismatch was accepted", parser)
			}
			if err != nil && (strings.Contains(err.Error(), yamlCanary) || strings.Contains(err.Error(), yamlNumberCanary)) {
				t.Fatalf("%s with %s: the error quotes the value: %v", parser, input, err)
			}
			if parser == "destination" && input == "number" && (err == nil || !strings.Contains(err.Error(), "a value at or under field spec.skipTlsVerify is not the true or false it needs to be")) {
				t.Fatalf("a JSON type error must name the field and type: %v", err)
			}
		}
	}
}

func TestSecurityConfigFileErrorNeverQuotesValues(t *testing.T) {
	for _, tag := range yamlTags {
		cfg := seedConfig(t, "profiles:\n  default:\n    endpoint: https://o2.example\n    password: "+tag+" "+yamlCanary+"\n")
		_, stderr, err := runCLI(t, "", "--config", cfg, "configure", "list")
		if tag == "!!int" && (err == nil || !strings.Contains(stderr, "failed to read config file")) {
			t.Fatalf("a config with a tag mismatch was read: %v %s", err, stderr)
		}
		if strings.Contains(stderr, yamlCanary) {
			t.Fatalf("%s: the config error quotes the value: %s", tag, stderr)
		}
	}
}

func TestSecurityCrossDocumentAliasIsRefused(t *testing.T) {
	text := "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: a}\nspec: {name: a, function: &v " + yamlCanary + "}\n" +
		"---\napiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: b}\nspec: {name: b, function: *v}\n"
	_, err := loadManifests([]string{writeFile(t, "x.yaml", text)}, true)
	if err == nil || !strings.Contains(err.Error(), "document 2") || !strings.Contains(err.Error(), "outside its document") ||
		strings.Contains(err.Error(), yamlCanary) {
		t.Fatalf("a cross-document alias must be refused by document, not value: %v", err)
	}
	if _, err := yamlValue("a: &v " + yamlCanary + "\n---\nb: *v\n"); err == nil || strings.Contains(err.Error(), yamlCanary) {
		t.Fatalf("collector YAML with a cross-document alias was read: %v", err)
	}
}

func TestSecurityInDocumentAliasStillWorks(t *testing.T) {
	text := "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec:\n  name: &n f_alias\n  function: \".a = 1\"\n" +
		"  params: *n\n"
	docs, err := loadManifests([]string{writeFile(t, "f.yaml", text)}, true)
	if err != nil || len(docs) != 1 || !strings.Contains(string(docs[0].raw), `"params":"f_alias"`) {
		t.Fatalf("an alias inside its own document must resolve: %v %v", err, docs)
	}
}

func TestSecurityAnchorInSecretIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"alias in the Secret": "apiVersion: v1\nkind: Secret\nmetadata: {name: s}\nstringData: {a: &p " + yamlCanary + ", b: *p}\n",
		"anchor only":         "apiVersion: v1\nkind: Secret\nmetadata: {name: s}\nstringData: {a: &p " + yamlCanary + "}\n",
		"anchor for another document": "apiVersion: v1\nkind: Secret\nmetadata: {name: s}\nstringData: {password: &p " + yamlCanary + "}\n---\n" +
			"apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec: {name: f, function: *p}\n",
		"kind through a merge key": "base: &b {kind: Secret}\n<<: *b\napiVersion: v1\nmetadata: {name: s}\nstringData: {a: " + yamlCanary + "}\n",
	} {
		_, err := loadManifests([]string{writeFile(t, "s.yaml", text)}, true)
		if err == nil || !strings.Contains(err.Error(), "a Secret may not use YAML anchors or aliases") || !strings.Contains(err.Error(), "document 1") ||
			strings.Contains(err.Error(), yamlCanary) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestSecurityAliasAmplificationIsRefusedBeforeMarshal(t *testing.T) {
	var b strings.Builder
	b.WriteString("apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec:\n  name: f\n")
	b.WriteString("  l0: &l0 [\"" + strings.Repeat("x", 1024) + "\"]\n")
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&b, "  l%d: &l%d [%s]\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d, ", i-1), 10), ", "))
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := parseCRDDocuments("bomb.yaml", []byte(b.String()), newYAMLBudget())
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "bomb.yaml: document 1") || !strings.Contains(err.Error(), "expands to more than 64 MiB") {
		t.Fatalf("a 1 GiB expansion was not refused: %v", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 16<<20 {
		t.Fatalf("refusing the expansion allocated %d bytes", grew)
	}
	small := &yamlBudget{documents: 10, bytes: 2000}
	text := "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec: {name: f, function: &v \"" +
		strings.Repeat("y", 600) + "\", params: *v, extra: [*v, *v]}\n"
	if _, err := parseCRDDocuments("small.yaml", []byte(text), small); err == nil || !strings.Contains(err.Error(), "the files expand to more than") {
		t.Fatalf("the command-wide budget was not applied: %v", err)
	}
}

func TestSecuritySkippedDocumentsCountAndWarnBriefly(t *testing.T) {
	warnings := captureWarnings(t)
	var many strings.Builder
	for i := 0; i <= maxManifestDocuments; i++ {
		fmt.Fprintf(&many, "---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: c%d}\n", i)
	}
	if _, err := loadManifests([]string{writeFile(t, "many.yaml", many.String())}, true); err == nil ||
		!strings.Contains(err.Error(), "more than 10000 documents") {
		t.Fatalf("skipped documents must count toward the limit: %v", err)
	}
	if n := strings.Count(warnings.String(), "skipping"); n != maxSkipWarnings {
		t.Fatalf("want %d skip warnings, got %d", maxSkipWarnings, n)
	}

	warnings.Reset()
	var some strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&some, "---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: c%d}\n", i)
	}
	some.WriteString("---\napiVersion: openobserve.ai/v1alpha1\nkind: Alrt\nmetadata: {name: typo}\n")
	some.WriteString("---\n---\napiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec: {name: f, function: \".a = 1\"}\n")
	docs, err := loadManifests([]string{writeFile(t, "some.yaml", some.String())}, true)
	if err != nil || len(docs) != 1 {
		t.Fatalf("the managed document must load: %v %v", err, docs)
	}
	if n := strings.Count(warnings.String(), "skipping"); n != maxSkipWarnings+1 || !strings.Contains(warnings.String(), "skipped 11 documents in all") ||
		!strings.Contains(warnings.String(), `kind "Alrt"`) {
		t.Fatalf("want %d foreign skip warnings, the openobserve.ai one named, and one total:\n%s", maxSkipWarnings, warnings)
	}
}

func TestSecurityOwnSkipWarningsHaveTheirOwnCap(t *testing.T) {
	warnings := captureWarnings(t)
	var b strings.Builder
	for i := 0; i < maxOwnSkipWarnings+5; i++ {
		fmt.Fprintf(&b, "---\napiVersion: openobserve.ai/v1alpha1\nkind: Future%d\nmetadata: {name: n%d}\n", i, i)
	}
	b.WriteString("---\napiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec: {name: f, function: \".a = 1\"}\n")
	if _, err := loadManifests([]string{writeFile(t, "own.yaml", b.String())}, true); err != nil {
		t.Fatal(err)
	}
	out := warnings.String()
	if n := strings.Count(out, "skipping"); n != maxOwnSkipWarnings || !strings.Contains(out, fmt.Sprintf("skipped %d documents in all", maxOwnSkipWarnings+5)) {
		t.Fatalf("want %d openobserve.ai skip warnings and one total:\n%s", maxOwnSkipWarnings, out)
	}
}

func TestSecuritySkipWarningQuotesKind(t *testing.T) {
	warnings := captureWarnings(t)
	text := "apiVersion: \"v1\\nforged\"\nkind: \"Conf\\e[2Jig\"\nmetadata: {name: c}\n---\n" +
		"apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec: {name: f, function: \".a = 1\"}\n"
	if _, err := loadManifests([]string{writeFile(t, "q.yaml", text)}, true); err != nil {
		t.Fatal(err)
	}
	out := warnings.String()
	if !strings.Contains(out, `apiVersion "v1\nforged", kind "Conf\x1b[2Jig"`) || strings.Contains(out, "\x1b") || strings.Contains(out, "v1\nforged") {
		t.Fatalf("the skip warning must quote the file's apiVersion and kind: %q", out)
	}
}

// exampleOutcomes are the examples the CRD loader does not apply: raw Prometheus rules, and kinds o2 skips
var exampleOutcomes = map[string]string{
	"prometheusrules/prometheus-rules.yaml":       "has no apiVersion and kind",
	"prometheusrules/prometheusrule-binding.yaml": "skipped",
	"prometheusrules/prometheusrule-example.yaml": "skipped",
}

func TestSecurityExamplesStillLoad(t *testing.T) {
	root := filepath.Join("..", "..", "examples")
	loaded, outcomes := 0, map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		docs, perr := parseCRDDocuments(path, data, newYAMLBudget())
		switch want, special := exampleOutcomes[rel]; {
		case special && want == "skipped":
			if perr != nil || len(docs) != 0 {
				t.Errorf("%s must be skipped: %v (%d documents)", rel, perr, len(docs))
			}
			outcomes[rel] = true
		case special:
			if perr == nil || !strings.Contains(perr.Error(), want) {
				t.Errorf("%s must be refused with %q: %v", rel, want, perr)
			}
			outcomes[rel] = true
		default:
			want, got := exampleIdentities(t, data), loadedIdentities(t, docs)
			if perr != nil || len(want) == 0 || strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("%s must load every managed document %v, got %v: %v", rel, want, got, perr)
				return nil
			}
			loaded++
		}
		return nil
	})
	if err != nil || loaded < 40 || len(outcomes) != len(exampleOutcomes) {
		t.Fatalf("the examples were not all checked: %v (%d loaded, %d of %d special cases seen)", err, loaded, len(outcomes), len(exampleOutcomes))
	}
}

// exampleIdentities are the kind and metadata.name of every openobserve.ai document of a file, read with plain yaml.v3
func exampleIdentities(t *testing.T, data []byte) []string {
	t.Helper()
	var out []string
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
			Metadata   struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
		}
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("an example is not YAML: %v", err)
		}
		if strings.HasPrefix(doc.APIVersion, "openobserve.ai/") {
			out = append(out, doc.Kind+"/"+doc.Metadata.Name)
		}
	}
}

// loadedIdentities are the kind and metadata.name of every document the loader kept
func loadedIdentities(t *testing.T, docs []manifestDoc) []string {
	t.Helper()
	var out []string
	for _, d := range docs {
		var obj struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal(d.raw, &obj); err != nil {
			t.Fatal(err)
		}
		out = append(out, d.kind.kind+"/"+obj.Metadata.Name)
	}
	return out
}
