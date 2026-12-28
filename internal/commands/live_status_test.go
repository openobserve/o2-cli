package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// liveMicros is 2023-11-14T22:13:20.123456Z in Unix microseconds
const liveMicros int64 = 1_700_000_000_123_456

func TestAlertStateMapsLikeTheOperator(t *testing.T) {
	no, yes := false, true
	cases := []struct {
		name string
		item openobserve.AlertLiveState
		want string
	}{
		{"firing", openobserve.AlertLiveState{LastOutcome: "firing"}, "firing"},
		{"normal", openobserve.AlertLiveState{LastOutcome: "normal"}, "ok"},
		{"succeeded", openobserve.AlertLiveState{LastOutcome: "succeeded"}, "ok"},
		{"error", openobserve.AlertLiveState{LastOutcome: "error"}, "error"},
		{"notify failed", openobserve.AlertLiveState{LastOutcome: "notify_failed"}, "error"},
		{"disabled wins over firing", openobserve.AlertLiveState{Enabled: &no, LastOutcome: "firing"}, "disabled"},
		{"silenced wins over firing", openobserve.AlertLiveState{Enabled: &yes, LastOutcome: "firing", ActiveDowntime: json.RawMessage(`{"id":"d1"}`)}, "silenced"},
		{"null downtime is not silenced", openobserve.AlertLiveState{LastOutcome: "normal", ActiveDowntime: json.RawMessage(`null`)}, "ok"},
		{"enabled unknown is not disabled", openobserve.AlertLiveState{LastOutcome: "firing"}, "firing"},
		{"not evaluated", openobserve.AlertLiveState{}, ""},
		{"older server without outcomes", openobserve.AlertLiveState{LastTriggeredAt: ptrInt(liveMicros)}, ""},
		{"unknown outcome", openobserve.AlertLiveState{LastOutcome: "pending"}, ""},
	}
	for _, tc := range cases {
		if got := alertState(&tc.item); got != tc.want {
			t.Errorf("%s: want %q, got %q", tc.name, tc.want, got)
		}
	}
}

func TestMicrosRFC3339(t *testing.T) {
	zero, negative := int64(0), int64(-5)
	for _, tc := range []struct {
		in   *int64
		want string
	}{{ptrInt(liveMicros), "2023-11-14T22:13:20Z"}, {nil, ""}, {&zero, ""}, {&negative, ""}} {
		if got := microsRFC3339(tc.in); got != tc.want {
			t.Errorf("%v: want %q, got %q", tc.in, tc.want, got)
		}
	}
}

// liveAlertRoutes serves the alerts a1 (firing), a2 (normal, never triggered) and a3 (not run yet) in the default folder
func liveAlertRoutes(fs *fakeServer, list []map[string]interface{}) {
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{}})
	fs.json("GET /api/v2/default/alerts", map[string]interface{}{"list": list})
}

func liveAlertList() []map[string]interface{} {
	return []map[string]interface{}{
		{"alert_id": "a1", "name": "cpu", "folder_id": "default", "enabled": true, "last_outcome": "firing", "last_triggered_at": liveMicros},
		{"alert_id": "a2", "name": "mem", "folder_id": "default", "enabled": true, "last_outcome": "normal"},
		{"alert_id": "a3", "name": "disk", "folder_id": "default", "enabled": true},
	}
}

