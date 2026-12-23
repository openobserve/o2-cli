package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

// The organization-wide kinds change what everyone in the organization sees, so they are exported only when named and applied only with --yes.
var (
	_ = registerCRDKind(crdKind{kind: "OrgSettings", name: "org-settings", plural: "org-settings", order: 110, orgWide: true,
		collect: (*exporter).orgSettings, plan: (*planner).planOrgSettings})
	_ = registerCRDKind(crdKind{kind: "AlertCalibrationConfig", name: "alert-calibration-config", plural: "alert-calibration-configs", order: 580,
		orgWide: true, collect: (*exporter).alertCalibration, plan: (*planner).planAlertCalibration})
	_ = registerCRDKind(crdKind{kind: "OncallRoutingConfig", name: "oncall-routing-config", plural: "oncall-routing-configs", order: 590,
		orgWide: true, collect: (*exporter).oncallRouting, plan: (*planner).planOncallRouting})
	_ = registerCRDKind(crdKind{kind: "FleetSettings", name: "fleet-settings", plural: "fleet-settings", order: 1400, orgWide: true,
		collect: (*exporter).fleetSettings, plan: (*planner).planFleetSettings})
	_ = registerCRDKind(crdKind{kind: "FleetConfig", name: "fleet-config", plural: "fleet-configs", order: 1410, orgWide: true,
		collect: (*exporter).fleetConfigs, plan: (*planner).planFleetConfig})
	_ = registerCRDKind(crdKind{kind: "Fleet", name: "fleet", plural: "fleets", order: 1420, orgWide: true,
		collect: (*exporter).fleets, plan: (*planner).planFleet})
)

// orgObserve is the management policy under which apply only compares a singleton
const orgObserve = "Observe"

// orgEnforce is the management policy under which apply writes a singleton, and the default when none is given
const orgEnforce = "Enforce"

// singletonIgnore are the spec fields that say how a singleton is managed, not what it holds
var singletonIgnore = map[string]bool{"configRef": true, "org": true, "managementPolicy": true, "resetOnDelete": true}

// orgSettings exports the organization's settings as one OrgSettings; --name-prefix does not apply to a singleton
func (e *exporter) orgSettings() ([]exportedObject, error) {
	got, err := e.client.GetOrgSettings(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	spec, notes := openobserve.OrgSettingsSpecFromServer(*got)
	spec.ConfigRef = e.configRef()
	return []exportedObject{{kind: kindOf("org-settings"), name: "org-settings-" + e.org, spec: spec, notes: notes}}, nil
}

func (e *exporter) alertCalibration() ([]exportedObject, error) {
	got, err := e.client.GetAlertCalibrationConfig(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("alert calibration configs", err)
	}
	spec, notes := openobserve.AlertCalibrationSpecFromServer(*got)
	spec.ConfigRef = e.configRef()
	return []exportedObject{{kind: kindOf("alert-calibration-config"), name: "alert-calibration-" + e.org, spec: spec, notes: notes}}, nil
}

// oncallRouting exports the routing config when a default team is set, naming the team by teamRef when it is exported too
func (e *exporter) oncallRouting() ([]exportedObject, error) {
	got, err := e.client.GetOncallRoutingConfig(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("on-call routing configs", err)
	}
	ref := ""
	if got.DefaultTeamName != nil && e.exporting("oncall-team") && e.keep(*got.DefaultTeamName) {
		ref = e.resourceName("oncall-team", *got.DefaultTeamName)
	}
	spec, notes, ok := openobserve.OncallRoutingSpecFromServer(*got, ref)
	if !ok {
		output.PrintInfo("skipping the on-call routing config: the organization has no default team")
		return nil, nil
	}
	spec.ConfigRef = e.configRef()
	return []exportedObject{{kind: kindOf("oncall-routing-config"), name: "oncall-routing-" + e.org, spec: spec, notes: notes}}, nil
}

func (e *exporter) fleetSettings() ([]exportedObject, error) {
	got, err := e.client.GetFleetOrgSettings(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("fleet settings", err)
	}
	spec, notes := openobserve.FleetSettingsSpecFromServer(*got)
	spec.ConfigRef = e.configRef()
	return []exportedObject{{kind: kindOf("fleet-settings"), name: "fleet-settings-" + e.org, spec: spec, notes: notes}}, nil
}

// fleetConfigs exports each configuration with the YAML of its latest version, or of its draft; --name-prefix filters by ID
func (e *exporter) fleetConfigs() ([]exportedObject, error) {
	list, err := e.client.ListFleetConfigs(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("fleet configurations", err)
	}
	var out []exportedObject
	for _, c := range list {
		if !e.keep(c.ID) {
			continue
		}
		d, err := e.client.GetFleetConfigDetail(e.ctx, e.org, c.ID)
		if err != nil || d == nil {
			return nil, fmt.Errorf("reading fleet configuration '%s': %w", c.ID, errors.Join(err, errGone(d == nil)))
		}
		text, err := fleetConfigYAML(e.ctx, e.client, e.org, d)
		if err != nil {
			return nil, fmt.Errorf("reading fleet configuration '%s': %w", c.ID, err)
		}
		spec, notes, err := openobserve.FleetConfigSpecFromServer(*d, text)
		if err != nil {
			if err = e.skip("fleet configuration", c.ID, err); err != nil {
				return nil, err
			}
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("fleet-config"), name: c.ID, key: c.ID, spec: spec, notes: notes})
	}
	return out, nil
}

