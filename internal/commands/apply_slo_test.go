package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// sloStore is a stateful SLO API over alert folders frontend and backend, recording creates and moves
type sloStore struct {
	mu     sync.Mutex
	slos   []map[string]interface{}
	events []string
}

func (st *sloStore) serve(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	reply := func(v interface{}) { _ = json.NewEncoder(w).Encode(v) }
	const folders = "/api/v2/default/folders/alerts/"
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, folders):
		ref := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, folders), "name/")
		if ref == "frontend" || ref == "backend" {
			reply(map[string]string{"folderId": "F-" + ref, "name": ref})
			return
		}
		if ref == "F-frontend" || ref == "F-backend" {
			reply(map[string]string{"folderId": ref, "name": strings.TrimPrefix(ref, "F-")})
			return
		}
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	case r.Method == http.MethodGet && r.URL.Path == "/api/default/slos":
		reply(map[string]interface{}{"list": st.slos})
	case r.Method == http.MethodPost && r.URL.Path == "/api/default/slos":
		var s map[string]interface{}
		_ = json.Unmarshal(raw, &s)
		s["id"] = fmt.Sprintf("S%d", len(st.slos)+1)
		st.slos = append(st.slos, s)
		st.events = append(st.events, fmt.Sprintf("create %s/%s", s["folder_id"], s["name"]))
		reply(map[string]interface{}{"id": s["id"]})
	default:
		st.events = append(st.events, r.Method+" "+r.URL.Path)
		reply(map[string]interface{}{"code": 200})
	}
}

func TestApplySameNameSLOsInTwoFoldersCreatesBoth(t *testing.T) {
	doc := func(meta, folder string) string {
		return "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: " + meta + "\nspec:\n  name: Latency\n  folderName: " + folder +
			"\n  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      singleQuery:\n        stream: app\n        streamType: logs\n        goodExpr: \"status < 500\"\n"
	}
	raw := func(folder string) string {
		return `{"name":"Latency","folder_id":"` + folder + `","sli_type":"count","window_secs":604800,"target":99.5,"config":{}}`
	}
	cases := []struct {
		name  string
		files []string
		crd   bool
	}{
		{"crd", []string{doc("lat-fe", "frontend") + "---\n" + doc("lat-be", "backend")}, true},
		{"raw", []string{raw("F-frontend"), raw("F-backend")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &sloStore{}
			srv := httptest.NewServer(http.HandlerFunc(st.serve))
			t.Cleanup(srv.Close)
			args := []string{"apply"}
			for i, body := range tc.files {
				args = append(args, "-f", writeFile(t, fmt.Sprintf("slo%d.yaml", i), body))
			}
			if tc.crd {
				args = append(args, "--crd")
			}
			if _, stderr, err := runCLI(t, srv.URL, args...); err != nil {
				t.Fatalf("apply: %v (%s)", err, stderr)
			}
			if got := strings.Join(st.events, ", "); got != "create F-frontend/Latency, create F-backend/Latency" {
				t.Fatalf("want one Latency SLO created in each folder, got %s", got)
			}
		})
	}
}

// R11 (round 5): diff of an SLO whose folder lookup failed or was cut short exits 2 with the error, never "not on the server".
func TestDiffSLOFailsWhenItsFolderLookupFails(t *testing.T) {
	doc := "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: lat\nspec:\n  name: Latency\n  folderName: frontend\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      singleQuery:\n        stream: app\n        streamType: logs\n        goodExpr: \"status < 500\"\n"
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/v2/default/folders/alerts/") {
				w.Header().Set("Content-Length", "200")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"folderId":"F-fr`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": []interface{}{}})
		}))
		t.Cleanup(srv.Close)
		stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "slo.yaml", doc), "--crd")
		if ExitCode(err) != 2 || !strings.Contains(stderr, "folder") || strings.Contains(stdout, "not on the server") {
			t.Errorf("HTTP %d folder lookup: exit %d\n%s%s", status, ExitCode(err), stdout, stderr)
		}
	}
}

// sloDoc is SLO Latency of metadata.name lat in the folder line given, such as "folderName: frontend"
func sloDoc(folder string) string {
	return "apiVersion: openobserve.ai/v1alpha1\nkind: SLO\nmetadata:\n  name: lat\nspec:\n  name: Latency\n  " + folder + "\n" +
		"  target: 99.5\n  windowSecs: 604800\n  sli:\n    count:\n      singleQuery:\n        stream: app\n        streamType: logs\n        goodExpr: \"status < 500\"\n"
}

// R02 (round 6): a folder ID whose lookup failed on the server is never replaced by a folder of that name, in diff or apply.
func TestSLOWithAFailedFolderIDLookupWritesNothing(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/v2/default/folders/alerts/f1"] = replyWith(500, `{"code":500,"message":"busy"}`)()
	fs.json("GET /api/v2/default/folders/alerts/name/f1", map[string]string{"folderId": "f2", "name": "f1"})
	fs.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{}})
	fs.json("POST /api/default/slos", map[string]string{"id": "S1"})
	file := writeFile(t, "slo.yaml", sloDoc("folderId: f1"))
	for _, cmd := range []string{"diff", "apply"} {
		stdout, stderr, err := runCLI(t, srv.URL, cmd, "-f", file, "--crd")
		if err == nil || (cmd == "diff" && ExitCode(err) != 2) || strings.Contains(stdout, "not on the server") {
			t.Errorf("%s with a failed folder ID lookup: exit %d\n%s%s", cmd, ExitCode(err), stdout, stderr)
		}
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("an SLO was written to another folder: %v", w)
	}
}

// R03 (round 6): the stored SLO's folder is the one already resolved when their IDs match, and a failed lookup of another fails.
func TestSLOFolderLookupFailureIsNeverAFolderDifference(t *testing.T) {
	st := &sloStore{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/F-frontend") || strings.HasSuffix(r.URL.Path, "/F-backend") {
			http.Error(w, `{"code":500,"message":"busy"}`, http.StatusInternalServerError)
			return
		}
		st.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	file := writeFile(t, "slo.yaml", sloDoc("folderName: frontend"))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
		t.Fatalf("apply: %v %s", err, stderr)
	}
	if stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err != nil {
		t.Fatalf("diff of the applied SLO: exit %d\n%s%s", ExitCode(err), stdout, stderr)
	}
	st.mu.Lock()
	st.slos[0]["folder_id"] = "F-backend"
	st.mu.Unlock()
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd")
	if ExitCode(err) != 2 || strings.Contains(stdout, `server "F-backend"`) {
		t.Fatalf("a failed lookup of the stored folder must fail, not differ: exit %d\n%s%s", ExitCode(err), stdout, stderr)
	}
}
