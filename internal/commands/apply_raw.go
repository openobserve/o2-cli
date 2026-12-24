package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// rawDoc is a raw API document decoded, with the organization it goes to
type rawDoc struct {
	body map[string]interface{}
	name string
	org  string
}

// openRaw decodes a raw document and resolves its organization; useFileOrg takes the body's org_id into account
func (p *planner) openRaw(doc manifestDoc, nameKey string, useFileOrg bool) (*rawDoc, error) {
	body := map[string]interface{}{}
	if err := json.Unmarshal(doc.raw, &body); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	name, _ := body[nameKey].(string)
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	fileOrg := ""
	if useFileOrg {
		fileOrg, _ = body["org_id"].(string)
	}
	org, err := p.org(fileOrg)
	if err != nil {
		return nil, err
	}
	return &rawDoc{body: body, name: name, org: org}, nil
}

// rawDiffs compares a raw body with the stored object; only fields the file sets, null included, are compared
func rawDiffs(body, stored map[string]interface{}, ignore map[string]bool, secret func([]string) bool) []fieldDiff {
	return compareValues(body, stored, compareRules{partial: everyField, ignore: ignore, secret: secret, nullSet: true})
}

func (p *planner) planTemplateRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", false)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListTemplatesRaw(p.ctx, d.org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "template/" + d.name, create: func(ctx context.Context) error {
		return p.client.CreateTemplateRaw(ctx, d.org, doc.raw)
	}}
	if found := findNamed(list, d.name, false); found != nil {
		plan.exists = true
		plan.diffs = rawDiffs(d.body, found, nil, nil)
		plan.update = func(ctx context.Context) error { return p.client.UpdateTemplateRaw(ctx, d.org, d.name, doc.raw) }
	}
	return plan, nil
}

func (p *planner) planDestinationRaw(doc manifestDoc) (*objectPlan, error) {
	if err := rawHeadersFromError(doc.raw); err != nil {
		return nil, err
	}
	d, err := p.openRaw(doc, "name", true)
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(doc.raw), openobserve.SecretPlaceholder) {
		return nil, fmt.Errorf("the file still holds %s; put the real value in it", openobserve.SecretPlaceholder)
	}
	pipeline := rawField(doc.raw, "destination_type_name") != ""
	list, err := classifiedDestinations(p.ctx, p.client, d.org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "destination/" + d.name, create: func(ctx context.Context) error {
		return p.client.CreateDestinationRawIn(ctx, d.org, pipeline, doc.raw)
	}}
	for _, entry := range list {
		if entry.name() != d.name {
			continue
		}
		secret := func(path []string) bool {
			return len(path) > 0 && (path[0] == "headers" || path[0] == "url" || path[0] == "metadata")
		}
		plan.exists = true
		plan.secrets = specSecrets(secret, d.body, entry.body)
		plan.diffs = rawDiffs(d.body, entry.body, nil, secret)
		plan.update = func(ctx context.Context) error {
			return p.client.UpdateDestinationRaw(ctx, d.org, d.name, pipeline, doc.raw)
		}
	}
	return plan, nil
}

func (p *planner) planFunctionRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", true)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListFunctionsRaw(p.ctx, d.org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "function/" + d.name, create: func(ctx context.Context) error {
		return p.client.CreateFunctionRaw(ctx, d.org, doc.raw)
	}}
	if found := findNamed(list, d.name, false); found != nil {
		plan.exists = true
		plan.diffs = rawDiffs(d.body, found, nil, nil)
		plan.update = func(ctx context.Context) error { return p.client.UpdateFunctionRaw(ctx, d.org, d.name, doc.raw) }
	}
	return plan, nil
}

func (p *planner) planAlertRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", true)
	if err != nil {
		return nil, err
	}
	folderID, _ := d.body["folder_id"].(string)
	plan := &objectPlan{label: "alert/" + d.name, create: func(ctx context.Context) error {
		_, err := p.client.CreateAlertRaw(ctx, d.org, folderID, doc.raw)
		return err
	}}
	existing, err := lookupAlert(p.ctx, p.client, d.org, d.name, "")
	if err != nil || existing == nil {
		return plan, err
	}
	stored, err := p.client.GetAlertRaw(p.ctx, d.org, existing.AlertID)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.diffs = rawDiffs(d.body, stored, alertServerKeys, nil)
	plan.update = func(ctx context.Context) error {
		current, err := p.client.FindAlertFolder(ctx, d.org, existing.AlertID, existing.FolderID)
		if err != nil {
			return err
		}
		if current == "" {
			current = "default"
		}
		// The update endpoint keeps the folder, so the body's folder_id must agree with it.
		body, err := setAlertFolderID(doc.raw, current)
		if err != nil {
			return err
		}
		return p.client.UpdateAlertRaw(ctx, d.org, existing.AlertID, current, body)
	}
	return plan, nil
}

