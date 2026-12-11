// Package render evaluates kro ResourceGraphDefinitions offline: it parses an
// RGD, applies SimpleSchema defaults to an instance, and renders the resource
// templates by evaluating their CEL expressions, so RGDs can be unit tested
// without a cluster.
package render

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"sigs.k8s.io/yaml"
)

// Resource is one entry of an RGD's spec.resources list.
type Resource struct {
	ID          string   `json:"id"`
	IncludeWhen []string `json:"includeWhen,omitempty"`
	// ForEach makes the resource a collection: one object per element of the
	// list expression, with the element bound to the iterator name. kro allows
	// several iterators (cartesian product); entries are {name: "${expr}"}.
	ForEach  []map[string]string `json:"forEach,omitempty"`
	Template map[string]any      `json:"template"`
}

// Iterators returns the forEach iterator names and expressions in order.
func (r Resource) Iterators() (names, exprs []string, err error) {
	for _, entry := range r.ForEach {
		if len(entry) != 1 {
			return nil, nil, fmt.Errorf("forEach entry must have exactly one iterator, got %d", len(entry))
		}
		for name, expr := range entry {
			names = append(names, name)
			exprs = append(exprs, expr)
		}
	}
	return names, exprs, nil
}

// RGD is the part of a ResourceGraphDefinition the renderer needs.
type RGD struct {
	Name       string
	Kind       string
	SchemaSpec map[string]any
	Status     map[string]any
	Resources  []Resource
}

type rawRGD struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Schema struct {
			Kind   string         `json:"kind"`
			Spec   map[string]any `json:"spec"`
			Status map[string]any `json:"status"`
		} `json:"schema"`
		Resources []Resource `json:"resources"`
	} `json:"spec"`
}

// ParseRGD parses a ResourceGraphDefinition manifest.
func ParseRGD(data []byte) (*RGD, error) {
	var raw rawRGD
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse rgd: %w", err)
	}
	if raw.Spec.Schema.Kind == "" {
		return nil, fmt.Errorf("parse rgd %q: spec.schema.kind is empty", raw.Metadata.Name)
	}
	return &RGD{
		Name:       raw.Metadata.Name,
		Kind:       raw.Spec.Schema.Kind,
		SchemaSpec: raw.Spec.Schema.Spec,
		Status:     raw.Spec.Schema.Status,
		Resources:  raw.Spec.Resources,
	}, nil
}

// LoadRGD reads and parses an RGD file.
func LoadRGD(path string) (*RGD, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load rgd: %w", err)
	}
	return ParseRGD(data)
}

var defaultRe = regexp.MustCompile(`\|\s*default=(.*)$`)

// Defaults extracts the SimpleSchema defaults ("type | default=<json>") from a
// schema spec into a nested map. Fields without a default are omitted.
func Defaults(schema map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, node := range schema {
		switch v := node.(type) {
		case string:
			m := defaultRe.FindStringSubmatch(v)
			if m == nil {
				continue
			}
			var val any
			if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &val); err != nil {
				return nil, fmt.Errorf("default of %q is not valid JSON (%q): %w", key, m[1], err)
			}
			out[key] = val
		case map[string]any:
			nested, err := Defaults(v)
			if err != nil {
				return nil, err
			}
			if len(nested) > 0 {
				out[key] = nested
			}
		}
	}
	return out, nil
}

// MergeMaps deep-merges override into base and returns a new map. Maps are
// merged recursively; every other value in override replaces the base value.
func MergeMaps(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		bm, bok := out[k].(map[string]any)
		om, ook := v.(map[string]any)
		if bok && ook {
			out[k] = MergeMaps(bm, om)
			continue
		}
		out[k] = v
	}
	return out
}