// fleets exports each fleet, naming its configuration by fleetConfigRef when that configuration is exported too
func (e *exporter) fleets() ([]exportedObject, error) {
	list, err := e.client.ListFleets(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("fleets", err)
	}
	var out []exportedObject
	for _, f := range list {
		if !e.keep(f.Name) {
			continue
		}
		ref := ""
		if d := f.Desired(); d != nil && e.exporting("fleet-config") && e.keep(d.Config) {
			ref = e.resourceName("fleet-config", d.Config)
		}
		spec, notes := openobserve.FleetSpecFromServer(f, ref)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("fleet"), name: f.Name, spec: spec, notes: notes})
	}
	return out, nil
}

func (p *planner) planOrgSettings(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveOrgSettings
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkPolicy(spec.ManagementPolicy); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	got, err := p.client.GetOrgSettings(p.ctx, org)
	if err != nil {
		return nil, err
	}
	server, _ := openobserve.OrgSettingsSpecFromServer(*got)
	// Settings the file leaves out are kept by the server, so only the ones it sets are compared.
	diffs, err := compareSpecs(spec, server, compareRules{ignore: singletonIgnore, partial: func(path []string) bool { return len(path) == 1 }})
	if err != nil {
		return nil, err
	}
	body := openobserve.OrgSettingsFromSpec(&spec)
	return singletonPlan("org-settings/"+org, spec.ManagementPolicy, diffs, func(ctx context.Context) error {
		if len(openobserve.OrgSettingsFields(body)) == 0 {
			return nil
		}
		return p.client.UpdateOrgSettings(ctx, org, body)
	}), nil
}

func (p *planner) planAlertCalibration(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveAlertCalibrationConfig
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkPolicy(spec.ManagementPolicy); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	got, err := p.client.GetAlertCalibrationConfig(p.ctx, org)
	if err != nil {
		return nil, err
	}
	want := openobserve.AlertCalibrationFromSpec(&spec)
	diffs, err := compareSpecs(want, *got, compareRules{})
	if err != nil {
		return nil, err
	}
	return singletonPlan("alert-calibration-config/"+org, spec.ManagementPolicy, diffs, func(ctx context.Context) error {
		return p.client.PutAlertCalibrationConfig(ctx, org, want)
	}), nil
}

func (p *planner) planOncallRouting(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveOncallRoutingConfig
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkPolicy(spec.ManagementPolicy); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	teamID, err := p.routingTeamID(org, &spec)
	if err != nil {
		return nil, err
	}
	got, err := p.client.GetOncallRoutingConfig(p.ctx, org)
	if err != nil {
		return nil, err
	}
	have := ""
	if got.DefaultTeamID != nil {
		have = *got.DefaultTeamID
	}
	diffs := compareValues(map[string]interface{}{"defaultTeamId": teamID}, map[string]interface{}{"defaultTeamId": have}, compareRules{})
	return singletonPlan("oncall-routing-config/"+org, spec.ManagementPolicy, diffs, func(ctx context.Context) error {
		return p.client.SetOncallRoutingConfig(ctx, org, &teamID)
	}), nil
}

