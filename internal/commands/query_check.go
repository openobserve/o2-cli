package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// queryCheckBudget bounds every query check of one document together, as the operator's admission webhook does
var queryCheckBudget = 4 * time.Second

// serverQuery is one query of a document that OpenObserve's parse-only endpoints check; nothing is searched
type serverQuery struct {
	// path is the field a refusal is quoted under, a CRD spec path or a raw JSON path
	path   string
	promql bool
	text   string
	// streamType is the type SQL resolves its streams under, logs when unset
	streamType string
	// stream is the stream the document names for the query, the only one allowed to have no schema yet
	stream string
	// omitted is a query a partial raw file leaves out, which is neither refused as empty nor checked
	omitted bool
	// localOnly is refused when empty but never sent, as a time-slice aggregate other than PromQL is no full query
	localOnly bool
}

// queryRejection is OpenObserve's verdict that queries of a document are invalid; each entry is "path: message"
type queryRejection struct {
	label  string
	issues []string
}

func (e *queryRejection) Error() string {
	return fmt.Sprintf("OpenObserve says the query of %s is invalid: %s", e.label, strings.Join(e.issues, "; "))
}

// validateQueries checks the plan's new or changed queries once, before any check or write; an empty query and the server's
// 400 refuse, anything else is printed as a warning and the document goes on
func (p *planner) validateQueries(plan *objectPlan) error {
	// A document diff reports as unchanged sends no check, so a later schema change never fails an untouched object.
	if plan.exists && len(plan.diffs) == 0 {
		return nil
	}
	if blank := blankQueries(plan.queries); len(blank) > 0 {
		return fmt.Errorf("%s has an empty query, which OpenObserve cannot evaluate: %s", plan.label, strings.Join(blank, "; "))
	}
	if p.skipQueryChecks || len(plan.queries) == 0 {
		return nil
	}
	if on, err := readOnlyMode(); err != nil || on {
		if !p.readOnlyNoted {
			p.readOnlyNoted = true
			output.PrintWarning("queries are not checked with OpenObserve in read-only mode, since the checks are POST requests")
		}
		return nil
	}
	if p.checksUnanswered {
		output.PrintWarning(plan.label + ": its queries were not checked with OpenObserve: the server did not answer an earlier check")
		return nil
	}
	issues, warnings, silent := checkQueries(p.ctx, p.client, plan.queryOrg, plan.queries)
	p.checksUnanswered = silent
	for _, w := range warnings {
		output.PrintWarning(plan.label + ": " + w)
	}
	if len(issues) > 0 {
		return &queryRejection{label: plan.label, issues: issues}
	}
	return nil
}

// checkQueries checks each query within queryCheckBudget; after a check the server did not answer, the rest are not sent.
// silent is set when the first check sent got no answer, so the server is taken to be down for the rest of the run.
func checkQueries(ctx context.Context, c *openobserve.Client, org string, queries []serverQuery) (issues, warnings []string, silent bool) {
	ctx, cancel := context.WithTimeout(ctx, queryCheckBudget)
	defer cancel()
	unanswered, answered := false, false
	for _, q := range queries {
		// Only an omitted query reaches here empty, since validateQueries refused the others.
		if q.localOnly || strings.TrimSpace(q.text) == "" {
			continue
		}
		if unanswered {
			warnings = append(warnings, q.path+" was not checked with OpenObserve: the server did not answer an earlier check")
			continue
		}
		var err error
		if q.promql {
			err = c.CheckPromQL(ctx, org, q.text)
		} else {
			err = c.CheckSQL(ctx, org, q.streamType, q.text)
		}
		var rejected *openobserve.QueryRejectedError
		switch {
		case err == nil:
			answered = true
		case errors.As(err, &rejected) && noSchemaYet(q, rejected):
			answered = true
			warnings = append(warnings, fmt.Sprintf("%s was not checked: OpenObserve has no schema for stream '%s' yet", q.path, q.stream))
		case errors.As(err, &rejected):
			answered = true
			issues = append(issues, q.path+": "+rejected.Message)
		default:
			unanswered = noAnswer(err)
			silent = unanswered && !answered
			answered = answered || !unanswered
			warnings = append(warnings, fmt.Sprintf("%s was not checked with OpenObserve: %s", q.path, checkFailure(err)))
		}
	}
	return issues, warnings, silent
}

