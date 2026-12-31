package commands

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

func TestYAMLDiagnosticTaggedScalarLocation(t *testing.T) {
	data := []byte("first: !!bool yes\nsecond: !!int invalid\n")
	var target map[string]interface{}
	err := k8syaml.UnmarshalStrict(data, &target)
	if err == nil {
		t.Fatal("invalid YAML unexpectedly accepted")
	}
	got := yamlStrictFileError("manifest.yaml", data, err, nil).Error()
	if !strings.Contains(got, "document 1, line 2:") || strings.Contains(got, "invalid") || strings.Contains(got, "yes") {
		t.Fatalf("want the invalid second tag, without values: %s", got)
	}
	// Native YAML v3 rejects the earlier bool tag; its diagnostic must remain accurate.
	err = yaml.Unmarshal(data, &target)
	if err == nil {
		t.Fatal("invalid YAML unexpectedly accepted by v3")
	}
	got = yamlFileError("manifest.yaml", data, err).Error()
	if !strings.Contains(got, "document 1, line 1:") || strings.Contains(got, "yes") {
		t.Fatalf("want the invalid first tag, without values: %s", got)
	}
}

func TestYAMLDiagnosticTypeErrorClassification(t *testing.T) {
	// Decoder failures may include user-controlled text. Only the diagnostic's
	// own prefix may identify a duplicate key.
	got := yamlTypeErrors("  line 2: cannot unmarshal !!str `x already set in map` into int").Error()
	if !strings.Contains(got, "line 2: a value does not have the type") || strings.Contains(got, "already set in map") {
		t.Fatalf("want type error without value, got %s", got)
	}
	for _, decode := range []func([]byte, interface{}) error{yaml.Unmarshal, func(b []byte, v interface{}) error { return k8syaml.UnmarshalStrict(b, v) }} {
		var target map[string]interface{}
		err := decode([]byte("example: 1\nexample: 2\n"), &target)
		if err == nil {
			t.Fatal("duplicate key unexpectedly accepted")
		}
		got := yamlValueFreeError(err).Error()
		if !strings.Contains(got, "line 2: a key appears twice in one map") || strings.Contains(got, "example") {
			t.Fatalf("want duplicate-key diagnostic without key, got %s", got)
		}
	}
}

func TestYAMLDiagnosticIntegerRange(t *testing.T) {
	var target struct {
		Signed   int8  `json:"signed"`
		Unsigned uint8 `json:"unsigned"`
	}
	for _, input := range []string{"signed: 128", "signed: -129", "unsigned: 256", "unsigned: -1"} {
		err := k8syaml.UnmarshalStrict([]byte(input), &target)
		if err == nil {
			t.Fatalf("out-of-range value was accepted: %s", input)
		}
		got := yamlValueFreeError(err).Error()
		if !strings.Contains(got, "range") || strings.Contains(got, strings.Split(input, ": ")[1]) {
			t.Fatalf("want range-aware error without value: %s", got)
		}
	}
}

func TestKubernetesYAMLDiagnosticViaFileParser(t *testing.T) {
	for _, first := range []string{"!!bool yes", "!!float .nan"} {
		data := "first: " + first + "\nsecond: !!int invalid\n"
		_, err := readJSONObject(writeFile(t, "manifest.yaml", data))
		if err == nil || !strings.Contains(err.Error(), "document 1, line 2:") || strings.Contains(err.Error(), "invalid") {
			t.Fatalf("want second tag error, got %v", err)
		}
	}
}

func TestYAMLDiagnosticNonIntegerTypeMismatch(t *testing.T) {
	var target struct {
		Count int8 `json:"count"`
	}
	for _, input := range []string{"count: 1.5", "count: 123456789012345.5", "count: text"} {
		err := k8syaml.UnmarshalStrict([]byte(input), &target)
		if err == nil {
			t.Fatalf("invalid integer accepted: %s", input)
		}
		got := yamlValueFreeError(err).Error()
		if !strings.Contains(got, "whole number") || strings.Contains(got, "range") || strings.Contains(got, strings.Split(input, ": ")[1]) {
			t.Fatalf("want a type error, not an overflow or original value: %s", got)
		}
	}
}
