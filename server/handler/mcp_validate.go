package handler

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// validateMCPArguments enforces the advertised schema before any handler is called.
func validateMCPArguments(tools []gin.H, name string, args map[string]json.RawMessage) string {
	for _, tool := range tools {
		if tool["name"] != name {
			continue
		}
		schema := tool["inputSchema"].(gin.H)
		props := schema["properties"].(gin.H)
		for _, key := range schema["required"].([]string) {
			if _, ok := args[key]; !ok {
				return "Missing required argument: " + key
			}
		}
		for key, raw := range args {
			prop, ok := props[key]
			if !ok {
				return "Unknown argument: " + key
			}
			if string(raw) == "null" {
				return "Null argument: " + key
			}
			if msg := validateMCPValue(prop, raw, key); msg != "" {
				return msg
			}
		}
		return ""
	}
	return "Unknown or disabled tool"
}

func validateMCPValue(propAny any, raw json.RawMessage, key string) string {
	prop, ok := propAny.(gin.H)
	if !ok {
		return "Invalid schema for: " + key
	}
	typ, _ := prop["type"].(string)
	switch typ {
	case "string":
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return "Expected string: " + key
		}
		if maxLen, ok := prop["maxLength"].(int); ok && utf8.RuneCountInString(value) > maxLen {
			return "String too long: " + key
		}
		if enumVals, ok := prop["enum"].([]string); ok {
			valid := false
			for _, allowed := range enumVals {
				if value == allowed {
					valid = true
					break
				}
			}
			if !valid {
				return "Invalid value for: " + key
			}
		}
	case "integer":
		var value int64
		if json.Unmarshal(raw, &value) != nil {
			return "Expected integer: " + key
		}
		if min, ok := toInt64(prop["minimum"]); ok && value < min {
			return "Integer below minimum: " + key
		}
		if max, ok := toInt64(prop["maximum"]); ok && value > max {
			return "Integer above maximum: " + key
		}
	case "array":
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return "Expected array: " + key
		}
		if min, ok := toInt64(prop["minItems"]); ok && int64(len(items)) < min {
			return "Array too short: " + key
		}
		if max, ok := toInt64(prop["maxItems"]); ok && int64(len(items)) > max {
			return "Array too long: " + key
		}
		for _, item := range items {
			if string(item) == "null" {
				return "Null array item: " + key
			}
			if msg := validateMCPValue(prop["items"], item, key); msg != "" {
				return msg
			}
		}
	case "boolean":
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return "Expected boolean: " + key
		}
	default:
		return "Unsupported argument type: " + key
	}
	return ""
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	default:
		return 0, false
	}
}
