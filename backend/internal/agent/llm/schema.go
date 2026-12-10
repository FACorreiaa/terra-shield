package llm

// Schema is the one tool-input dialect every adapter renders (ADR 40). It
// is the common subset of Anthropic strict tools, OpenAI strict function
// calling and Gemini's OpenAPI schema:
//   - objects list properties in order, and every property is required;
//     an optional one is Nullable, and the model sends null for "unset";
//   - objects never allow extra properties;
//   - no numeric or length bounds: the server validates those with the
//     same parsers the HTTP API uses, and answers a bad value with an
//     error result the model can correct.
type Schema struct {
	Type        string // "object", "string", "number", "integer", "boolean", "array"
	Description string
	Enum        []string // strings only
	Items       *Schema  // arrays
	Properties  []Property
	Nullable    bool
}

// Property is one named field of an object.
type Property struct {
	Name   string
	Schema Schema
}

// Object is an object schema.
func Object(props ...Property) Schema { return Schema{Type: "object", Properties: props} }

// Field is a property.
func Field(name string, s Schema) Property { return Property{Name: name, Schema: s} }

// String is a string schema.
func String(desc string, enum ...string) Schema {
	return Schema{Type: "string", Description: desc, Enum: enum}
}

// Number is a number schema.
func Number(desc string) Schema { return Schema{Type: "number", Description: desc} }

// Integer is an integer schema.
func Integer(desc string) Schema { return Schema{Type: "integer", Description: desc} }

// Boolean is a boolean schema.
func Boolean(desc string) Schema { return Schema{Type: "boolean", Description: desc} }

// Array is an array schema.
func Array(desc string, items Schema) Schema {
	return Schema{Type: "array", Description: desc, Items: &items}
}

// Optional marks a schema nullable.
func Optional(s Schema) Schema {
	s.Nullable = true
	return s
}

// JSONSchema renders the dialect as JSON Schema, as Anthropic and OpenAI
// strict tools take it: a nullable value is anyOf the value and null, which
// both accept with enums.
func (s *Schema) JSONSchema() map[string]any {
	m := map[string]any{"type": s.Type}
	if s.Description != "" {
		m["description"] = s.Description
	}
	if len(s.Enum) > 0 {
		m["enum"] = s.Enum
	}
	if s.Items != nil {
		m["items"] = s.Items.JSONSchema()
	}
	if s.Type == "object" {
		props := make(map[string]any, len(s.Properties))
		required := make([]string, 0, len(s.Properties))
		for i := range s.Properties {
			p := &s.Properties[i]
			props[p.Name] = p.Schema.JSONSchema()
			required = append(required, p.Name)
		}
		m["properties"] = props
		m["required"] = required
		m["additionalProperties"] = false
	}
	if s.Nullable {
		inner := m
		desc, hasDesc := inner["description"]
		delete(inner, "description")
		out := map[string]any{"anyOf": []any{inner, map[string]any{"type": "null"}}}
		if hasDesc {
			out["description"] = desc
		}
		return out
	}
	return m
}

// Plain renders the dialect as JSON Schema without unions: a nullable
// property is left out of required, and is otherwise unmarked. Anthropic's
// non-strict tools and MCP clients take it.
func (s *Schema) Plain() map[string]any {
	m := map[string]any{"type": s.Type}
	if s.Description != "" {
		m["description"] = s.Description
	}
	if len(s.Enum) > 0 {
		m["enum"] = s.Enum
	}
	if s.Items != nil {
		m["items"] = s.Items.Plain()
	}
	if s.Type == "object" {
		props := make(map[string]any, len(s.Properties))
		var required []string
		for i := range s.Properties {
			p := &s.Properties[i]
			props[p.Name] = p.Schema.Plain()
			if !p.Schema.Nullable {
				required = append(required, p.Name)
			}
		}
		m["properties"] = props
		if len(required) > 0 {
			m["required"] = required
		}
		m["additionalProperties"] = false
	}
	return m
}
