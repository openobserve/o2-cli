package commands

import (
	"context"
	"encoding/json"
	"fmt"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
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
	update, _ := openobserve.StreamSettingsDelta(&spec, &current.Settings)
	plan.exists = true
	plan.update = func(ctx context.Context) error {
		return p.client.UpdateStreamSettings(ctx, org, spec.StreamType, current.Name, update)
	}
	if plan.diffs, err = o2plan.Stream(spec, *current); err != nil {
		return nil, err
	}
	return plan, nil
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
	diffs, err := o2plan.SavedView(spec, *stored)
	if err != nil {
		return nil, err
	}
	plan.exists, plan.diffs = true, diffs
	plan.label += " (" + found.ViewID + ")"
	plan.update = func(ctx context.Context) error {
		_, err := p.client.SaveSavedView(ctx, org, found.ViewID, spec.ViewType, spec.Name, data)
		return err
	}
	return plan, nil
}
