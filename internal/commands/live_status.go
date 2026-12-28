package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// sloLiveKey holds the figures slo list and get add to an SLO's JSON; raw SLO files drop it, so the output can be applied again
const sloLiveKey = "live_status"

// alertLive is what the alert list reports about one alert's last run, for the STATE and LAST_TRIGGERED columns
type alertLive struct {
	state         string
	lastTriggered string
}

// sloLive is an SLO's measurement as the ATTAINMENT and BUDGET_LEFT columns show it; nil figures were not measured
type sloLive struct {
	attainment *float64
	budgetLeft *float64
}

// liveAlertStates reads every alert's live fields with one list call; a failed read leaves the columns at -
func liveAlertStates(ctx context.Context, client *openobserve.Client, org string) (map[string]alertLive, error) {
	list, err := client.ListAlertLiveStates(ctx, org)
	if err != nil {
		return nil, liveReadError(err)
	}
	out := make(map[string]alertLive, len(list.List))
	for i := range list.List {
		item := &list.List[i]
		live := alertLive{lastTriggered: microsRFC3339(item.LastTriggeredAt)}
		if !list.StatusUnavailable {
			live.state = alertState(item)
		}
		out[item.AlertID] = live
	}
	return out, nil
}

// alertState maps an alert's live fields to the operator's status.state, "" when it has not run or the server does not say
func alertState(item *openobserve.AlertLiveState) string {
	switch {
	case item.Enabled != nil && !*item.Enabled:
		return o2types.AlertStateDisabled
	case item.Muted():
		return o2types.AlertStateSilenced
	case item.LastOutcome == "firing":
		return o2types.AlertStateFiring
	case item.LastOutcome == "error" || item.LastOutcome == "notify_failed":
		return o2types.AlertStateError
	case item.LastOutcome == "normal" || item.LastOutcome == "succeeded":
		return o2types.AlertStateOK
	}
	return ""
}

// liveSLOStates reads every SLO's measurement with one list call; a failed read leaves the columns at -
func liveSLOStates(ctx context.Context, client *openobserve.Client, org string) (map[string]sloLive, error) {
	list, err := client.ListSLOLiveStates(ctx, org)
	if err != nil {
		return nil, liveReadError(err)
	}
	out := make(map[string]sloLive, len(list))
	for _, item := range list {
		m := item.Status
		// The server's figures then describe a fraction of the window, so none is shown, as the operator does.
		if m == nil || m.NoData || m.SLI == nil || m.ErrorBudgetRemaining == nil || !finite(*m.SLI) || !finite(*m.ErrorBudgetRemaining) {
			out[item.ID] = sloLive{}
			continue
		}
		out[item.ID] = sloLive{attainment: m.SLI, budgetLeft: m.ErrorBudgetRemaining}
	}
	return out, nil
}

// liveReadError keeps a read that must stop the command, such as a reply holding credentials; any other failure only blanks the columns
func liveReadError(err error) error {
	if errors.Is(err, errRepeatedCredentials) {
		return err
	}
	return nil
}

// microsRFC3339 shows a server time in Unix microseconds as RFC 3339 UTC, cut to the second; "" for none
func microsRFC3339(us *int64) string {
	if us == nil || *us <= 0 {
		return ""
	}
	return microsText(*us)
}

// percentText shows a figure in percent rounded to three decimals, as the operator's status does; - for none
func percentText(v *float64) string {
	if v == nil {
		return "-"
	}
	out := strconv.FormatFloat(math.Round(*v*1000)/1000, 'f', -1, 64)
	if out == "-0" {
		out = "0"
	}
	return out + "%"
}

// streamCompressedText is a stream's stored size in MB, - when the server listed it without statistics
func streamCompressedText(stats openobserve.StreamStats) string {
	if !stats.Reported {
		return "-"
	}
	return fmt.Sprintf("%.2f", stats.CompressedSize)
}

// streamLastData is the newest persisted record time of a stream as RFC 3339 UTC, "" when it holds no data
func streamLastData(stats openobserve.StreamStats) string {
	if !stats.Reported || stats.DocNum <= 0 {
		return ""
	}
	return microsRFC3339(&stats.DocTimeMax)
}

// withFields is v's JSON object with extra keys added, numbers kept exact; keys with a nil value are left out
func withFields(v interface{}, extra map[string]interface{}) (map[string]interface{}, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out map[string]interface{}
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]interface{}{}
	}
	for k, x := range extra {
		if x != nil {
			out[k] = x
		}
	}
	return out, nil
}

// withoutJSONField is raw without key at the top of its JSON object, numbers kept exact; raw itself when it is no object or lacks key
func withoutJSONField(raw []byte, key string) []byte {
	var body map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || body == nil {
		return raw
	}
	if _, ok := body[key]; !ok {
		return raw
	}
	delete(body, key)
	out, err := json.Marshal(body)
	if err != nil {
		return raw
	}
	return out
}

// optionalText is s for a JSON field, nil for "" so the key is left out
func optionalText(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// dash is a table cell for a value the server may not report
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
