# Dashboard examples

A dashboard CRD holds an OpenObserve dashboard definition in `spec.dashboard`
and places it in the folder `spec.folderName`. The examples use dashboard schema
version 8. `raw/dashboard.json` is a dashboard as raw API JSON: the object under
`spec.dashboard`, with `title` and `description` inside it.

## Before you create one

The streams the panels and variables query. A `query_values` variable whose
stream or field does not exist cannot load its values in OpenObserve.

## Files

All CRD examples go in the `default` folder.

| File | Title | Contents |
|------|-------|----------|
| `dashboard1.yaml` | `Dashboard1` | 3 tabs, no panels |
| `dashboard2.yaml` | `Dashboard2` | 3 tabs, one area chart each |
| `dashboard3.yaml` | `Dashboard3` | 3 tabs, an area and a bar chart each |
| `dashboard4.yaml` | `Dashboard4` | 4 tabs covering every panel type |
| `dashboardWithVariables.yaml` | `DashboardWithVariables` | `query_values`, `constant`, `textbox` and `custom` variables |
| `raw/dashboard.json` | `Error rate (raw API example)` | one tab, one area chart on the `default` stream |

Dashboards are addressed by their numeric ID, which `create` prints and
`list` shows:

```bash
o2 create dashboard -f examples/dashboards/dashboard2.yaml --crd --folder team-a
o2 create dashboard -f examples/dashboards/raw/dashboard.json
o2 list dashboard --folder team-a
o2 get dashboard 7417863561566760960
o2 update dashboard 7417863561566760960 -f examples/dashboards/dashboard2.yaml --crd
o2 delete dashboard 7417863561566760960
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  namespace: o2operator
spec:
  configRef:                   # read by the operator; the CLI ignores it
    name: openobserve-account
  title: "My Dashboard"        # unique within the organization and folder
  description: "Description"   # optional
  org: "default"               # optional; --org wins, then this, then the profile
  folderName: "default"        # optional; created if missing
  dashboard:
    version: 8
    tabs:
      - tabId: "default"
        name: "Main"
        panels:
          - id: panel_001
            type: area
            title: "Panel Title"
            description: ""
            config: {}
            queryType: sql
            queries:
              - query: "SELECT ..."
                fields: {}
                config: {}
                joins: []
            layout: {}
            htmlContent: ""
            markdownContent: ""
            customChartContent: ""
    variables: {}
    defaultDatetimeDuration: {}
```

## What OpenObserve expects

- `title` and `dashboard` are set, and there is at least one tab.
- Each tab has `tabId` and `name`.
- Each panel has `id`, `type`, `title`, `description`, `config`, `queryType`,
  `queries`, `layout`, `htmlContent`, `markdownContent` and `customChartContent`.
- Each variable has `type` and `name`; a `query_values` variable needs
  `query_data` with `stream`, `field` and `stream_type`.

Queries are not run when the dashboard is saved; check them in the OpenObserve
UI first.

## Panel and variable types

Panel types: `area`, `area-stacked`, `line`, `bar`, `h-bar`, `stacked`,
`h-stacked`, `pie`, `donut`, `metric`, `gauge`, `table`, `heatmap`, `geomap`,
`maps`, `sankey`, `scatter`, `html`, `markdown`, `custom_chart`.
`dashboard4.yaml` has one of each.

Variable types: `query_values` (values from a query), `constant`, `textbox`
and `custom` (fixed options).

## Behaviour

- `--folder` on `create dashboard` takes a folder name or ID, and creates a
  missing folder by name. Without it, a CRD file's `folderName` is used, and a
  raw file goes to the folder in its `folder_id`, or `default`.
- `o2 update dashboard <id>` updates the dashboard in place and keeps its ID.
  When the file's `folderName` names another folder, the dashboard is moved
  there; that folder must already exist.
- `o2 delete dashboard -f <file>` deletes every dashboard with the file's title
  in the file's folder, which also removes duplicates created by hand.
- Quote YAML keys such as `"x"`, `"y"` and `"z"`; unquoted `y` can be read as a
  boolean by some YAML parsers.
- A variable that fails in OpenObserve usually names a stream or field that does
  not exist; try a `constant` or `textbox` variable to isolate it.
