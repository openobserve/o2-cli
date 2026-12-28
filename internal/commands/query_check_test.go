package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// alertQueryDoc is Alert cpu over stream k8s in folder west whose SQL is sql
func alertQueryDoc(sql string) string {
	return "apiVersion: openobserve.ai/v1alpha1\nkind: Alert\nmetadata:\n  name: cpu\nspec:\n  name: cpu\n  streamName: k8s\n  streamType: logs\n" +
		"  folderName: west\n  queryCondition:\n    type: sql\n    sql: \"" + sql + "\"\n"
}

// checkedServer is the alertStore behind query check endpoints answered by check, recording every check and every write
type checkedServer struct {
	st     *alertStore
	check  func(w http.ResponseWriter, r *http.Request)
	mu     sync.Mutex
	checks []string
	writes []string
}

func newCheckedServer(t *testing.T, check func(w http.ResponseWriter, r *http.Request)) (*checkedServer, *httptest.Server) {
	t.Helper()
	cs := &checkedServer{st: &alertStore{folders: map[string]string{}}, check: check}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/default/result_schema" || r.URL.Path == "/api/default/prometheus/api/v1/parse_tree" {
			cs.mu.Lock()
			cs.checks = append(cs.checks, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
			cs.mu.Unlock()
			cs.check(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			cs.mu.Lock()
			cs.writes = append(cs.writes, r.Method+" "+r.URL.Path)
			cs.mu.Unlock()
		}
		cs.st.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	return cs, srv
}

// replyStatus answers a check with status and body
func replyStatus(status int, body string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestApplyRefusesARejectedQueryBeforeAnyWrite(t *testing.T) {
	cases := []struct {
		name, file, path string
		crd              bool
	}{
		{"crd", alertQueryDoc("SELECT nope FROM k8s"), "spec.queryCondition.sql", true},
		{"raw", `{"name":"cpu","stream_name":"k8s","stream_type":"logs","query_condition":{"type":"sql","sql":"SELECT nope FROM k8s"}}`, "query_condition.sql", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named nope"}`))
			args := []string{"apply", "-f", writeFile(t, "alert.yaml", tc.file)}
			if tc.crd {
				args = append(args, "--crd")
			}
			_, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil || !strings.Contains(stderr, tc.path+": Schema error: No field named nope") || !strings.Contains(stderr, "nothing was written") {
				t.Fatalf("want the refusal under %s, got %v:\n%s", tc.path, err, stderr)
			}
			if len(cs.writes) != 0 {
				t.Fatalf("a refused document must not be written: %v", cs.writes)
			}
			if len(cs.checks) != 1 || !strings.HasPrefix(cs.checks[0], "POST /api/default/result_schema?type=logs") {
				t.Fatalf("want one SQL check of type logs, got %v", cs.checks)
			}
		})
	}
}

func TestApplyWarnsAndWritesWhenTheCheckGivesNoVerdict(t *testing.T) {
	cases := map[string]struct {
		check func(w http.ResponseWriter, r *http.Request)
		warn  string
	}{
		"outage": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, "could not be reached"},
		"5xx":    {replyStatus(http.StatusServiceUnavailable, `{"message":"busy"}`), "status 503"},
		"404":    {replyStatus(http.StatusNotFound, `{"message":"not found"}`), "status 404"},
		"403":    {replyStatus(http.StatusForbidden, `{"message":"no"}`), "refused the check (status 403)"},
		"no schema yet in a nested reply": {replyStatus(http.StatusBadRequest,
			`{"code":400,"message":"ErrorCode# {\"code\":20002,\"message\":\"Search stream not found\",\"inner\":\"k8s\"}"}`), "no schema for stream 'k8s' yet"},
		"no schema yet in a flat reply": {replyStatus(http.StatusBadRequest, `{"code":20002,"message":"Search stream not found: k8s"}`), "no schema for stream 'k8s' yet"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cs, srv := newCheckedServer(t, tc.check)
			_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "alert.yaml", alertQueryDoc("SELECT * FROM k8s")), "--crd")
			if err != nil {
				t.Fatalf("a check without a verdict must not refuse: %v\n%s", err, stderr)
			}
			if !strings.Contains(stderr, "spec.queryCondition.sql was not checked") || !strings.Contains(stderr, tc.warn) {
				t.Fatalf("want a warning naming %q, got:\n%s", tc.warn, stderr)
			}
			if got := strings.Join(cs.st.events, ", "); got != "create F-west/cpu" {
				t.Fatalf("want the alert created, got %q", got)
			}
		})
	}
}