// noAnswer reports a check the server did not answer: a timeout or a connection failure, not a reply the client refused to read
func noAnswer(err error) bool {
	return openobserve.HTTPStatus(err) == 0 && !errors.Is(err, errRepeatedCredentials) && !errors.Is(err, openobserve.ErrResponseTooLarge)
}

// blankQueries are the queries of the document that are empty or only whitespace, each as "path is empty", refused as the
// operator's webhook refuses them
func blankQueries(queries []serverQuery) []string {
	var out []string
	for _, q := range queries {
		if !q.omitted && strings.TrimSpace(q.text) == "" {
			out = append(out, q.path+" is empty")
		}
	}
	return out
}

// noSchemaYet is the operator's rule for SQL over the document's own stream before its first ingest; any other stream the SQL
// names that the server cannot find is a mistake
func noSchemaYet(q serverQuery, rejected *openobserve.QueryRejectedError) bool {
	return !q.promql && rejected.Code == openobserve.ErrorCodeStreamNotFound && q.stream != "" && strings.EqualFold(rejected.Inner, q.stream)
}

// checkFailure says briefly why a check gave no verdict, without the server's reply body
func checkFailure(err error) string {
	switch code := openobserve.HTTPStatus(err); {
	case code == 404:
		return "the server has no such check (status 404), so it is probably older than it"
	case code == 401 || code == 403:
		return fmt.Sprintf("the server refused the check (status %d)", code)
	case code != 0:
		return fmt.Sprintf("the server answered status %d", code)
	case errors.Is(err, context.DeadlineExceeded):
		return "the server did not answer in time"
	case errors.Is(err, errRepeatedCredentials):
		return "the server reply repeated the request's credentials"
	}
	return "the server could not be reached: " + err.Error()
}

// changedQueries are the queries of the file that the server does not already hold unchanged, so an untouched query is not
// checked again
func changedQueries(file, server []serverQuery) []serverQuery {
	var out []serverQuery
	for _, q := range file {
		held := false
		for _, s := range server {
			if s == q {
				held = true
				break
			}
		}
		if !held {
			out = append(out, q)
		}
	}
	return out
}

// sqlQuery is a SQL query of a document; an unset stream type is the server's default, logs
func sqlQuery(path, text, streamType, stream string) serverQuery {
	if streamType == "" {
		streamType = "logs"
	}
	return serverQuery{path: path, text: text, streamType: streamType, stream: stream}
}

// alertSpecQueries are the SQL or PromQL an Alert's server-side evaluation runs
func alertSpecQueries(spec o2types.OpenObserveAlertSpec) []serverQuery {
	qc := spec.QueryCondition
	switch qc.Type {
	case "sql":
		return []serverQuery{sqlQuery("spec.queryCondition.sql", qc.SQL, spec.StreamType, spec.StreamName)}
	case "promql":
		return []serverQuery{{path: "spec.queryCondition.promql", promql: true, text: qc.PromQL}}
	}
	return nil
}

// alertBodyQueries are the queries of an alert in the server's JSON form, named by their CRD paths when crd is set
func alertBodyQueries(body map[string]interface{}, crd bool) []serverQuery {
	qc, _ := body["query_condition"].(map[string]interface{})
	kind, _ := qc["type"].(string)
	sqlPath, promqlPath := "query_condition.sql", "query_condition.promql"
	if crd {
		sqlPath, promqlPath = "spec.queryCondition.sql", "spec.queryCondition.promql"
	}
	switch kind {
	case "sql":
		text, set := qc["sql"].(string)
		streamType, _ := body["stream_type"].(string)
		stream, _ := body["stream_name"].(string)
		q := sqlQuery(sqlPath, text, streamType, stream)
		q.omitted = !set
		return []serverQuery{q}
	case "promql":
		text, set := qc["promql"].(string)
		return []serverQuery{{path: promqlPath, promql: true, text: text, omitted: !set}}
	}
	return nil
}

