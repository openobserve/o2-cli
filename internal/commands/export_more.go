package commands

import (
	"fmt"
	"strings"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// streams exports the settings of every logs, metrics and traces stream, or of the stream of streamType named only
func (e *exporter) streams(only, streamType string) ([]exportedObject, error) {
	var details []openobserve.StreamDetails
	if only != "" {
		d, err := e.client.GetStreamDetails(e.ctx, e.org, streamType, only)
		if err != nil || d == nil {
			return nil, err
		}
		details = append(details, *d)
	} else {
		// The list carries every stream's settings, so the export needs no request per stream.
		for _, t := range listedStreamTypes {
			list, err := e.client.ListStreamDetails(e.ctx, e.org, t)
			if err != nil {
				return nil, fmt.Errorf("listing %s streams: %w", t, err)
			}
			for _, item := range list {
				if e.keep(item.Name) {
					details = append(details, item.StreamDetails)
				}
			}
		}
	}
	var out []exportedObject
	for _, d := range details {
		spec := openobserve.StreamSpecFromServer(d)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("stream"), name: d.StreamType + "-" + d.Name, spec: spec})
	}
	return out, nil
}

// savedViews exports every saved view, or the one whose ID or name (of viewType, when set) is only
func (e *exporter) savedViews(only, viewType string) ([]exportedObject, error) {
	list, err := e.client.ListSavedViews(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, v := range list {
		if only != "" && v.ViewID != only && (!strings.EqualFold(v.ViewName, only) || (viewType != "" && v.Type() != viewType)) {
			continue
		}
		if !e.keep(v.ViewName) {
			continue
		}
		// The list leaves out each view's data.
		stored, err := e.client.GetSavedView(e.ctx, e.org, v.ViewID)
		if err != nil {
			return nil, fmt.Errorf("reading saved view '%s': %w", v.ViewName, err)
		}
		if stored == nil {
			continue
		}
		spec, err := openobserve.SavedViewSpecFromServer(*stored)
		if err != nil {
			return nil, err
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("saved-view"), name: spec.Name, spec: spec})
	}
	return out, nil
}
