package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// TestCRDFilesKeepCamelCaseFields guards against decoding CRDs with yaml.v3, which ignores the API types' JSON tags
func TestCRDFilesKeepCamelCaseFields(t *testing.T) {
	pipeline, err := parsePipelineFile(writeFile(t, "pipeline.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Pipeline
metadata:
  name: p
spec:
  configRef:
    name: c
  name: scheduled-errors
  source:
    sourceType: scheduled
    streamType: logs
    queryCondition:
      type: sql
      sql: SELECT * FROM "default"
    triggerCondition:
      period: 10
      frequency: 10
      frequencyType: minutes
  nodes:
    - id: out
      type: stream
      config:
        stream_name: error_logs
  edges: []
`))
	if err != nil {
		t.Fatal(err)
	}
	src := pipeline.Spec.Source
	if src.SourceType != "scheduled" || src.StreamType != "logs" || src.QueryCondition == nil || src.QueryCondition.SQL == "" {
		t.Fatalf("pipeline source lost fields: %+v", src)
	}
	if len(pipeline.Spec.Nodes) != 1 || pipeline.Spec.Nodes[0].Config == nil ||
		!strings.Contains(string(pipeline.Spec.Nodes[0].Config.Raw), "error_logs") {
		t.Fatalf("pipeline node config lost: %+v", pipeline.Spec.Nodes)
	}

	fn, err := parseFunctionFile(writeFile(t, "function.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Function
spec:
  name: f
  function: ". = ."
  transType: 1
  numArgs: 2
`))
	if err != nil {
		t.Fatal(err)
	}
	if fn.Spec.TransType != 1 || fn.Spec.NumArgs != 2 {
		t.Fatalf("function lost transType or numArgs: %+v", fn.Spec)
	}

	dest, err := parseDestinationFile(writeFile(t, "destination.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Destination
spec:
  name: d
  type: http
  url: https://example.com
  skipTlsVerify: true
  destinationTypeName: custom
`))
	if err != nil {
		t.Fatal(err)
	}
	if !dest.Spec.SkipTLSVerify || dest.Spec.DestinationTypeName != "custom" {
		t.Fatalf("destination lost skipTlsVerify or destinationTypeName: %+v", dest.Spec)
	}

	tmpl, err := parseTemplateFile(writeFile(t, "template.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: AlertTemplate
spec:
  name: t
  type: http
  body: "{}"
  isDefault: true
`))
	if err != nil {
		t.Fatal(err)
	}
	if !tmpl.Spec.IsDefault {
		t.Fatalf("template lost isDefault: %+v", tmpl.Spec)
	}
}

// TestImportPrometheusDisabled checks that --disabled reaches the payload, so an imported alert cannot notify before review
func TestImportPrometheusDisabled(t *testing.T) {
	rule := importableRule{Name: "HighLatency", GroupName: "g", Expr: "latency_seconds > 1"}
	for _, enabled := range []bool{true, false} {
		payload, err := buildPrometheusAlertJSON("latency_seconds", "metrics", []string{"d"}, rule, enabled)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.Unmarshal(payload, &body); err != nil {
			t.Fatal(err)
		}
		if body.Enabled != enabled {
			t.Fatalf("enabled = %v in payload, want %v: %s", body.Enabled, enabled, payload)
		}
	}
}

func TestK8sNamesNeverEndInAHyphen(t *testing.T) {
	long := strings.Repeat("a", 62) + "_b"
	valid := regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	if n := toK8sName(long); !valid.MatchString(n) {
		t.Fatalf("toK8sName(%q) = %q, not a Kubernetes name", long, n)
	}
	names := newResourceNames()
	for i := 0; i < 3; i++ {
		if n := names.fresh(kindOf("alert"), strings.Repeat("a", 61)+"_b"); !valid.MatchString(n) {
			t.Fatalf("collision name %q is not a Kubernetes name", n)
		}
	}
	if crd := buildK8sAlertCRD(importableRule{Name: "!!!"}, "s", "", "c", "", "", nil); !valid.MatchString(crd.Metadata.Name) {
		t.Fatalf("a rule name with no usable characters gave metadata.name %q", crd.Metadata.Name)
	}
}

func TestGeneratedAlertsGetDistinctK8sNames(t *testing.T) {
	file := writeFile(t, "rules.yaml", `groups:
- name: g1
  rules:
  - alert: Disk_Full
    expr: disk_used > 90
  - alert: disk_full
    expr: disk_used > 95
  - alert: disk-full
    expr: disk_used > 99
- name: g2
  rules:
  - alert: Disk_Full
    expr: disk_used > 80
`)
	out := filepath.Join(t.TempDir(), "alerts.yaml")
	_, stderr, err := runCLI(t, "", "alert", "generate-k8s", "-f", file, "--destination", "d", "--output-file", out)
	if err != nil {
		t.Fatalf("generate-k8s: %v (%s)", err, stderr)
	}
	if !strings.Contains(stderr, "alert 'Disk_Full' is generated more than once") {
		t.Fatalf("want a warning for the rule name used twice, stderr %q", stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	byAlert := map[string]string{}
	for _, doc := range strings.Split(string(data), "---\n")[1:] {
		var crd k8sAlertCRD
		if err := yaml.Unmarshal([]byte(doc), &crd); err != nil {
			t.Fatalf("%v:\n%s", err, doc)
		}
		if other, ok := seen[crd.Metadata.Name]; ok && other != crd.Spec.Name {
			t.Fatalf("alerts %s and %s share metadata.name=%s", other, crd.Spec.Name, crd.Metadata.Name)
		}
		if name, ok := byAlert[crd.Spec.Name]; ok && name != crd.Metadata.Name {
			t.Fatalf("one server alert %s got two metadata.names %s and %s", crd.Spec.Name, name, crd.Metadata.Name)
		}
		seen[crd.Metadata.Name], byAlert[crd.Spec.Name] = crd.Spec.Name, crd.Metadata.Name
	}
	if len(seen) != 3 || len(byAlert) != 3 {
		t.Fatalf("want 3 alerts with distinct metadata.name, got %v", seen)
	}
}

func TestPrometheusPendingDurationsKeepMilliseconds(t *testing.T) {
	for in, want := range map[string]string{"500ms": "500ms", "1s500ms": "1s500ms", "1h30m": "1h30m", "90s": "1m30s"} {
		d, err := parsePrometheusDuration(in)
		if got := formatPrometheusDuration(d); err != nil || got != want {
			t.Fatalf("for %s became %s (%v), want %s", in, got, err, want)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"groups":[{"name":"g","rules":[{"type":"alerting","name":"r","query":"up == 0","duration":1.5}]}]}}`))
	}))
	defer srv.Close()
	rules, err := loadPrometheusRulesFromAPI(srv.URL)
	if err != nil || len(rules) != 1 || rules[0].ForDuration != 1500*time.Millisecond {
		t.Fatalf("an API duration of 1.5 seconds: %v %+v", err, rules)
	}
}
