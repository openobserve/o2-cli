package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

func TestAlertGetShowsTriggerFrequencyAndPeriod(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/alerts", map[string]interface{}{"list": []map[string]interface{}{{
		"alert_id": "a1", "name": "cpu", "folder_id": "default", "enabled": true,
		"trigger_condition": map[string]interface{}{"frequency": 5, "period": 10},
	}}})

	stdout, stderr, err := runCLI(t, srv.URL, "alert", "get", "a1", "-o", "wide")
	if err != nil {
		t.Fatalf("alert get -o wide: %v (stderr %q)", err, stderr)
	}
	if !strings.Contains(stdout, "5m") || !strings.Contains(stdout, "10m") {
		t.Fatalf("wide get must show frequency 5m and period 10m:\n%s", stdout)
	}
	stdout, _, err = runCLI(t, srv.URL, "alert", "get", "a1", "-o", "json")
	if err != nil {
		t.Fatalf("alert get -o json: %v", err)
	}
	var items []output.AlertItem
	if err := json.Unmarshal([]byte(stdout), &items); err != nil || len(items) != 1 || items[0].Frequency != 5 || items[0].Period != 10 {
		t.Fatalf("json get must carry frequency 5 and period 10: %v\n%s", err, stdout)
	}
}

func TestRumTokenGetMissingTokenFailsInEveryFormat(t *testing.T) {
	for _, tok := range []interface{}{nil, "  "} {
		fs, srv := newFakeServer(t)
		fs.json("GET /api/default/rumtoken", map[string]interface{}{"data": map[string]interface{}{"user": "root@example.com", "rum_token": tok}})
		for _, format := range []string{"table", "json", "yaml", "wide"} {
			stdout, _, err := runCLI(t, srv.URL, "rum-token", "get", "-o", format)
			if err == nil || !strings.Contains(err.Error(), "has no RUM token") {
				t.Fatalf("token %v, -o %s: want a missing-token error, got %v (stdout %q)", tok, format, err, stdout)
			}
		}
	}
}

func TestPrometheusRuleForDurationIsStrict(t *testing.T) {
	for _, bad := range []string{"5minutes", "five minutes", "1m1h", "5m5m", "5", "1.5m", "-5m", "m", "300y", "106752d"} {
		file := writeFile(t, "rules.yaml", "groups:\n- name: g\n  rules:\n  - alert: HighCPU\n    expr: up == 0\n    for: "+bad+"\n")
		rules, err := loadPrometheusRulesFromFile(file)
		if err == nil || !strings.Contains(err.Error(), "HighCPU") {
			t.Fatalf("for: %s must fail naming the rule, got %v %+v", bad, err, rules)
		}
	}
	for in, want := range map[string]string{"0": "", "": "", "1h30m": "1h30m", "500ms": "500ms", "1d": "24h", "1w2d": "216h", "1y": "8760h"} {
		file := writeFile(t, "rules.yaml", "groups:\n- name: g\n  rules:\n  - alert: HighCPU\n    expr: up == 0\n    for: \""+in+"\"\n")
		rules, err := loadPrometheusRulesFromFile(file)
		if err != nil || len(rules) != 1 || formatPrometheusDuration(rules[0].ForDuration) != want {
			t.Fatalf("for: %q: %v %+v, want %s", in, err, rules, want)
		}
	}
}