// routingTeamID resolves the default team: an OncallTeam document of the files by teamRef, the ID itself, or a name from the team list
func (p *planner) routingTeamID(org string, spec *o2types.OpenObserveOncallRoutingConfigSpec) (string, error) {
	name := spec.DefaultTeamName
	switch {
	case spec.DefaultTeamRef != "":
		var team o2types.OpenObserveOncallTeam
		ok, err := p.refs.namedDoc("oncall-team", spec.DefaultTeamRef, &team)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("defaultTeamRef %q names no OncallTeam resource in the files; give defaultTeamName instead", spec.DefaultTeamRef)
		}
		name = team.Spec.Name
	case spec.DefaultTeamID != "":
		return spec.DefaultTeamID, nil
	case name == "":
		return "", errors.New("give one of defaultTeamRef, defaultTeamId and defaultTeamName")
	}
	team, err := p.client.FindOncallTeam(p.ctx, org, name)
	if err != nil {
		return "", err
	}
	if team == nil {
		return "", fmt.Errorf("on-call team '%s' is not on the server", name)
	}
	return team.ID, nil
}

func (p *planner) planFleetSettings(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveFleetSettings
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkPolicy(spec.ManagementPolicy); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	got, err := p.client.GetFleetOrgSettings(p.ctx, org)
	if err != nil {
		return nil, err
	}
	body := openobserve.FleetOrgSettingsFromSpec(&spec)
	// Null is the built-in default, which the server stores, so both sides are compared with the defaults filled in.
	want, have := body, *got
	want.FleetDefaults, have.FleetDefaults = openobserve.FleetSettingsWithDefaults(want.FleetDefaults), openobserve.FleetSettingsWithDefaults(have.FleetDefaults)
	sort.Strings(want.RestrictedComponents)
	have.RestrictedComponents = append([]string{}, have.RestrictedComponents...)
	sort.Strings(have.RestrictedComponents)
	diffs, err := compareSpecs(want, have, compareRules{})
	if err != nil {
		return nil, err
	}
	return singletonPlan("fleet-settings/"+org, spec.ManagementPolicy, diffs, func(ctx context.Context) error {
		return p.client.PutFleetOrgSettings(ctx, org, body)
	}), nil
}

// checkPolicy refuses a managementPolicy the CRD does not allow, as an unknown spelling must never enable writes
func checkPolicy(policy string) error {
	switch policy {
	case "", orgEnforce, orgObserve:
		return nil
	}
	return fmt.Errorf("managementPolicy %q is not allowed; use %s or %s (the default is %s)", policy, orgEnforce, orgObserve, orgEnforce)
}

// singletonPlan is the plan of an object every organization has, which apply updates only when its policy is Enforce or empty
func singletonPlan(label, policy string, diffs []fieldDiff, write func(ctx context.Context) error) *objectPlan {
	plan := &objectPlan{label: label, prefix: "spec", exists: true, diffs: diffs, update: write}
	switch policy {
	case "", orgEnforce:
	case orgObserve:
		plan.update = func(context.Context) error {
			return fmt.Errorf("managementPolicy is Observe, so apply only compares; set it to Enforce to write the %s",
				plural(len(diffs), "difference"))
		}
	default:
		plan.update = func(context.Context) error { return checkPolicy(policy) }
	}
	return plan
}

