// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// renamedKeys maps the library prefix's names of the settings of the local files, which an
// import still reads, to their local keys.
var renamedKeys = map[string]string{
	"library.paths":        LocalPathsKey,
	"library.watch":        LocalWatchKey,
	"library.poll_minutes": LocalPollKey,
}

// Export writes every setting as TOML, as [WriteTOML] lays it out.
func (s *Settings) Export(ctx context.Context, writer io.Writer) error {
	values, err := s.List(ctx)
	if err != nil {
		return err
	}

	return WriteTOML(writer, values)
}

// Import reads TOML written by Export and applies it in one transaction, as [Settings.SetAll]
// does. Every value is validated before anything is written. A setting that runs a command is
// left out, as [DropCommands] says. It returns the keys it set, sorted.
func (s *Settings) Import(ctx context.Context, r io.Reader) ([]string, error) {
	values, err := ReadTOML(r)
	if err != nil {
		return nil, err
	}

	DropCommands(values)

	keys, err := s.SetAll(ctx, values)
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	return keys, nil
}

// ReadTOML reads TOML written by [Settings.Export] into the arguments of each setting it holds, in
// the form [Settings.Set] takes them. A setting of the local files under the library prefix, such
// as library.paths, reads as its local key. That holds unless the file holds that key too. It
// checks the shape of each value but not the value itself, which [Settings.SetAll] validates
// against its setting.
//
// Parameters:
//   - r: the TOML document.
//
// Returns:
//   - map[string][]string: the arguments of each setting, by its dotted key.
//   - error: the decode failure, or [ErrInvalidValue] for a value of a type no setting takes.
func ReadTOML(r io.Reader) (map[string][]string, error) {
	var doc map[string]any

	err := toml.NewDecoder(r).Decode(&doc)
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	flat := make(map[string]any)
	flatten("", doc, flat)

	for old, key := range renamedKeys {
		value, ok := flat[old]
		if !ok {
			continue
		}

		delete(flat, old)

		if _, set := flat[key]; !set {
			flat[key] = value
		}
	}

	values := make(map[string][]string, len(flat))

	for key, raw := range flat {
		args, argsErr := importArgs(key, raw)
		if argsErr != nil {
			return nil, fmt.Errorf("import settings: %w", argsErr)
		}

		values[key] = args
	}

	return values, nil
}

// WriteTOML writes values as TOML, grouped into tables by the first part of each key. [ReadTOML]
// reads them back.
//
// Parameters:
//   - writer: where the document goes.
//   - values: the settings to write, such as [Settings.List] returns them.
//
// Returns:
//   - error: a stored value that does not decode, or the encode or write failure.
func WriteTOML(writer io.Writer, values []Value) error {
	doc := make(map[string]any)

	for _, value := range values {
		decoded, err := value.Def.Decode(value.Text)
		if err != nil {
			return err
		}

		setNested(doc, strings.Split(value.Def.Key, "."), decoded)
	}

	out, err := toml.Marshal(doc)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	_, err = writer.Write(out)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	return nil
}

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
