// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Decode converts canonical text to a typed value: int, bool, string or []string.
func (d *Def) Decode(text string) (any, error) {
	switch d.Kind {
	case KindInt:
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a number", ErrInvalidValue, d.Key)
		}

		return n, nil
	case KindBool:
		b, err := strconv.ParseBool(text)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a boolean", ErrInvalidValue, d.Key)
		}

		return b, nil
	case KindString:
		return text, nil
	case KindFloat:
		return d.decodeFloat(text)
	case KindPaths:
		var paths []string

		err := json.Unmarshal([]byte(text), &paths)
		if err != nil {
			return nil, fmt.Errorf("%w: stored %s is not a path list", ErrInvalidValue, d.Key)
		}

		return paths, nil
	default:
		return nil, fmt.Errorf("%w: %s has an unknown kind", ErrInvalidValue, d.Key)
	}
}

// Parse validates user input for the setting and returns its canonical text. Lists take one
// argument per element. Every other kind takes exactly one argument.
func (d *Def) Parse(args []string) (string, error) {
	if d.Kind == KindPaths {
		return parsePaths(args)
	}

	if len(args) != 1 {
		return "", fmt.Errorf("%w: %s takes one value", ErrInvalidValue, d.Key)
	}

	text, err := d.canonical(strings.TrimSpace(args[0]))
	if err != nil {
		return "", err
	}

	if len(d.Choices) > 0 && !slices.Contains(d.Choices, text) {
		return "", fmt.Errorf("%w: %s must be one of %s", ErrInvalidValue, d.Key,
			strings.Join(d.Choices, ", "))
	}

	return text, nil
}

// canonical normalizes a single value of the setting's kind.
func (d *Def) canonical(arg string) (string, error) {
	switch d.Kind {
	case KindInt:
		return d.canonicalInt(arg)
	case KindBool:
		b, err := strconv.ParseBool(arg)
		if err != nil {
			return "", fmt.Errorf("%w: %s must be true or false", ErrInvalidValue, d.Key)
		}

		return strconv.FormatBool(b), nil
	case KindFloat:
		return d.canonicalFloat(arg)
	case KindString, KindPaths:
		return arg, nil
	default:
		return "", fmt.Errorf("%w: %s has an unknown kind", ErrInvalidValue, d.Key)
	}
}

// parsePaths expands and deduplicates paths and encodes them as a JSON array.
func parsePaths(args []string) (string, error) {
	paths := make([]string, 0, len(args))

	for _, arg := range args {
		path, err := ExpandPath(strings.TrimSpace(arg))
		if err != nil {
			return "", err
		}

		if !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}

	// A string slice always encodes, so Marshal cannot fail.
	encoded, _ := json.Marshal(paths)

	return string(encoded), nil
}

// ExpandPath resolves "~" and relative paths to a clean absolute path, as a paths setting
// stores them.
//
// Parameters:
//   - path: the path the user gave.
//
// Returns:
//   - string: the absolute path.
//   - error: [ErrInvalidValue] for an empty path, or the failure to find the home or working
//     directory.
func ExpandPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidValue)
	}

	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expand %q: %w", path, err)
		}

		path = filepath.Join(home, path[1:])
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("expand %q: %w", path, err)
	}

	return abs, nil
}