func (p *planner) planFleetConfig(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveFleetConfig
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	id := obj.EffectiveConfigID()
	if id == "" || spec.YAML == "" {
		return nil, errors.New("the fleet-config needs configId (or metadata.name) and yaml")
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	validate := func(ctx context.Context) error {
		issues, err := p.client.ValidateFleetConfig(ctx, org, spec.YAML)
		if err != nil {
			return err
		}
		if errs := issues.Errors(); len(errs) > 0 {
			return fmt.Errorf("OpenObserve refuses the yaml, so nothing was saved: %s", refusedIssues(errs))
		}
		return nil
	}
	publish := func(ctx context.Context) error {
		if err := validate(ctx); err != nil {
			return err
		}
		_, err := p.client.PublishFleetConfigVersion(ctx, org, id, spec.YAML, spec.Message)
		return err
	}
	plan := &objectPlan{label: "fleet-config/" + id, prefix: "spec", create: func(ctx context.Context) error {
		if err := validate(ctx); err != nil {
			return err
		}
		if err := p.client.CreateFleetConfig(ctx, org, id, spec.Description, spec.YAML); err != nil {
			return err
		}
		_, err := p.client.PublishFleetConfigVersion(ctx, org, id, spec.YAML, spec.Message)
		return err
	}, secrets: collectorYAMLSecrets(spec.YAML)}
	current, err := p.client.GetFleetConfigDetail(p.ctx, org, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		if openobserve.FleetConfigYAMLHasPlaceholder(spec.YAML) {
			return nil, fmt.Errorf("spec.yaml holds %s and the configuration does not exist yet; put the real credentials in it", openobserve.SecretPlaceholder)
		}
		return plan, nil
	}
	plan.exists = true
	if spec.Description != current.Description {
		output.PrintWarning(fmt.Sprintf("%s: a configuration's description is fixed at creation, so spec.description is not applied", doc.source))
	}
	text, err := fleetConfigYAML(p.ctx, p.client, org, current)
	if err != nil {
		return nil, err
	}
	// Placeholders of an export stand for the server's credentials, so they are filled in from the current version first.
	want, err := openobserve.FleetConfigYAMLRestore(spec.YAML, text)
	if err != nil {
		return nil, err
	}
	plan.secrets = append(collectorYAMLSecrets(want), collectorYAMLSecrets(text)...)
	// A configuration that was never published differs from its file, so apply publishes it.
	if current.LatestVersion == 0 {
		text = ""
	}
	plan.diffs = collectorYAMLDiffs(want, text)
	spec.YAML = want
	plan.update = publish
	return plan, nil
}

// collectorYAMLDiffs compares collector YAML by content, hiding credential values; YAML that does not parse is compared, hidden, as text
func collectorYAMLDiffs(file, server string) []fieldDiff {
	f, ferr := yamlValue(file)
	s, serr := yamlValue(server)
	if ferr != nil || serr != nil {
		return compareValues(map[string]interface{}{"yaml": file}, map[string]interface{}{"yaml": server},
			compareRules{secret: func([]string) bool { return true }})
	}
	rf, fok := redactedYAML(file)
	rs, sok := redactedYAML(server)
	rules := compareRules{secret: openobserve.FleetConfigSecretPath}
	if !fok || !sok {
		rules.secret = func([]string) bool { return true }
	}
	rules.redacted = &redactedPair{file: map[string]interface{}{"yaml": rf}, server: map[string]interface{}{"yaml": rs}}
	return compareValues(map[string]interface{}{"yaml": f}, map[string]interface{}{"yaml": s}, rules)
}

// collectorYAMLSecrets lists the credentials of collector YAML, for removal from error messages
func collectorYAMLSecrets(text string) []string {
	v, err := yamlValue(text)
	if err != nil {
		return nil
	}
	redacted, _ := redactedYAML(text)
	return secretStrings(v, redacted, openobserve.FleetConfigSecretPath)
}

// redactedYAML is collector YAML parsed after the export's redaction; ok is false when the redaction cannot read it
func redactedYAML(text string) (interface{}, bool) {
	if strings.TrimSpace(text) == "" {
		return nil, true
	}
	out, _, err := openobserve.FleetConfigYAMLRedact(text)
	if err != nil {
		return nil, false
	}
	v, err := yamlValue(out)
	return v, err == nil
}

// yamlValue is YAML as JSON values; a stream of several documents is the list of them, so no later document goes uncompared.
func yamlValue(text string) (interface{}, error) {
	var docs []interface{}
	limits := yamlLimits{source: "the collector YAML", bytes: maxManifestBytes, budget: newYAMLBudget()}
	err := decodeYAMLDocuments([]byte(text), limits, func(d yamlDocument) error {
		doc, err := yaml.Marshal(d.node)
		if err != nil {
			return fmt.Errorf("document %d: %w", d.number, yamlValueFreeError(err))
		}
		raw, err := k8syaml.YAMLToJSON(doc)
		if err != nil {
			return fmt.Errorf("document %d: %w", d.number, yamlValueFreeError(err))
		}
		var v interface{}
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("document %d: %w", d.number, jsonValueFreeError(err))
		}
		docs = append(docs, v)
		return nil
	})
	if err != nil {
		return nil, err
	}
	switch len(docs) {
	case 0:
		return nil, nil
	case 1:
		return docs[0], nil
	}
	return docs, nil
}