func (p *planner) planPipelineRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", true)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListPipelinesRaw(p.ctx, d.org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "pipeline/" + d.name, create: func(ctx context.Context) error {
		return p.client.CreatePipelineRaw(ctx, d.org, doc.raw)
	}}
	if found := findNamed(list, d.name, true); found != nil {
		id, version := pipelineIDAndVersion(found)
		want := wrapConditionLists(d.body)
		// The server stores pipeline names in lower case, so a name differing only in case is no change.
		want["name"] = found["name"]
		plan.exists = true
		plan.diffs = rawDiffs(want, found, pipelineServerKeys, nil)
		plan.update = func(ctx context.Context) error {
			if id == "" {
				return noPipelineID(d.name)
			}
			return p.client.UpdatePipelineRaw(ctx, d.org, id, version, doc.raw)
		}
	}
	return plan, nil
}

func (p *planner) planDashboardRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "title", false)
	if err != nil {
		return nil, err
	}
	folderRef, _ := d.body["folder_id"].(string)
	folderRef = folderOrDefault(folderRef)
	plan := &objectPlan{label: "dashboard/" + d.name, create: func(ctx context.Context) error {
		folderID, err := requireFolderID(ctx, p.client, d.org, "dashboards", folderRef)
		if err != nil {
			return err
		}
		_, err = p.client.CreateDashboardRaw(ctx, d.org, folderID, doc.raw)
		return err
	}}
	id, _ := d.body["dashboardId"].(string)
	knownFolder := ""
	if id == "" {
		folder, err := findFolder(p.ctx, p.client, d.org, "dashboards", folderRef)
		if err != nil && !isRefused(err) {
			return nil, err
		}
		if folder == nil {
			return plan, nil
		}
		matches, err := p.client.GetDashboardsByTitle(p.ctx, d.org, folder.FolderID, d.name)
		if err != nil {
			return nil, err
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("%d dashboards titled '%s' are in folder '%s'; give the file a dashboardId", len(matches), d.name, folderRef)
		}
		if len(matches) == 0 {
			return plan, nil
		}
		id, knownFolder = matches[0].DashboardID, folder.FolderID
	}
	stored, hash, err := p.client.GetDashboardRaw(p.ctx, d.org, id)
	if err != nil && !isRefused(err) {
		return nil, err
	}
	if stored == nil {
		return plan, nil
	}
	plan.exists = true
	plan.label += " (" + id + ")"
	ignore := map[string]bool{}
	for _, k := range openobserve.DashboardServerKeys() {
		ignore[k] = k != "title" && k != "description"
	}
	plan.diffs = rawDiffs(d.body, stored, ignore, nil)
	plan.update = func(ctx context.Context) error {
		folderID, err := p.client.FindDashboardFolder(ctx, d.org, id, knownFolder)
		if err != nil {
			return err
		}
		return p.client.UpdateDashboardRaw(ctx, d.org, id, folderID, hash, doc.raw)
	}
	return plan, nil
}

// wrapConditionLists returns body with condition nodes' plain condition lists in the {"and": [...]} form the server stores
func wrapConditionLists(body map[string]interface{}) map[string]interface{} {
	nodes, _ := body["nodes"].([]interface{})
	out := make(map[string]interface{}, len(body))
	for k, v := range body {
		out[k] = v
	}
	wrapped := make([]interface{}, len(nodes))
	for i, item := range nodes {
		wrapped[i] = item
		node, _ := item.(map[string]interface{})
		data, _ := node["data"].(map[string]interface{})
		list, isList := data["conditions"].([]interface{})
		if data["node_type"] != "condition" || !isList {
			continue
		}
		nodeCopy, dataCopy := map[string]interface{}{}, map[string]interface{}{}
		for k, v := range node {
			nodeCopy[k] = v
		}
		for k, v := range data {
			dataCopy[k] = v
		}
		dataCopy["conditions"] = map[string]interface{}{"and": list}
		nodeCopy["data"] = dataCopy
		wrapped[i] = nodeCopy
	}
	if nodes != nil {
		out["nodes"] = wrapped
	}
	return out
}