func TestApplyRefusesSQLOverAnotherMissingStream(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":20002,"message":"Search stream not found: other"}`))
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "alert.yaml", alertQueryDoc("SELECT * FROM other")), "--crd")
	if err == nil || !strings.Contains(stderr, "spec.queryCondition.sql: Search stream not found: other") || len(cs.writes) != 0 {
		t.Fatalf("SQL naming a stream other than the alert's own must be refused, got %v %v:\n%s", err, cs.writes, stderr)
	}
}

func TestSkipQueryValidationSendsNoCheck(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named nope"}`))
	file := writeFile(t, "alert.yaml", alertQueryDoc("SELECT nope FROM k8s"))
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd", "--skip-query-validation"); ExitCode(err) != 1 {
		t.Fatalf("diff --skip-query-validation of a missing alert exits 1, got %v:\n%s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--skip-query-validation"); err != nil {
		t.Fatalf("apply --skip-query-validation: %v\n%s", err, stderr)
	}
	if len(cs.checks) != 0 || len(cs.st.events) != 1 {
		t.Fatalf("want no check and the alert created, got checks %v, events %v", cs.checks, cs.st.events)
	}
}

func TestDiffExitsTwoOnARejectedQuery(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named nope"}`))
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "alert.yaml", alertQueryDoc("SELECT nope FROM k8s")), "--crd")
	if ExitCode(err) != 2 || !strings.Contains(stderr, "spec.queryCondition.sql: Schema error: No field named nope") {
		t.Fatalf("want exit 2 with the refusal, got %d:\n%s%s", ExitCode(err), stdout, stderr)
	}
	if len(cs.writes) != 0 || len(cs.checks) != 1 {
		t.Fatalf("diff checks once and writes nothing: checks %v, writes %v", cs.checks, cs.writes)
	}
}

func TestDryRunDocumentsAreChecked(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named nope"}`))
	doc := strings.Replace(alertQueryDoc("SELECT nope FROM k8s"), "  name: cpu\n  streamName", "  name: cpu\n  managementPolicy: DryRun\n  streamName", 1)
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "alert.yaml", doc), "--crd")
	if err == nil || !strings.Contains(stderr, "spec.queryCondition.sql: Schema error") || len(cs.checks) != 1 || len(cs.writes) != 0 {
		t.Fatalf("a DryRun document is checked too, got %v checks %v writes %v:\n%s", err, cs.checks, cs.writes, stderr)
	}
}

func TestUnchangedQueryIsNotCheckedAgain(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusOK, `{}`))
	file := writeFile(t, "alert.yaml", alertQueryDoc("SELECT * FROM k8s"))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
		t.Fatalf("apply: %v\n%s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); ExitCode(err) == 2 {
		t.Fatalf("diff: %v\n%s", err, stderr)
	}
	if len(cs.checks) != 1 {
		t.Fatalf("the query the server holds unchanged must not be checked again, got %v", cs.checks)
	}
	changed := writeFile(t, "changed.yaml", alertQueryDoc("SELECT count(*) FROM k8s"))
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", changed, "--crd"); ExitCode(err) == 2 {
		t.Fatalf("diff: %v\n%s", err, stderr)
	}
	if len(cs.checks) != 2 {
		t.Fatalf("a changed query is checked, got %v", cs.checks)
	}
}

