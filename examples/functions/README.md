# Function examples

A `Function` is a VRL (Vector Remap Language) function in OpenObserve. Pipelines
use functions by name in their `function` nodes.

## Before you apply

A `Config` named `openobserve-account` in namespace `o2operator` that is Ready,
for organization `default`. See [configs](../configs/).

## Files

| File | Name in OpenObserve | Shows |
|------|---------------------|-------|
| `basic-function.yaml` | `basic_transformation` | Adding fields; used by the pipeline examples |
| `function-with-test.yaml` | `tested_function` | A test run on sample events before the function is stored |
| `function-with-json-events.yaml` | `json_events_function`, `generated_test_function`, `complex_json_function` | Test events given as YAML objects and as JSON strings |
| `advanced-k8s-function.yaml` | `k8s_log_processor` | Kubernetes log enrichment and cleanup |
| `function-test-failure-example.yaml` | `test_failure_demo` | A failing test: the webhook rejects this file on purpose |

```bash
kubectl apply -f examples/functions/basic-function.yaml
kubectl -n o2operator get functions.openobserve.ai
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Function
metadata:
  name: my-function
  namespace: o2operator
spec:
  configRef:
    name: openobserve-account
  name: my_function            # name in OpenObserve; cannot be changed later
  org: default                 # optional; defaults to the Config's organization
  function: |
    .processed_by = "k8s-operator"
    .
  test:                        # optional
    enabled: true
    events:
      - level: info
        message: test message
```

`spec.name` is immutable; to rename a function, create a new resource and
delete the old one.

## Testing

With `test.enabled: true`, the webhook sends the function and `test.events` to
OpenObserve's function test API before the resource is stored. If OpenObserve
reports an error, the resource is rejected with `FUNCTION TEST FAILED` and the
error. The test checks that the function runs; it does not compare the output
with expected values. If OpenObserve cannot be reached, the test is skipped.

Each event is a YAML object or a string containing JSON. The result is recorded
in `status.testResults`.

## VRL Language Features

### 1. Field Operations

```vrl
# Add new fields
.new_field = "value"
.timestamp = now()

# Modify existing fields
.level = upcase(.level)

# Delete fields
del(.unwanted_field)

# Rename fields
.new_name = del(.old_name)
```

### 2. Conditional Logic

```vrl
# If statements
if .status_code >= 500 {
    .severity = "critical"
} else if .status_code >= 400 {
    .severity = "warning"
} else {
    .severity = "info"
}

# Conditional assignment
.environment = if .namespace == "prod" { "production" } else { "development" }
```

### 3. String Operations

```vrl
# String manipulation
.uppercased = upcase(.message)
.lowercased = downcase(.message)
.trimmed = trim(.message)

# Pattern matching
.contains_error = contains(.message, "error")
.matches_pattern = match(.message, r'^ERROR:.*')

# String splitting
.parts = split(.path, "/")
.service = split(.deployment, "-")[0] ?? "unknown"
```

### 4. JSON Parsing

```vrl
# Parse JSON
parsed, err = parse_json(.body)
if err == null {
    .parsed_body = parsed
}

# Access nested JSON
if exists(.parsed_body.user.id) {
    .user_id = .parsed_body.user.id
}
```

### 5. Data Type Conversion

```vrl
# Type conversions
.int_value = to_int(.string_value) ?? 0
.float_value = to_float(.string_value) ?? 0.0
.string_value = to_string(.numeric_value)
.bool_value = to_bool(.string_value) ?? false
```

### 6. Error Handling

```vrl
# Safe parsing with error handling
result, err = parse_json(.json_string)
if err != null {
    .parse_error = err
    .valid_json = false
} else {
    .data = result
    .valid_json = true
}
```

## Common Use Cases

### 1. Log Level Normalization

```vrl
# Normalize different log level formats
.normalized_level = if contains(downcase(.level ?? ""), "err") {
    "ERROR"
} else if contains(downcase(.level ?? ""), "warn") {
    "WARNING"
} else if contains(downcase(.level ?? ""), "info") {
    "INFO"
} else if contains(downcase(.level ?? ""), "debug") {
    "DEBUG"
} else {
    "UNKNOWN"
}
```

### 2. Kubernetes Metadata Enrichment

```vrl
# Extract service from deployment name
if exists(.k8s_deployment_name) {
    .service = split(.k8s_deployment_name, "-")[0] ?? "unknown"

    # Derive environment from namespace
    .environment = if .k8s_namespace_name == "production" {
        "prod"
    } else if .k8s_namespace_name == "staging" {
        "staging"
    } else {
        "dev"
    }
}
```

### 3. Sensitive Data Masking

```vrl
# Mask email addresses
if exists(.email) {
    parts = split(.email, "@")
    if length(parts) == 2 {
        .email = slice(parts[0], 0, 3) + "***@" + parts[1]
    }
}

# Remove sensitive fields
del(.password)
del(.api_key)
del(.ssn)
```

### 4. Metric Calculation

```vrl
# Calculate request duration
if exists(.start_time) && exists(.end_time) {
    .duration_ms = to_int(.end_time) - to_int(.start_time)

    # Add performance category
    .performance = if .duration_ms < 100 {
        "fast"
    } else if .duration_ms < 1000 {
        "normal"
    } else {
        "slow"
    }
}
```

### 5. Error Detection

```vrl
# Flag errors based on multiple indicators
.is_error = false

# Check status code
if exists(.status_code) && to_int(.status_code) ?? 0 >= 400 {
    .is_error = true
}

# Check log level
if exists(.level) && downcase(.level) == "error" {
    .is_error = true
}

# Check message content
if exists(.message) {
    search_text = downcase(.message)
    if contains(search_text, "error") ||
       contains(search_text, "exception") ||
       contains(search_text, "failed") {
        .is_error = true
    }
}
```


## Using a function in a pipeline

Reference the function's `spec.name` from a `function` node; the webhook
rejects a pipeline that names a function OpenObserve does not have.

```yaml
nodes:
  - id: enrich
    type: function
    name: Enrich
    config:
      function: basic_transformation
      after_flatten: false
      num_args: 0
```

See [pipelines](../pipelines/).

## Deleting

A function cannot be deleted while OpenObserve reports pipelines using it
(`status.dependencies`). Delete those pipelines first.

## Common patterns

```vrl
# Defaults for missing fields
.level = .level ?? "info"

# Act only when a field exists
if exists(.kubernetes.pod_name) {
    .pod = .kubernetes.pod_name
}

# Remove internal fields
del(._internal)
```

## VRL functions used in the examples

| Function | Example |
|----------|---------|
| `now()` | `.timestamp = now()` |
| `exists()` | `if exists(.field) { ... }` |
| `del()` | `del(.unwanted)` |
| `parse_json()` | `data, err = parse_json(.json)` |
| `contains()` | `contains(.msg, "error")` |
| `split()` | `split(.path, "/")` |
| `upcase()`, `downcase()` | `upcase(.level)` |
| `to_int()`, `to_string()` | `to_int(.count)` |
| `length()` | `length(.array)` |
| `encode_json()` | `encode_json(.)` |

The VRL reference is at [vector.dev](https://vector.dev/docs/reference/vrl/).
Try a function in the OpenObserve UI before adding it here.