func TestInitConfigForgetsThePreviousFile(t *testing.T) {
	for _, k := range []string{config.EnvEndpoint, config.EnvUsername, config.EnvPassword, config.EnvOrgID, config.EnvProfile, config.EnvTLSVerify} {
		t.Setenv(k, "")
	}
	saved := cfgFile
	t.Cleanup(func() { cfgFile = saved; viper.Reset() })
	dir := t.TempDir()
	a := filepath.Join(dir, "a.yaml")
	if err := os.WriteFile(a, []byte("profiles:\n  default:\n    endpoint: https://one.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgFile = a
	initConfig()
	if p, err := config.Resolve("default", config.Overrides{}); err != nil || p.Endpoint != "https://one.example" {
		t.Fatalf("a.yaml did not load: %v %+v", err, p)
	}
	cfgFile = filepath.Join(dir, "b.yaml")
	initConfig()
	if p, err := config.Resolve("default", config.Overrides{}); err == nil {
		t.Fatalf("missing b.yaml kept a.yaml's endpoint %s", p.Endpoint)
	}
}

func TestConfigureKeepsDottedProfileNames(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if _, stderr, err := runCLI(t, "", "--config", cfg, "--profile", "dev.us", "configure", "set", "endpoint", "https://us.example"); err != nil {
		t.Fatalf("configure set: %v (stderr %q)", err, stderr)
	}
	if _, stderr, err := runCLI(t, "", "--config", cfg, "--profile", "dev.us", "configure", "set", "username", "root@example.com"); err != nil {
		t.Fatalf("configure set: %v (stderr %q)", err, stderr)
	}

	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigFile(cfg)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	if got := config.ListProfiles(); len(got) != 1 || got[0] != "dev.us" {
		data, _ := os.ReadFile(cfg)
		t.Fatalf("profiles %v, want [dev.us]; file:\n%s", got, data)
	}
	p, err := config.Resolve("dev.us", config.Overrides{})
	if err != nil || p.Endpoint != "https://us.example" || p.Username != "root@example.com" {
		t.Fatalf("dev.us after reload: %v %+v", err, p)
	}
}

func TestStructuredOutputKeepsLargeIntegersExact(t *testing.T) {
	saved := outputFormat
	t.Cleanup(func() { outputFormat = saved; output.Stdout = os.Stdout })
	obj := struct {
		DocNum int64   `json:"doc_num"`
		Ratio  float64 `json:"ratio"`
	}{9007199254740993, 1.5}

	for _, format := range []string{"json", "yaml"} {
		var buf bytes.Buffer
		output.Stdout, outputFormat = &buf, format
		if printed, err := printAPIObject(obj); !printed || err != nil {
			t.Fatalf("-o %s: printed=%v err=%v", format, printed, err)
		}
		var got map[string]interface{}
		var err error
		if format == "json" {
			dec := json.NewDecoder(bytes.NewReader(buf.Bytes()))
			dec.UseNumber()
			err = dec.Decode(&got)
		} else {
			err = yaml.Unmarshal(buf.Bytes(), &got)
		}
		if err != nil {
			t.Fatalf("-o %s: %v\n%s", format, err, buf.String())
		}
		if s := strings.TrimSpace(strings.Split(strings.Split(buf.String(), "doc_num")[1], "\n")[0]); !strings.Contains(s, "9007199254740993") || strings.Contains(s, `"9007`) {
			t.Fatalf("-o %s: doc_num printed as %q, want the exact unquoted integer", format, s)
		}
		if format == "yaml" && (got["doc_num"] != 9007199254740993 || got["ratio"] != 1.5) {
			t.Fatalf("-o yaml decoded %#v, want an int and a float", got)
		}
	}
}

func TestDocsPromiseVerbFirstOnlyWhereItExists(t *testing.T) {
	verbFirst := map[string]bool{}
	for _, c := range newListCmd().Commands() {
		verbFirst[c.Name()], verbFirst[strings.TrimSuffix(c.Name(), "s")] = true, true
		for _, a := range c.Aliases {
			verbFirst[a] = true
		}
	}
	var missing []string
	for _, c := range rootCmd.Commands() {
		if sub, _, err := c.Find([]string{"list"}); err == nil && sub != c && !verbFirst[c.Name()] {
			missing = append(missing, c.Name())
		}
	}
	if len(missing) == 0 {
		t.Skip("every resource with a list command has a verb-first form")
	}
	for _, doc := range []string{"README.md", "templates/index.md.tmpl", "skills/openobserve-cli/SKILL.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", doc))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "Every resource command has two") {
			t.Errorf("%s promises a verb-first form for every resource, but %v have none", doc, missing)
		}
	}
}