func TestPromQLAlertIsCheckedWithParseTree(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"status":"error","error":"1:5: parse error: unexpected end of input"}`))
	doc := "apiVersion: openobserve.ai/v1alpha1\nkind: Alert\nmetadata:\n  name: up\nspec:\n  name: up\n  streamName: up\n  streamType: metrics\n" +
		"  queryCondition:\n    type: promql\n    promql: \"sum(\"\n"
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "alert.yaml", doc), "--crd")
	if err == nil || !strings.Contains(stderr, "spec.queryCondition.promql: 1:5: parse error: unexpected end of input") || len(cs.writes) != 0 {
		t.Fatalf("want the PromQL refusal, got %v %v:\n%s", err, cs.writes, stderr)
	}
	if len(cs.checks) != 1 || !strings.HasPrefix(cs.checks[0], "POST /api/default/prometheus/api/v1/parse_tree") {
		t.Fatalf("want one parse_tree check, got %v", cs.checks)
	}
}

func TestSLOQueriesAreCheckedBeforeAnyWrite(t *testing.T) {
	st := &sloStore{}
	var checks []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/default/result_schema" && r.URL.Path != "/api/default/prometheus/api/v1/parse_tree" {
			st.serve(w, r)
			return
		}
		var body struct {
			Query interface{} `json:"query"`
		}
		raw := new(strings.Builder)
		_ = json.NewDecoder(r.Body).Decode(&body)
		_ = json.NewEncoder(raw).Encode(body.Query)
		mu.Lock()
		checks = append(checks, r.URL.Path)
		mu.Unlock()
		if strings.Contains(raw.String(), "nope") {
			replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named nope"}`)(w, r)
			return
		}
		replyStatus(http.StatusOK, `{}`)(w, r)
	}))
	t.Cleanup(srv.Close)
	dual := "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: lat\nspec:\n  name: Latency\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      dualQuery:\n" +
		"        good:\n          stream: app\n          streamType: logs\n          sql: \"SELECT nope FROM app\"\n" +
		"        total:\n          stream: app\n          streamType: logs\n          sql: \"SELECT count(*) AS zo_slo_value FROM app\"\n"
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "slo.yaml", dual), "--crd")
	if err == nil || !strings.Contains(stderr, "spec.sli.count.dualQuery.good.sql: Schema error: No field named nope") ||
		strings.Contains(stderr, "dualQuery.total.sql:") || len(st.events) != 0 {
		t.Fatalf("want the good query refused and nothing written, got %v %v:\n%s", err, st.events, stderr)
	}
	if len(checks) != 2 {
		t.Fatalf("want both dual-query SQL checked, got %v", checks)
	}
	raw := `{"name":"Latency","folder_id":"F-frontend","sli_type":"count","window_secs":604800,"target":99.5,` +
		`"config":{"source":{"mode":"prom_ql","query":{"good":"sum(rate(ok[5m]))","total":"sum(rate(nope[5m]))"}}}}`
	_, stderr, err = runCLI(t, srv.URL, "apply", "-f", writeFile(t, "slo.json", raw))
	if err == nil || !strings.Contains(stderr, "config.source.query.total: Schema error") || len(st.events) != 0 {
		t.Fatalf("want the raw PromQL total refused under its JSON path, got %v %v:\n%s", err, st.events, stderr)
	}
}

func TestQueryChecksShareOneBudget(t *testing.T) {
	saved := queryCheckBudget
	queryCheckBudget = 200 * time.Millisecond
	t.Cleanup(func() { queryCheckBudget = saved })
	release := make(chan struct{})
	st := &sloStore{}
	var checks int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/default/result_schema" {
			st.serve(w, r)
			return
		}
		mu.Lock()
		checks++
		mu.Unlock()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	// Runs before srv.Close, which waits for the held check.
	t.Cleanup(func() { close(release) })
	start := time.Now()
	file := writeFile(t, "slo.yaml", dualSLODoc("lat", "Latency", "SELECT 1 FROM app")+"---\n"+dualSLODoc("lat2", "Latency2", "SELECT 3 FROM app"))
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil || time.Since(start) > 10*time.Second {
		t.Fatalf("a server that does not answer only warns, within the budget: %v after %v\n%s", err, time.Since(start), stderr)
	}
	mu.Lock()
	sent := checks
	mu.Unlock()
	if sent != 1 || !strings.Contains(stderr, "did not answer in time") || !strings.Contains(stderr, "did not answer an earlier check") ||
		!strings.Contains(stderr, "slo/Latency2: its queries were not checked") {
		t.Fatalf("after an unanswered check no other check is sent, in this document or the next, got %d checks:\n%s", sent, stderr)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if got := strings.Join(st.events, ", "); got != "create F-frontend/Latency, create F-frontend/Latency2" {
		t.Fatalf("want the SLO created, got %q", got)
	}
}