// sloSpecQueries are the dual-query SQL and the PromQL expressions of an SLO's count indicator, and its time-slice query, which
// is sent to parse_tree only in PromQL
func sloSpecQueries(spec o2types.OpenObserveSLOSpec) []serverQuery {
	if ts := spec.SLI.TimeSlice; ts != nil {
		promql := ts.QueryLanguage == "prom_ql"
		return []serverQuery{{path: "spec.sli.timeSlice.query", promql: promql, text: ts.Query, localOnly: !promql}}
	}
	count := spec.SLI.Count
	if count == nil {
		return nil
	}
	var out []serverQuery
	if q := count.DualQuery; q != nil {
		out = append(out,
			sqlQuery("spec.sli.count.dualQuery.good.sql", q.Good.SQL, q.Good.StreamType, q.Good.Stream),
			sqlQuery("spec.sli.count.dualQuery.total.sql", q.Total.SQL, q.Total.StreamType, q.Total.Stream))
	}
	if q := count.PromQL; q != nil {
		out = append(out,
			serverQuery{path: "spec.sli.count.promql.good", promql: true, text: q.Good},
			serverQuery{path: "spec.sli.count.promql.total", promql: true, text: q.Total})
	}
	return out
}

// sloBodyQueries are the queries of an SLO in the server's form, its sli_type and config, named by their CRD paths when crd is set
func sloBodyQueries(sliType string, config map[string]interface{}, crd bool) []serverQuery {
	if sliType == "time_slice" {
		// The operator refuses an empty time-slice query whatever its language.
		language, _ := config["query_language"].(string)
		text, set := config["query"].(string)
		path := "config.query"
		if crd {
			path = "spec.sli.timeSlice.query"
		}
		promql := language == "prom_ql"
		return []serverQuery{{path: path, promql: promql, text: text, localOnly: !promql, omitted: !set}}
	}
	source, _ := config["source"].(map[string]interface{})
	query, _ := source["query"].(map[string]interface{})
	mode, _ := source["mode"].(string)
	if sliType != "count" || query == nil {
		return nil
	}
	var out []serverQuery
	for _, side := range []string{"good", "total"} {
		switch mode {
		case "dual_query":
			q, _ := query[side].(map[string]interface{})
			text, set := q["sql"].(string)
			streamType, _ := q["stream_type"].(string)
			stream, _ := q["stream"].(string)
			path := "config.source.query." + side + ".sql"
			if crd {
				path = "spec.sli.count.dualQuery." + side + ".sql"
			}
			sq := sqlQuery(path, text, streamType, stream)
			sq.omitted = !set
			out = append(out, sq)
		case "prom_ql":
			text, set := query[side].(string)
			path := "config.source.query." + side
			if crd {
				path = "spec.sli.count.promql." + side
			}
			out = append(out, serverQuery{path: path, promql: true, text: text, omitted: !set})
		}
	}
	return out
}

// storedSLOQueries are the queries of a stored SLO, named by their CRD paths when crd is set
func storedSLOQueries(slo *openobserve.SLO, crd bool) []serverQuery {
	var config map[string]interface{}
	if slo == nil || json.Unmarshal(slo.Config, &config) != nil {
		return nil
	}
	return sloBodyQueries(slo.SliType, config, crd)
}

// withStoredAlertQuery is a raw alert body with the query fields it leaves out taken from the stored alert, since a raw diff
// compares only the fields a file sets and the query check must judge the same alert
func withStoredAlertQuery(body, stored map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(body))
	for k, v := range body {
		out[k] = v
	}
	for _, k := range []string{"stream_name", "stream_type"} {
		if _, set := out[k]; !set {
			out[k] = stored[k]
		}
	}
	fileQC, fileSet := body["query_condition"].(map[string]interface{})
	storedQC, _ := stored["query_condition"].(map[string]interface{})
	if !fileSet {
		if _, present := body["query_condition"]; !present {
			out["query_condition"] = storedQC
		}
		return out
	}
	qc := make(map[string]interface{}, len(fileQC))
	for k, v := range fileQC {
		qc[k] = v
	}
	for _, k := range []string{"type", "sql", "promql"} {
		if _, set := qc[k]; !set {
			qc[k] = storedQC[k]
		}
	}
	out["query_condition"] = qc
	return out
}

// rawSLOQueries are the queries of a raw SLO file body
func rawSLOQueries(body map[string]interface{}) []serverQuery {
	sliType, _ := body["sli_type"].(string)
	config, _ := body["config"].(map[string]interface{})
	return sloBodyQueries(sliType, config, false)
}