func TestAlertListShowsStateFromOneListCall(t *testing.T) {
	fs, srv := newFakeServer(t)
	liveAlertRoutes(fs, liveAlertList())
	stdout, stderr, err := runCLI(t, srv.URL, "alert", "list")
	if err != nil {
		t.Fatalf("alert list: %v (%s)", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if !strings.HasPrefix(lines[0], "ALERT_ID") || !strings.HasSuffix(strings.Join(strings.Fields(lines[0]), " "), "ENABLED STATE LAST_TRIGGERED") {
		t.Fatalf("the new columns must follow the existing ones:\n%s", stdout)
	}
	want := map[string]string{"cpu": "firing 2023-11-14T22:13:20Z", "mem": "ok -", "disk": "- -"}
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if got := strings.Join(f[len(f)-2:], " "); got != want[f[1]] {
			t.Errorf("%s: want %q, got %q", f[1], want[f[1]], got)
		}
	}
	// One listing and one live read, however many alerts; never one read per alert.
	orgWide := 0
	for _, r := range fs.find("GET", "/api/v2/default/alerts") {
		if r.Query == "" {
			orgWide++
		}
	}
	if orgWide != 2 {
		t.Fatalf("want the listing and one live read of /api/v2/default/alerts, got %d calls", orgWide)
	}
	for _, r := range fs.requests {
		if strings.HasPrefix(r.Path, "/api/v2/default/alerts/") {
			t.Fatalf("read an alert by ID: %+v", r)
		}
	}
}

func TestAlertJSONAddsStateKeysAfterTheExistingOnes(t *testing.T) {
	fs, srv := newFakeServer(t)
	liveAlertRoutes(fs, liveAlertList())
	stdout, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu", "-o", "json")
	if err != nil {
		t.Fatalf("alert get: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, `"state": "firing"`) || !strings.Contains(stdout, `"last_triggered": "2023-11-14T22:13:20Z"`) {
		t.Fatalf("json must carry state and last_triggered:\n%s", stdout)
	}
	if strings.Index(stdout, `"is_realtime"`) > strings.Index(stdout, `"state"`) {
		t.Fatalf("existing keys keep their place ahead of the new ones:\n%s", stdout)
	}
	stdout, _, err = runCLI(t, srv.URL, "alert", "get", "disk", "-o", "json")
	if err != nil || strings.Contains(stdout, `"state"`) || strings.Contains(stdout, `"last_triggered"`) {
		t.Fatalf("an alert that has not run has no state keys: %v\n%s", err, stdout)
	}
}

func TestAlertLiveStateMissingShowsDash(t *testing.T) {
	t.Run("older server", func(t *testing.T) {
		fs, srv := newFakeServer(t)
		liveAlertRoutes(fs, []map[string]interface{}{{"alert_id": "a1", "name": "cpu", "folder_id": "default", "enabled": true}})
		stdout, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu")
		if err != nil {
			t.Fatalf("alert get: %v (%s)", err, stderr)
		}
		if f := strings.Fields(strings.Split(strings.TrimSpace(stdout), "\n")[1]); strings.Join(f[len(f)-2:], " ") != "- -" {
			t.Fatalf("want - for state and last triggered:\n%s", stdout)
		}
	})
	t.Run("status unavailable", func(t *testing.T) {
		fs, srv := newFakeServer(t)
		fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{}})
		fs.json("GET /api/v2/default/alerts", map[string]interface{}{"status_unavailable": true, "list": []map[string]interface{}{
			{"alert_id": "a1", "name": "cpu", "folder_id": "default", "enabled": true, "last_outcome": "firing"}}})
		stdout, _, err := runCLI(t, srv.URL, "alert", "list")
		if err != nil || strings.Contains(stdout, "firing") {
			t.Fatalf("a state the server could not read must show -: %v\n%s", err, stdout)
		}
	})
	t.Run("refused live read", func(t *testing.T) {
		fs, srv := newFakeServer(t)
		// The organization-wide list is refused, as for a service account; the folder lists still name the alert.
		alertRoutes(fs, "default", nil, http.StatusForbidden, map[string][]map[string]string{"default": {{"alert_id": "a1", "name": "cpu"}}}, "")
		stdout, stderr, err := runCLI(t, srv.URL, "alert", "list")
		if err != nil || !strings.Contains(stdout, "cpu") {
			t.Fatalf("a refused live read must not fail the list: %v (%s)\n%s", err, stderr, stdout)
		}
		if f := strings.Fields(strings.Split(strings.TrimSpace(stdout), "\n")[1]); strings.Join(f[len(f)-2:], " ") != "- -" {
			t.Fatalf("want - for state and last triggered:\n%s", stdout)
		}
	})
}

// liveStreams are the logs streams app (with data), empty (no records) and bare (listed without statistics)
func liveStreams() map[string]interface{} {
	return map[string]interface{}{"list": []interface{}{
		map[string]interface{}{"name": "app", "stream_type": "logs", "settings": map[string]interface{}{"data_retention": 7},
			"stats": map[string]interface{}{"doc_num": 42, "doc_time_min": liveMicros - 1000, "doc_time_max": liveMicros, "storage_size": 2.5, "compressed_size": 0.75}},
		map[string]interface{}{"name": "empty", "stream_type": "logs", "settings": map[string]interface{}{},
			"stats": map[string]interface{}{"doc_num": 0, "doc_time_min": 0, "doc_time_max": 0, "storage_size": 0, "compressed_size": 0}},
		map[string]interface{}{"name": "bare", "stream_type": "logs", "settings": map[string]interface{}{}},
	}}
}

