# Dashboard examples

A `Dashboard` holds an OpenObserve dashboard definition in `spec.dashboard` and
places it in a folder. The examples use dashboard schema version 8.

## Before you apply

- A `Config` named `openobserve-account` in namespace `o2operator` that is
  Ready, for organization `default`. The webhook rejects a dashboard while its
  `Config` is not Ready. See [configs](../configs/).
- The streams the panels and variables query. A `query_values` variable whose
  stream or field does not exist cannot load its values in OpenObserve.

## Files

All examples go in the `default` folder.

| File | Title | Contents |
|------|-------|----------|
| `dashboard1.yaml` | `Dashboard1` | 3 tabs, no panels |
| `dashboard2.yaml` | `Dashboard2` | 3 tabs, one area chart each |
| `dashboard3.yaml` | `Dashboard3` | 3 tabs, an area and a bar chart each |
| `dashboard4.yaml` | `Dashboard4` | 4 tabs covering every panel type |
| `dashboardWithVariables.yaml` | `DashboardWithVariables` | `query_values`, `constant`, `textbox` and `custom` variables |

```bash
kubectl apply -f examples/dashboards/dashboard2.yaml
kubectl -n o2operator get dashboards.openobserve.ai
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Dashboard
metadata:
  name: my-dashboard
  namespace: o2operator
spec:
  configRef:
    name: openobserve-account
  title: "My Dashboard"        # unique within the organization and folder
  description: "Description"   # optional
  org: "default"               # optional; defaults to the Config's organization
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

## What the webhook checks

- `title` and `dashboard` are set, and there is at least one tab.
- Each tab has `tabId` and `name`.
- Each panel has `id`, `type`, `title`, `description`, `config`, `queryType`,
  `queries`, `layout`, `htmlContent`, `markdownContent` and `customChartContent`.
- Each variable has `type` and `name`; a `query_values` variable needs
  `query_data` with `stream`, `field` and `stream_type`.

Queries are not run at admission; check them in the OpenObserve UI first.

## Panel and variable types

Panel types: `area`, `area-stacked`, `line`, `bar`, `h-bar`, `stacked`,
`h-stacked`, `pie`, `donut`, `metric`, `gauge`, `table`, `heatmap`, `geomap`,
`maps`, `sankey`, `scatter`, `html`, `markdown`, `custom_chart`.
`dashboard4.yaml` has one of each.

Variable types: `query_values` (values from a query), `constant`, `textbox`
and `custom` (fixed options).

## Behaviour

- On create, a dashboard with the same title in the target folder is adopted
  rather than duplicated.
- Updates keep the dashboard's ID. Changing `folderName` moves it to the new folder.
- Deleting the resource deletes every dashboard with that title in its folder,
  which also removes duplicates created by hand.
- Quote YAML keys such as `"x"`, `"y"` and `"z"`; unquoted `y` can be read as a
  boolean by some YAML parsers.

## Troubleshooting

```bash
kubectl -n o2operator describe dashboards.openobserve.ai <name>
kubectl -n o2operator logs deployment/openobserve-operator | grep <name>
```

- A variable that fails in OpenObserve usually names a stream or field that does
  not exist; try a `constant` or `textbox` variable to isolate it.
- For stuck deletions, see [Troubleshooting](../../docs/operator/TROUBLESHOOTING.md#a-deletion-is-stuck).