// dualSLODoc is a dual-query SLO in folder frontend over stream app whose good SQL is good
func dualSLODoc(meta, name, good string) string {
	return "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: " + meta + "\nspec:\n  name: " + name + "\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      dualQuery:\n" +
		"        good:\n          stream: app\n          streamType: logs\n          sql: \"" + good + "\"\n" +
		"        total:\n          stream: app\n          streamType: logs\n          sql: \"SELECT 2 FROM app\"\n"
}

func TestUnchangedSLOQueriesAreNotCheckedAgain(t *testing.T) {
	promql := "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: req\nspec:\n  name: Requests\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      promql:\n        good: \"sum(rate(ok[5m]))\"\n        total: \"sum(rate(all[5m]))\"\n"
	for name, doc := range map[string]string{"dual query": dualSLODoc("lat", "Latency", "SELECT 1 FROM app"), "promql": promql} {
		t.Run(name, func(t *testing.T) {
			st := &sloStore{}
			var mu sync.Mutex
			checks := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/default/result_schema" || r.URL.Path == "/api/default/prometheus/api/v1/parse_tree" {
					mu.Lock()
					checks++
					mu.Unlock()
					replyStatus(http.StatusOK, `{}`)(w, r)
					return
				}
				st.serve(w, r)
			}))
			t.Cleanup(srv.Close)
			sent := func() int {
				mu.Lock()
				defer mu.Unlock()
				return checks
			}
			file := writeFile(t, "slo.yaml", doc)
			if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
				t.Fatalf("apply: %v\n%s", err, stderr)
			}
			if n := sent(); n != 2 {
				t.Fatalf("want both queries checked on create, got %d", n)
			}
			if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); ExitCode(err) == 2 || strings.Contains(out, "not on the server") {
				t.Fatalf("diff: %v\n%s%s", err, out, stderr)
			}
			if n := sent(); n != 2 {
				t.Fatalf("the queries the server holds unchanged must not be checked again, got %d checks", n)
			}
		})
	}
}

