// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"fmt"
	"strconv"
)

// setNested stores value under the path of keys, creating tables as needed.
func setNested(doc map[string]any, path []string, value any) {
	for _, part := range path[:len(path)-1] {
		next, ok := doc[part].(map[string]any)
		if !ok {
			next = make(map[string]any)
			doc[part] = next
		}

		doc = next
	}

	doc[path[len(path)-1]] = value
}

// flatten turns nested tables into dotted keys.
func flatten(prefix string, doc, out map[string]any) {
	for key, value := range doc {
		full := dotted(prefix, key)

		if table, ok := value.(map[string]any); ok {
			flatten(full, table, out)

			continue
		}

		out[full] = value
	}
}

// dotted joins key to prefix with a dot, or returns key alone when prefix is empty.
func dotted(prefix, key string) string {
	if prefix == "" {
		return key
	}

	return prefix + "." + key
}

// importArgs converts a decoded TOML value to the arguments Parse expects.
func importArgs(key string, raw any) ([]string, error) {
	switch typedValue := raw.(type) {
	case string:
		return []string{typedValue}, nil
	case int64:
		return []string{strconv.FormatInt(typedValue, 10)}, nil
	case float64:
		return []string{strconv.FormatFloat(typedValue, 'f', -1, 64)}, nil
	case bool:
		return []string{strconv.FormatBool(typedValue)}, nil
	case []any:
		args := make([]string, 0, len(typedValue))

		for _, item := range typedValue {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: %s must be a list of text", ErrInvalidValue, key)
			}

			args = append(args, text)
		}

		return args, nil
	default:
		return nil, fmt.Errorf("%w: %s has an unsupported type", ErrInvalidValue, key)
	}
}