func TestStreamListShowsCompressedSizeAndLastData(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/streams", liveStreams())
	stdout, stderr, err := runCLI(t, srv.URL, "stream", "list", "--type", "logs")
	if err != nil {
		t.Fatalf("stream list: %v (%s)", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if got := strings.Join(strings.Fields(lines[0]), " "); got != "NAME TYPE DOCS SIZE_MB RETENTION_DAYS COMPRESSED_MB LAST_DATA" {
		t.Fatalf("the new columns must follow the existing ones, got %q", got)
	}
	want := map[string]string{
		"app":   "app logs 42 2.50 7 0.75 2023-11-14T22:13:20Z",
		"empty": "empty logs 0 0.00 default 0.00 -",
		"bare":  "bare logs 0 0.00 default - -",
	}
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if got := strings.Join(f, " "); got != want[f[0]] {
			t.Errorf("want %q, got %q", want[f[0]], got)
		}
	}
	stdout, _, err = runCLI(t, srv.URL, "stream", "list", "--type", "logs", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &items); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	for _, item := range items {
		last, has := item["last_data"]
		stats, _ := item["stats"].(map[string]interface{})
		switch item["name"] {
		case "app":
			if last != "2023-11-14T22:13:20Z" || stats["compressed_size"] != 0.75 || stats["doc_num"] != float64(42) {
				t.Errorf("app: want last_data and the stats kept, got %v", item)
			}
		default:
			if has {
				t.Errorf("%s: a stream without data has no last_data, got %v", item["name"], item)
			}
		}
	}
}

func TestStreamGetShowsCompressedSizeAndLastData(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/streams/app/schema", map[string]interface{}{"name": "app", "stream_type": "logs", "storage_type": "disk",
		"settings": map[string]interface{}{"data_retention": 7}})
	fs.json("GET /api/default/streams", liveStreams())
	stdout, stderr, err := runCLI(t, srv.URL, "stream", "get", "app")
	if err != nil {
		t.Fatalf("stream get: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, "Compressed: 0.75 MB\nLast data:  2023-11-14T22:13:20Z\n") || !strings.HasPrefix(stdout, "Name:      app\n") {
		t.Fatalf("want the compressed size and the last data time after the settings:\n%s", stdout)
	}
	if n := len(fs.find("GET", "/api/default/streams")); n != 1 {
		t.Fatalf("want one stream list call, got %d", n)
	}
	stdout, _, err = runCLI(t, srv.URL, "stream", "get", "app", "-o", "json")
	if err != nil || !strings.Contains(stdout, `"last_data": "2023-11-14T22:13:20Z"`) || !strings.Contains(stdout, `"compressed_size": 0.75`) ||
		!strings.Contains(stdout, `"storage_type": "disk"`) {
		t.Fatalf("json must keep the stream and add last_data and stats: %v\n%s", err, stdout)
	}

	// A server whose list fails, or omits the stream, still shows the stream.
	fs.routes["GET /api/default/streams"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	}
	stdout, stderr, err = runCLI(t, srv.URL, "stream", "get", "app")
	if err != nil || !strings.Contains(stdout, "Compressed: -\nLast data:  -\n") {
		t.Fatalf("a failed size read must show -: %v (%s)\n%s", err, stderr, stdout)
	}
}

// liveSLOs are SLO S1 (measured), S2 (too little data), S3 (not measured) and S4 (budget overspent)
func liveSLOs() map[string]interface{} {
	slo := func(id, name string, status interface{}) map[string]interface{} {
		return map[string]interface{}{"id": id, "name": name, "folder_id": "default", "sli_type": "count", "config": map[string]interface{}{},
			"window_secs": 604800, "slice_interval_secs": 300, "target": 99.5, "enabled": true, "status": status}
	}
	return map[string]interface{}{"list": []interface{}{
		slo("S1", "a-measured", map[string]interface{}{"no_data": false, "sli": 99.95312, "error_budget_remaining": 90.6, "burn_rate": 0.1, "computed_at": 1700000000}),
		slo("S2", "b-partial", map[string]interface{}{"no_data": true, "sli": 99.0, "error_budget_remaining": 50.0}),
		slo("S3", "c-new", nil),
		slo("S4", "d-spent", map[string]interface{}{"no_data": false, "sli": 98.0, "error_budget_remaining": -300.0}),
	}}
}