func TestAnsweredDocumentDoesNotStopLaterChecks(t *testing.T) {
	saved := queryCheckBudget
	queryCheckBudget = 200 * time.Millisecond
	t.Cleanup(func() { queryCheckBudget = saved })
	release := make(chan struct{})
	st := &sloStore{}
	var mu sync.Mutex
	checks := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/default/result_schema" {
			st.serve(w, r)
			return
		}
		mu.Lock()
		checks++
		n := checks
		mu.Unlock()
		// The second check, the first document's total query, is held past the budget; the rest are answered.
		if n == 2 {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		replyStatus(http.StatusOK, `{}`)(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	file := writeFile(t, "slo.yaml", dualSLODoc("lat", "Latency", "SELECT 1 FROM app")+"---\n"+dualSLODoc("lat2", "Latency2", "SELECT 3 FROM app"))
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil || !strings.Contains(stderr, "did not answer in time") || strings.Contains(stderr, "did not answer an earlier check") {
		t.Fatalf("a server that answered the document's first check is not taken to be down: %v\n%s", err, stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if checks != 4 {
		t.Fatalf("want both queries of the second document checked, got %d checks in total", checks)
	}
}

func TestCutCheckReplyDoesNotBlockLaterWrites(t *testing.T) {
	saved := queryCheckBudget
	queryCheckBudget = 200 * time.Millisecond
	t.Cleanup(func() { queryCheckBudget = saved })
	// The check's 200 headers and the start of its body arrive, then the body stalls past the budget.
	cs, srv := newCheckedServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"proj`))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "alert.yaml", alertQueryDoc("SELECT * FROM k8s")), "--crd")
	if err != nil || !strings.Contains(stderr, "spec.queryCondition.sql was not checked") {
		t.Fatalf("a check cut short must only warn: %v\n%s", err, stderr)
	}
	cs.st.mu.Lock()
	defer cs.st.mu.Unlock()
	if got := strings.Join(cs.st.events, ", "); got != "create F-west/cpu" {
		t.Fatalf("the writes after a cut check must still be sent, got %q:\n%s", got, stderr)
	}
}

func TestBlankActiveQueryIsRefusedBeforeAnyRequestThatWrites(t *testing.T) {
	promqlSLO := "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: req\nspec:\n  name: Requests\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      promql:\n        good: \"sum(rate(ok[5m]))\"\n        total: \"   \"\n"
	cases := []struct {
		name, file, path string
		args             []string
	}{
		{"alert sql", alertQueryDoc("   "), "spec.queryCondition.sql is empty", nil},
		{"alert sql with the checks off", alertQueryDoc("   "), "spec.queryCondition.sql is empty", []string{"--skip-query-validation"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs, srv := newCheckedServer(t, replyStatus(http.StatusOK, `{}`))
			args := append([]string{"apply", "-f", writeFile(t, "doc.yaml", tc.file), "--crd"}, tc.args...)
			_, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil || !strings.Contains(stderr, tc.path) || !strings.Contains(stderr, "nothing was written") {
				t.Fatalf("want the blank query refused under %q, got %v:\n%s", tc.path, err, stderr)
			}
			if len(cs.writes) != 0 || len(cs.checks) != 0 {
				t.Fatalf("a blank query is refused before any check or write: checks %v, writes %v", cs.checks, cs.writes)
			}
		})
	}
	t.Run("slo promql total", func(t *testing.T) {
		st := &sloStore{}
		var mu sync.Mutex
		checks := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/default/prometheus/api/v1/parse_tree" {
				mu.Lock()
				checks++
				mu.Unlock()
				replyStatus(http.StatusOK, `{}`)(w, r)
				return
			}
			st.serve(w, r)
		}))
		t.Cleanup(srv.Close)
		_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "slo.yaml", promqlSLO), "--crd")
		mu.Lock()
		defer mu.Unlock()
		st.mu.Lock()
		defer st.mu.Unlock()
		if err == nil || !strings.Contains(stderr, "spec.sli.count.promql.total is empty") || checks != 0 || len(st.events) != 0 {
			t.Fatalf("want the blank total refused before any check or write, got %v checks %d events %v:\n%s", err, checks, st.events, stderr)
		}
	})
}

func TestTimeSlicePromQLIsCheckedWithParseTree(t *testing.T) {
	crd := "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: lat\nspec:\n  name: Latency\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    timeSlice:\n      stream: cpu\n      streamType: metrics\n      queryLanguage: prom_ql\n" +
		"      query: \"sum(\"\n      comparator: \"<\"\n      threshold: 1\n"
	raw := `{"name":"Latency","folder_id":"F-frontend","sli_type":"time_slice","window_secs":604800,"target":99.5,` +
		`"config":{"stream":"cpu","stream_type":"metrics","query_language":"prom_ql","query":"sum(","comparator":"<","threshold":1}}`
	cases := []struct {
		name, file, path string
		crd              bool
	}{
		{"crd", crd, "spec.sli.timeSlice.query: 1:5: parse error", true},
		{"raw", raw, "config.query: 1:5: parse error", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &sloStore{}
			var mu sync.Mutex
			var checks []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/default/prometheus/api/v1/parse_tree" {
					st.serve(w, r)
					return
				}
				mu.Lock()
				checks = append(checks, r.URL.Path)
				mu.Unlock()
				replyStatus(http.StatusBadRequest, `{"status":"error","error":"1:5: parse error: unexpected end of input"}`)(w, r)
			}))
			t.Cleanup(srv.Close)
			args := []string{"apply", "-f", writeFile(t, "slo.yaml", tc.file)}
			if tc.crd {
				args = append(args, "--crd")
			}
			_, stderr, err := runCLI(t, srv.URL, args...)
			mu.Lock()
			defer mu.Unlock()
			st.mu.Lock()
			defer st.mu.Unlock()
			if err == nil || !strings.Contains(stderr, tc.path) || len(checks) != 1 || len(st.events) != 0 {
				t.Fatalf("want the time-slice PromQL refused under %q with one parse_tree check, got %v checks %v events %v:\n%s",
					tc.path, err, checks, st.events, stderr)
			}
		})
	}
}