func (p *planner) planFleet(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveFleet
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	configID, err := p.fleetConfigID(&spec)
	if err != nil {
		return nil, err
	}
	settings := openobserve.FleetSettingsFromValues(spec.Settings)
	plan := &objectPlan{label: "fleet/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		id, err := p.client.CreateFleet(ctx, org, spec.Name)
		if err != nil {
			return err
		}
		if spec.Settings != nil {
			if err := p.client.PutFleetSettings(ctx, org, id, settings); err != nil {
				return err
			}
		}
		return p.setFleetDesired(ctx, org, id, configID, spec.ConfigVersion, nil)
	}}
	current, err := p.client.FindFleet(p.ctx, org, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	file := map[string]interface{}{"settings": settings}
	server := map[string]interface{}{"settings": current.Settings}
	if configID != "" {
		server["desired"] = current.Desired()
		file["desired"] = map[string]interface{}{"config": configID, "version": "latest, once published"}
		// A configuration applied in the same run may not be published yet; the write resolves its version again.
		if version, err := p.fleetConfigVersion(p.ctx, org, configID, spec.ConfigVersion); err == nil {
			file["desired"] = openobserve.FleetVersion{Config: configID, Version: version}
		}
	}
	fg, err := toGeneric(file)
	if err != nil {
		return nil, err
	}
	sg, err := toGeneric(server)
	if err != nil {
		return nil, err
	}
	plan.diffs = compareValues(fg, sg, compareRules{})
	plan.update = func(ctx context.Context) error {
		if err := p.client.PutFleetSettings(ctx, org, current.ID, settings); err != nil {
			return err
		}
		return p.setFleetDesired(ctx, org, current.ID, configID, spec.ConfigVersion, current.Desired())
	}
	return plan, nil
}

// fleetConfigID is the configuration a fleet runs: a FleetConfig document of the files by fleetConfigRef, or configId
func (p *planner) fleetConfigID(spec *o2types.OpenObserveFleetSpec) (string, error) {
	if spec.FleetConfigRef == "" {
		return spec.ConfigID, nil
	}
	var fc o2types.OpenObserveFleetConfig
	ok, err := p.refs.namedDoc("fleet-config", spec.FleetConfigRef, &fc)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("fleetConfigRef %q names no FleetConfig resource in the files; give configId instead", spec.FleetConfigRef)
	}
	return fc.EffectiveConfigID(), nil
}

// fleetConfigVersion is the pinned version, or the configuration's latest published one
func (p *planner) fleetConfigVersion(ctx context.Context, org, configID string, pinned *int64) (int64, error) {
	if pinned != nil {
		return *pinned, nil
	}
	cfg, err := p.client.GetFleetConfig(ctx, org, configID)
	if err != nil {
		return 0, err
	}
	if cfg == nil || cfg.LatestVersion == 0 {
		return 0, fmt.Errorf("fleet configuration '%s' does not exist or has no published version", configID)
	}
	return cfg.LatestVersion, nil
}

// setFleetDesired points the fleet at the configuration version unless it already runs it
func (p *planner) setFleetDesired(ctx context.Context, org, fleetID, configID string, pinned *int64, running *openobserve.FleetVersion) error {
	if configID == "" {
		return nil
	}
	version, err := p.fleetConfigVersion(ctx, org, configID, pinned)
	if err != nil {
		return err
	}
	want := openobserve.FleetVersion{Config: configID, Version: version}
	if running != nil && *running == want {
		return nil
	}
	return p.client.SetFleetDesired(ctx, org, fleetID, want)
}

// errGone is the error of an object a list named but a read no longer finds
func errGone(gone bool) error {
	if gone {
		return errors.New("it no longer exists")
	}
	return nil
}
