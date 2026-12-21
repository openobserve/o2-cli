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