func TestSLOListShowsAttainmentAndBudgetLeft(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/slos", liveSLOs())
	stdout, stderr, err := runCLI(t, srv.URL, "slo", "list")
	if err != nil {
		t.Fatalf("slo list: %v (%s)", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if got := strings.Join(strings.Fields(lines[0]), " "); got != "ID NAME FOLDER SLI TARGET WINDOW ENABLED ATTAINMENT BUDGET_LEFT" {
		t.Fatalf("the new columns must follow the existing ones, got %q", got)
	}
	want := map[string]string{"S1": "99.953% 90.6%", "S2": "- -", "S3": "- -", "S4": "98% -300%"}
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if got := strings.Join(f[len(f)-2:], " "); got != want[f[0]] {
			t.Errorf("%s: want %q, got %q", f[0], want[f[0]], got)
		}
	}
	if n := len(fs.find("GET", "/api/default/slos")); n != 2 {
		t.Fatalf("want the listing and one live read, got %d SLO list calls", n)
	}
	stdout, _, err = runCLI(t, srv.URL, "slo", "list", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &items); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	for _, item := range items {
		live, has := item["live_status"].(map[string]interface{})
		measured := item["id"] == "S1" || item["id"] == "S4"
		if has != measured || item["target"] != 99.5 || item["attainment"] != nil {
			t.Errorf("%s: live_status only when measured, existing keys kept: %v", item["id"], item)
		}
		if item["id"] == "S1" && (live["attainment"] != 99.95312 || live["error_budget_remaining"] != 90.6) {
			t.Errorf("S1: want the server's figures under live_status, got %v", live)
		}
	}
}

func TestSLOGetJSONCanBeAppliedAgain(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/slos", liveSLOs())
	fs.json("PUT /api/default/slos/S1", map[string]interface{}{"code": 200})
	stdout, stderr, err := runCLI(t, srv.URL, "slo", "get", "S1", "-o", "json")
	if err != nil || !strings.Contains(stdout, `"live_status"`) {
		t.Fatalf("slo get -o json of a measured SLO: %v (%s)\n%s", err, stderr, stdout)
	}
	file := writeFile(t, "slo.json", stdout)
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file); err != nil || !strings.Contains(out, "no differences") {
		t.Fatalf("diff of the get output must find no differences, got %v:\n%s%s", err, out, stderr)
	}
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file); err != nil || !strings.Contains(out, "unchanged slo/a-measured") {
		t.Fatalf("apply of the get output must change nothing, got %v:\n%s%s", err, out, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "slo", "update", "S1", "-f", file); err != nil {
		t.Fatalf("slo update -f: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/slos/S1")
	if len(puts) != 1 || strings.Contains(puts[0].Body, "live_status") || !strings.Contains(puts[0].Body, `"name":"a-measured"`) {
		t.Fatalf("the update body must be the SLO without live_status, got %+v", puts)
	}

	// The same file creates the SLO on a server without it, through slo create and through apply.
	empty, emptySrv := newFakeServer(t)
	empty.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{}})
	empty.json("POST /api/default/slos", map[string]interface{}{"id": "S9"})
	if _, stderr, err := runCLI(t, emptySrv.URL, "slo", "create", "-f", file); err != nil {
		t.Fatalf("slo create -f: %v (%s)", err, stderr)
	}
	if out, stderr, err := runCLI(t, emptySrv.URL, "apply", "-f", file); err != nil || !strings.Contains(out, "created slo/a-measured") {
		t.Fatalf("apply -f: %v\n%s%s", err, out, stderr)
	}
	posts := empty.find("POST", "/api/default/slos")
	if len(posts) != 2 {
		t.Fatalf("want one create from slo create and one from apply, got %+v", posts)
	}
	for _, post := range posts {
		if strings.Contains(post.Body, "live_status") || !strings.Contains(post.Body, `"name":"a-measured"`) {
			t.Fatalf("a create body must be the SLO without live_status, got %s", post.Body)
		}
	}
}

func TestSLOGetShowsAttainmentAndBudgetLeft(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/slos", liveSLOs())
	stdout, stderr, err := runCLI(t, srv.URL, "slo", "get", "S1")
	if err != nil {
		t.Fatalf("slo get: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, "Attainment:  99.953%\nBudget left: 90.6%\n") {
		t.Fatalf("want attainment and budget left:\n%s", stdout)
	}
	stdout, _, err = runCLI(t, srv.URL, "slo", "get", "S3")
	if err != nil || !strings.Contains(stdout, "Attainment:  -\nBudget left: -\n") {
		t.Fatalf("an SLO not measured yet shows -: %v\n%s", err, stdout)
	}
	// A server whose SLO list reports no status at all, as before measurements, shows - and does not fail.
	fs.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{map[string]interface{}{"id": "S1", "name": "a", "sli_type": "count", "config": map[string]interface{}{}}}})
	stdout, _, err = runCLI(t, srv.URL, "slo", "get", "S1", "-o", "json")
	if err != nil || strings.Contains(stdout, "attainment") {
		t.Fatalf("no measurement means no attainment key: %v\n%s", err, stdout)
	}
}

func ptrInt(v int64) *int64 { return &v }
