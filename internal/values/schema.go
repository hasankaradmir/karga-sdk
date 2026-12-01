package values

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaURL = "karga:///values.schema.json"

// noLoader refuses every external $ref, so a package schema cannot read host files or the network.
type noLoader struct{}

func (noLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema references are not allowed: %s", url)
}

// Validate checks vals against a JSON Schema. A nil or empty schema accepts everything.
// strict closes every object schema that lists properties but says nothing about additionalProperties.
func Validate(schema []byte, vals map[string]any, strict bool) error {
	if len(bytes.TrimSpace(schema)) == 0 {
		return nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return fmt.Errorf("values.schema.json: %w", err)
	}
	if strict {
		closeObjects(doc)
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(noLoader{})
	if err := c.AddResource(schemaURL, doc); err != nil {
		return fmt.Errorf("values.schema.json: %w", err)
	}
	sch, err := c.Compile(schemaURL)
	if err != nil {
		return fmt.Errorf("values.schema.json: %w", err)
	}

	raw, err := json.Marshal(vals)
	if err != nil {
		return fmt.Errorf("values are not JSON-compatible: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if err := sch.Validate(inst); err != nil {
		// Drop the "validation failed with 'karga:///…'" header line; keep the per-path lines.
		msg := err.Error()
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return fmt.Errorf("values do not match values.schema.json:\n%s", msg)
	}
	return nil
}

// subschemas calls fn with every subschema of the schema object m. step is the instance the
// subschema applies to, relative to m's: "" the same instance, Any every key or element, or a
// property name. instance is false for subschemas that apply to no instance by themselves
// (definitions, property names). Both walks of a schema use it, so they see the same keywords.
func subschemas(m map[string]any, fn func(sub any, step string, instance bool)) {
	if props, ok := m["properties"].(map[string]any); ok {
		for name, sub := range props {
			fn(sub, name, true)
		}
	}
	for _, k := range subschemaKeywords {
		for _, key := range k.keys {
			k.walk(m[key], func(sub any) { fn(sub, k.step, k.instance) })
		}
	}
}

// subschemaKeywords are the keywords holding subschemas besides properties, in the order
// subschemas walks them: how each holds them, the instance they apply to (step) and whether they
// apply to one by themselves.
var subschemaKeywords = []struct {
	keys     []string
	walk     func(v any, f func(any))
	step     string
	instance bool
}{
	{[]string{"patternProperties"}, eachInMap, Any, true}, // patterns are not evaluated: this may mask more than needed, never less
	{[]string{"additionalProperties", "unevaluatedProperties", "additionalItems", "unevaluatedItems", "contains"}, itself, Any, true},
	// items is a schema, or a list of them (draft 4 to 2019-09); prefixItems is a list.
	{[]string{"items", "prefixItems"}, eachOrItself, Any, true},
	{[]string{"allOf", "anyOf", "oneOf"}, eachInList, "", true},
	{[]string{"if", "then", "else", "not"}, itself, "", true},
	// dependencies (draft 7) maps a property to a schema or to a list of names.
	{[]string{"dependentSchemas", "dependencies"}, eachInMap, "", true},
	{[]string{"$defs", "definitions"}, eachInMap, "", false},
	{[]string{"propertyNames"}, itself, "", false},
}

// itself calls f with v, whatever it is (nil when the keyword is missing).
func itself(v any, f func(any)) { f(v) }

// eachInMap calls f with every value of v, if it is a map.
func eachInMap(v any, f func(any)) {
	if subs, ok := v.(map[string]any); ok {
		for _, sub := range subs {
			f(sub)
		}
	}
}

// eachInList calls f with every element of v, if it is a list.
func eachInList(v any, f func(any)) {
	if arr, ok := v.([]any); ok {
		for _, sub := range arr {
			f(sub)
		}
	}
}

// eachOrItself calls f with every element of v if it is a list, else with v.
func eachOrItself(v any, f func(any)) {
	if _, ok := v.([]any); ok {
		eachInList(v, f)
		return
	}
	f(v)
}

// closeObjects walks schema keywords (not arbitrary keys, so a property named "properties" is safe).
// shortcut: like any additionalProperties-based strict mode, it rejects valid input split across allOf branches.
func closeObjects(node any) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if _, hasProps := m["properties"]; hasProps {
		if _, set := m["additionalProperties"]; !set {
			m["additionalProperties"] = false
		}
	}
	subschemas(m, func(sub any, _ string, _ bool) { closeObjects(sub) })
}