func TestPartialRawAlertComparesQueriesAsDiffDoes(t *testing.T) {
	cs, srv := newCheckedServer(t, replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named old_column"}`))
	cs.st.alerts = []map[string]interface{}{{"id": "a1", "name": "cpu", "folder_id": "default", "stream_name": "k8s", "stream_type": "logs",
		"description": "old", "query_condition": map[string]interface{}{"type": "sql", "sql": "SELECT old_column FROM k8s"}}}
	// The file leaves out stream_name and stream_type, which a raw diff does not compare.
	same := writeFile(t, "same.json", `{"name":"cpu","query_condition":{"type":"sql","sql":"SELECT old_column FROM k8s"}}`)
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", same); err != nil || !strings.Contains(out, "no differences") {
		t.Fatalf("a matching partial raw alert must exit 0, got %d:\n%s%s", ExitCode(err), out, stderr)
	}
	changed := writeFile(t, "changed.json", `{"name":"cpu","description":"new","query_condition":{"type":"sql","sql":"SELECT old_column FROM k8s"}}`)
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", changed); ExitCode(err) != 1 {
		t.Fatalf("a description change with the stored query exits 1, got %d:\n%s%s", ExitCode(err), out, stderr)
	}
	if len(cs.checks) != 0 {
		t.Fatalf("the query the server holds must not be checked again, got %v", cs.checks)
	}
}

func TestUnchangedPartialRawSLOSendsNoCheck(t *testing.T) {
	good := map[string]interface{}{"stream": "app", "stream_type": "logs", "sql": "SELECT old_column FROM app"}
	total := map[string]interface{}{"stream": "app", "stream_type": "logs", "sql": "SELECT count(*) AS zo_slo_value FROM app"}
	st := &sloStore{slos: []map[string]interface{}{{"id": "S1", "name": "Latency", "folder_id": "F-frontend", "sli_type": "count",
		"window_secs": 604800, "slice_interval_secs": 300, "target": 99.5, "enabled": true,
		"config": map[string]interface{}{"source": map[string]interface{}{"mode": "dual_query", "query": map[string]interface{}{"good": good, "total": total}}}}}}
	var mu sync.Mutex
	checks := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/default/result_schema" {
			mu.Lock()
			checks++
			mu.Unlock()
			replyStatus(http.StatusBadRequest, `{"code":400,"message":"Schema error: No field named old_column"}`)(w, r)
			return
		}
		st.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	// The file leaves out each query's stream, which a raw diff does not compare.
	file := writeFile(t, "slo.json", `{"name":"Latency","folder_id":"F-frontend","sli_type":"count","config":{"source":{"mode":"dual_query","query":`+
		`{"good":{"stream_type":"logs","sql":"SELECT old_column FROM app"},"total":{"stream_type":"logs","sql":"SELECT count(*) AS zo_slo_value FROM app"}}}}}`)
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file); err != nil || !strings.Contains(out, "no differences") {
		t.Fatalf("a raw SLO diff reports as unchanged must exit 0, got %d:\n%s%s", ExitCode(err), out, stderr)
	}
	mu.Lock()
	defer mu.Unlock()
	if checks != 0 {
		t.Fatalf("an unchanged document sends no check, got %d", checks)
	}
}

// sloCheckServer is an sloStore behind both check endpoints, which answer check and are counted
func sloCheckServer(t *testing.T, st *sloStore, check func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, func() int) {
	t.Helper()
	var mu sync.Mutex
	checks := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/default/result_schema" || r.URL.Path == "/api/default/prometheus/api/v1/parse_tree" {
			mu.Lock()
			checks++
			mu.Unlock()
			check(w, r)
			return
		}
		st.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, func() int {
		mu.Lock()
		defer mu.Unlock()
		return checks
	}
}

