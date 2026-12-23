package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	"github.com/spf13/cobra"
	"sigs.k8s.io/yaml"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/promrule"
)

const unresolvedStream = "<resolved at apply>"

func newPromRuleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "promrule",
		Short: "Work with Prometheus alerting rules and PrometheusRuleBindings",
	}
	cmd.AddCommand(newPromRuleRenderCmd())
	return cmd
}

func newPromRuleRenderCmd() *cobra.Command {
	var file, bindingFile string
	cmd := &cobra.Command{
		Use:   "render",
		Short: "Print the OpenObserve alert payloads a PrometheusRuleBinding would apply",
		Long: `Translate PrometheusRule objects (or a plain Prometheus rules file) exactly as the
operator's PrometheusRuleBinding controller does, and print one JSON payload per
alerting rule, followed by every translation warning. Nothing is sent to OpenObserve.

The JSON has one entry per alerting rule (rule, group, alert, key, folder,
payload, warnings), plus failures, group-level warnings and
recording_rules_skipped. The stream shows as "<resolved at apply>" because it
depends on the streams in the target organization.`,
		Example: `  o2 promrule render -f rules.yaml --binding binding.yaml
  o2 promrule render -f rules.yaml`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPromRuleRender(file, bindingFile)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "PrometheusRule YAML (multi-document) or a Prometheus rules file")
	cmd.Flags().StringVar(&bindingFile, "binding", "", "PrometheusRuleBinding YAML supplying destinations, folder and defaults")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

type renderedAlert struct {
	Rule     string                `json:"rule"`
	Group    string                `json:"group"`
	Alert    string                `json:"alert"`
	Key      string                `json:"key"`
	Folder   string                `json:"folder"`
	Payload  promrule.AlertPayload `json:"payload"`
	Warnings []string              `json:"warnings,omitempty"`
}

type renderOutput struct {
	Alerts         []renderedAlert `json:"alerts"`
	Failures       []string        `json:"failures,omitempty"`
	Warnings       []string        `json:"warnings,omitempty"`
	RecordingRules int             `json:"recording_rules_skipped"`
}

func runPromRuleRender(file, bindingFile string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	spec := o2types.PrometheusRuleBindingSpec{}
	if bindingFile != "" {
		if spec, err = loadBindingSpec(bindingFile); err != nil {
			return err
		}
	}
	opts, err := promrule.OptionsFromBinding(&spec)
	if err != nil {
		return err
	}
	docs, order, err := promrule.ParseRuleDocuments(data, promrule.Source{Name: file})
	if err != nil {
		return err
	}
	folder := spec.Folder
	if folder == "" {
		folder = "default"
	}
	out := renderOutput{Alerts: []renderedAlert{}}
	for _, src := range order {
		res := promrule.Translate(src, docs[src], opts)
		out.RecordingRules += res.RecordingRules
		for _, f := range res.Failures {
			out.Failures = append(out.Failures, f.String())
		}
		for _, d := range res.Alerts {
			d.Payload.StreamName = unresolvedStream
			out.Alerts = append(out.Alerts, renderedAlert{
				Rule:     src.String(),
				Group:    d.Group,
				Alert:    d.Alert,
				Key:      d.Key,
				Folder:   folder,
				Payload:  d.Payload,
				Warnings: warningsFor(res.Warnings, d.Key),
			})
		}
		for _, w := range res.Warnings {
			if w.Key == "" {
				out.Warnings = append(out.Warnings, w.String())
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func loadBindingSpec(path string) (o2types.PrometheusRuleBindingSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return o2types.PrometheusRuleBindingSpec{}, fmt.Errorf("read %s: %w", path, err)
	}
	var b o2types.PrometheusRuleBinding
	if err := yaml.UnmarshalStrict(data, &b); err != nil {
		return o2types.PrometheusRuleBindingSpec{}, fmt.Errorf("parse %w", yamlStrictFileError(path, data, err, reflect.TypeOf(b)))
	}
	return b.Spec, nil
}

func warningsFor(issues []promrule.Issue, key string) []string {
	var out []string
	for _, i := range issues {
		if i.Key == key {
			out = append(out, i.Message)
		}
	}
	return out
}
