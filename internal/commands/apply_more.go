package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// planStream compares a Stream CRD with the stream's settings; a setting the file leaves out keeps its value
func (p *planner) planStream(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveStream
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	if spec.StreamType == "" {
		spec.StreamType = "logs"
	}
	if err := checkStreamType(spec.StreamType); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: fmt.Sprintf("stream/%s (%s)", spec.Name, spec.StreamType), prefix: "spec", create: func(ctx context.Context) error {
		if err := checkStreamName(spec.Name); err != nil {
			return err
		}
		_, err := createStream(ctx, p.client, org, &spec)
		return err
	}}
	current, err := p.client.GetStreamDetails(p.ctx, org, spec.StreamType, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	// The operator's delta decides what an update changes, so diff and apply agree with the operator.
	update, changed := openobserve.StreamSettingsDelta(&spec, &current.Settings)
	plan.exists = true
	plan.update = func(ctx context.Context) error {
		return p.client.UpdateStreamSettings(ctx, org, spec.StreamType, current.Name, update)
	}
	file, err := toGeneric(spec)
	if err != nil {
		return nil, err
	}
	server, err := toGeneric(openobserve.StreamSpecFromServer(*current))
	if err != nil {
		return nil, err
	}
	for _, field := range changed {
		have := server[field]
		if have == nil {
			have = zeroLike(file[field])
		}
		plan.diffs = append(plan.diffs, fieldDiff{path: []string{field}, server: have, file: file[field]})
	}
	return plan, nil
}

// zeroLike is the empty value of v's JSON type, shown for a setting the server leaves at zero
func zeroLike(v interface{}) interface{} {
	switch v.(type) {
	case []interface{}:
		return []interface{}{}
	case float64:
		return 0
	case bool:
		return false
	}
	return nil
}

// planSavedView matches a SavedView CRD by name and type, as the server keeps names unique ignoring case
func (p *planner) planSavedView(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveSavedView
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	if spec.ViewType == "" {
		spec.ViewType = "logs"
	}
	if len(spec.Data.Raw) == 0 {
		return nil, fmt.Errorf("the saved view has no data")
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	data := json.RawMessage(spec.Data.Raw)
	plan := &objectPlan{label: "saved-view/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		_, err := p.client.SaveSavedView(ctx, org, "", spec.ViewType, spec.Name, data)
		return err
	}}
	found, err := p.client.FindSavedView(p.ctx, org, spec.ViewType, spec.Name)
	if err != nil || found == nil {
		return plan, err
	}
	stored, err := p.client.GetSavedView(p.ctx, org, found.ViewID)
	if err != nil || stored == nil {
		return plan, err
	}
	server, err := openobserve.SavedViewSpecFromServer(*stored)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + found.ViewID + ")"
	plan.update = func(ctx context.Context) error {
		_, err := p.client.SaveSavedView(ctx, org, found.ViewID, spec.ViewType, spec.Name, data)
		return err
	}
	plan.diffs, err = compareSpecs(savedViewComparable(spec), savedViewComparable(server), compareRules{})
	return plan, err
}

// savedViewComparable is a view's name, type and data as plain JSON
func savedViewComparable(spec o2types.OpenObserveSavedViewSpec) map[string]interface{} {
	var data interface{}
	_ = json.Unmarshal(spec.Data.Raw, &data)
	return map[string]interface{}{"name": spec.Name, "viewType": strings.ToLower(spec.ViewType), "data": data}
}