func TestBlankTimeSliceQueryIsRefusedInAnyLanguage(t *testing.T) {
	crd := func(language, query string) string {
		return "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: lat\nspec:\n  name: Latency\n  folderName: frontend\n" +
			"  target: 99.5\n  windowSecs: 604800\n  sli:\n    timeSlice:\n      stream: app\n      streamType: logs\n" + language +
			"      query: \"" + query + "\"\n      comparator: \"<\"\n      threshold: 1\n"
	}
	cases := []struct {
		name, file, refusal string
		crd                 bool
	}{
		{"crd sql", crd("      queryLanguage: sql\n", "   "), "spec.sli.timeSlice.query is empty", true},
		{"crd language left out", crd("", "   "), "spec.sli.timeSlice.query is empty", true},
		{"raw language left out", `{"name":"Latency","folder_id":"F-frontend","sli_type":"time_slice","window_secs":604800,"target":99.5,` +
			`"config":{"stream":"app","stream_type":"logs","query":"  ","comparator":"<","threshold":1}}`, "config.query is empty", false},
		{"crd sql aggregate", crd("      queryLanguage: sql\n", "avg(duration_ms)"), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &sloStore{}
			srv, checks := sloCheckServer(t, st, replyStatus(http.StatusOK, `{}`))
			args := []string{"apply", "-f", writeFile(t, "slo.yaml", tc.file)}
			if tc.crd {
				args = append(args, "--crd")
			}
			_, stderr, err := runCLI(t, srv.URL, args...)
			st.mu.Lock()
			defer st.mu.Unlock()
			if tc.refusal == "" {
				if err != nil || checks() != 0 || len(st.events) != 1 {
					t.Fatalf("a time-slice SQL aggregate is written and never sent to a check, got %v checks %d events %v:\n%s", err, checks(), st.events, stderr)
				}
				return
			}
			if err == nil || !strings.Contains(stderr, tc.refusal) || checks() != 0 || len(st.events) != 0 {
				t.Fatalf("want %q before any check or write, got %v checks %d events %v:\n%s", tc.refusal, err, checks(), st.events, stderr)
			}
		})
	}
}

func TestQueryARawFileLeavesOutIsNotRefused(t *testing.T) {
	t.Run("raw slo update", func(t *testing.T) {
		good := map[string]interface{}{"stream": "app", "stream_type": "logs", "sql": "SELECT 1 AS zo_slo_value FROM app"}
		total := map[string]interface{}{"stream": "app", "stream_type": "logs", "sql": "SELECT 2 AS zo_slo_value FROM app"}
		st := &sloStore{slos: []map[string]interface{}{{"id": "S1", "name": "Latency", "folder_id": "F-frontend", "sli_type": "count",
			"window_secs": 604800, "slice_interval_secs": 300, "target": 99.5, "enabled": true,
			"config": map[string]interface{}{"source": map[string]interface{}{"mode": "dual_query", "query": map[string]interface{}{"good": good, "total": total}}}}}}
		srv, checks := sloCheckServer(t, st, replyStatus(http.StatusOK, `{}`))
		// The file changes only the target and leaves out the total query.
		file := writeFile(t, "slo.json", `{"name":"Latency","folder_id":"F-frontend","sli_type":"count","target":99,"config":{"source":`+
			`{"mode":"dual_query","query":{"good":{"stream":"app","stream_type":"logs","sql":"SELECT 1 AS zo_slo_value FROM app"}}}}}`)
		_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file)
		st.mu.Lock()
		defer st.mu.Unlock()
		if err != nil || strings.Contains(stderr, "is empty") || checks() != 0 || strings.Join(st.events, ", ") != "PUT /api/default/slos/S1" {
			t.Fatalf("an omitted query is neither refused nor checked, and the update goes on: %v checks %d events %v:\n%s", err, checks(), st.events, stderr)
		}
	})
	t.Run("raw alert create", func(t *testing.T) {
		cs, srv := newCheckedServer(t, replyStatus(http.StatusOK, `{}`))
		file := writeFile(t, "alert.json", `{"name":"cpu","stream_name":"k8s","stream_type":"logs","query_condition":{"type":"sql"}}`)
		_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file)
		if err != nil || strings.Contains(stderr, "is empty") || len(cs.checks) != 0 || len(cs.writes) != 1 {
			t.Fatalf("a raw alert that leaves out its SQL is sent as before: %v checks %v writes %v:\n%s", err, cs.checks, cs.writes, stderr)
		}
	})
}
