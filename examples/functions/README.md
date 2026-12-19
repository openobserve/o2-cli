# Function examples

A `Function` is a VRL (Vector Remap Language) function in OpenObserve. Pipelines
use functions by name in their `function` nodes.

## Files

| File | Name in OpenObserve | Shows |
|------|---------------------|-------|
| `basic-function.yaml` | `basic_transformation` | Adding fields; used by the pipeline examples |
| `function-with-test.yaml` | `tested_function` | A function with sample events in `test` |
| `function-with-json-events.yaml` | `json_events_function` (first of three documents) | Test events given as YAML objects and as JSON strings |
| `advanced-k8s-function.yaml` | `k8s_log_processor` | Kubernetes log enrichment and cleanup |
| `raw/basic-function.json` | `add_environment_raw` | The raw API JSON format |

The CLI reads only the first document of a multi-document file, and does not run
the `test` section: use `o2 function test` with an events file for that.

```bash
o2 create function -f examples/functions/basic-function.yaml --crd
o2 create function -f examples/functions/raw/basic-function.json
o2 list function
o2 get function basic_transformation
echo '[{"message":"hello"}]' > events.json
o2 function test basic_transformation --test-file events.json
o2 update function -f examples/functions/basic-function.yaml --crd
o2 delete function basic_transformation
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Function
metadata:
  name: my-function
  namespace: o2operator
spec:
  configRef:                   # read by the operator; the CLI ignores it
    name: openobserve-account
  name: my_function            # name in OpenObserve
  org: default                 # optional; --org wins, then this, then the profile
  function: |
    .processed_by = "o2"
    .
  test:                        # used by the operator only
    enabled: true
    events:
      - level: info
        message: test message
```

`o2 update function` finds the function by `spec.name`.

## Testing

`o2 function test <name> --test-file events.json` runs a saved function against
the events in the file (a JSON array of objects, or one object) and reports an
error per event. It checks that the function runs; it does not compare the
output with expected values.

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

Reference the function's name from a `function` node. Create the function
first: OpenObserve refuses a pipeline that names a function it does not have.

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

A function cannot be deleted while pipelines use it. `o2 delete function`
names those pipelines in its error; delete or change them first.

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
