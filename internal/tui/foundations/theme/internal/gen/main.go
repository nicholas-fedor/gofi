// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// tokenFile is the part of the DTCG token file the generator reads.
type tokenFile struct {
	Themes map[string]tokenTheme `json:"themes"`
}

// tokenTheme is one theme in the token file.
type tokenTheme struct {
	Color       map[string]tokenValue `json:"color"`
	Extensions  extensions            `json:"$extensions"`  //nolint:tagliatelle // DTCG token format.
	Description string                `json:"$description"` //nolint:tagliatelle // DTCG token format.
}

// extensions holds the vendor extensions of a theme in the token file.
type extensions struct {
	// Gofi holds the gofi-specific theme properties.
	Gofi gofiExtension `json:"gofi"`
}

// gofiExtension holds the gofi-specific properties of a theme in the token file.
type gofiExtension struct {
	// Appearance is "dark" or "light".
	Appearance string `json:"appearance"`
}

// tokenValue is one color token in the token file.
type tokenValue struct {
	// Value is the color as "#RRGGBB".
	Value string `json:"$value"` //nolint:tagliatelle // DTCG token format.
}

const (
	// header marks generated files.
	header = "# Code generated from design/tokens.json by internal/gen. DO NOT EDIT.\n\n"
	// fileMode is the mode of generated files.
	fileMode = 0o644
	// argCount is the number of command-line arguments without the style sheets.
	argCount = 3
)

var (
	// errUsage is returned when the command-line arguments are wrong.
	errUsage = errors.New("usage: gen TOKENS_JSON OUT_DIR [CSS_FILE...]")
	// errThemeKey is returned when a theme key in the token file is not a string.
	errThemeKey = errors.New("theme key is not a string")
)

// main runs the generator and exits with status 1 on failure.
func main() {
	err := run(os.Args)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "gen:", err)

		os.Exit(1)
	}
}

// run generates one TOML file per theme into the output directory, replacing old files. It also
// writes the gofi themes' colors into each style sheet it is given.
//
// Parameters:
//   - args: the program's name, the token file, the output directory, and the style sheets.
//
// Returns:
//   - error: the usage failure, or the failure to read the tokens or to write a file.
func run(args []string) error {
	if len(args) < argCount {
		return errUsage
	}

	data, err := os.ReadFile(args[1]) //nolint:gosec // The path is the generator's own argument.
	if err != nil {
		return fmt.Errorf("read tokens: %w", err)
	}

	var tokens tokenFile

	err = json.Unmarshal(data, &tokens)
	if err != nil {
		return fmt.Errorf("parse tokens: %w", err)
	}

	order, err := themeOrder(data)
	if err != nil {
		return err
	}

	out := args[2]

	err = prepareOutput(out)
	if err != nil {
		return err
	}

	for i, id := range order {
		err = writeTheme(out, i+1, id, tokens.Themes[id])
		if err != nil {
			return err
		}
	}

	for _, sheet := range args[argCount:] {
		err = writeCSS(sheet, &tokens)
		if err != nil {
			return err
		}
	}

	return nil
}

// prepareOutput removes the old theme files from out and creates out if it is missing.
//
// Parameters:
//   - out: the output directory.
//
// Returns:
//   - error: a failure to list, remove, or create files.
func prepareOutput(out string) error {
	old, err := filepath.Glob(filepath.Join(out, "*.toml"))
	if err != nil {
		return fmt.Errorf("list old themes: %w", err)
	}

	for _, name := range old {
		err = os.Remove(name) //nolint:gosec // The path is under the generator's own argument.
		if err != nil {
			return fmt.Errorf("remove old theme: %w", err)
		}
	}

	//nolint:gosec,mnd // The path is the generator's own argument, an ordinary source directory.
	err = os.MkdirAll(out, 0o755)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}

	return nil
}

// writeTheme validates one theme through the theme package and writes it.
//
// Parameters:
//   - out: the output directory.
//   - index: the theme's place in the order, which starts its file name.
//   - id: the theme's ID.
//   - src: the theme's tokens.
//
// Returns:
//   - error: why the theme is not valid, or the write failure.
func writeTheme(out string, index int, id string, src tokenTheme) error {
	appearance, err := theme.ParseAppearance(src.Extensions.Gofi.Appearance)
	if err != nil {
		return fmt.Errorf("theme %s: %w", id, err)
	}

	hex := make(map[theme.Token]string, len(src.Color))
	for name, value := range src.Color {
		hex[theme.Token(name)] = value.Value
	}

	built, err := theme.New(id, src.Description, appearance, hex)
	if err != nil {
		return fmt.Errorf("build theme: %w", err)
	}

	path := filepath.Join(out, fmt.Sprintf("%02d-%s.toml", index, id))

	//nolint:gosec // The path is under the generator's own argument.
	err = os.WriteFile(path, append([]byte(header), built.Encode()...), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", id, err)
	}

	return nil
}

// themeOrder returns the theme IDs in the order the token file lists them.
//
// Parameters:
//   - data: the token file.
//
// Returns:
//   - []string: the theme IDs.
//   - error: the parse failure.
func themeOrder(data []byte) ([]string, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(data, &top)
	if err != nil {
		return nil, fmt.Errorf("parse tokens: %w", err)
	}

	dec := json.NewDecoder(bytes.NewReader(top["themes"]))

	_, err = dec.Token() // the opening brace.
	if err != nil {
		return nil, fmt.Errorf("parse themes: %w", err)
	}

	var order []string

	for dec.More() {
		key, tokErr := dec.Token()
		if tokErr != nil {
			return nil, fmt.Errorf("parse themes: %w", tokErr)
		}

		id, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("parse themes: %w", errThemeKey)
		}

		order = append(order, id)

		var skip json.RawMessage

		err = dec.Decode(&skip)
		if err != nil {
			return nil, fmt.Errorf("parse themes: %w", err)
		}
	}

	return order, nil
}
