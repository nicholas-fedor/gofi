// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command gen writes the built-in theme files from the design tokens.
//
// Usage: gen TOKENS_JSON OUT_DIR
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

const (
	// header marks generated files.
	header = "# Code generated from docs/design/tokens.json by internal/gen. DO NOT EDIT.\n\n"
	// fileMode is the mode of generated files.
	fileMode = 0o644
	// argCount is the number of command-line arguments.
	argCount = 3
)

var errUsage = errors.New("usage: gen TOKENS_JSON OUT_DIR")

// tokenFile is the part of the DTCG token file the generator reads.
type tokenFile struct {
	Themes map[string]tokenTheme `json:"themes"`
}

// tokenTheme is one theme in the token file.
type tokenTheme struct {
	Color       map[string]tokenValue `json:"color"`
	Extensions  extensions            `json:"$extensions"`
	Description string                `json:"$description"`
}

type extensions struct {
	Gofi struct {
		Appearance string `json:"appearance"`
	} `json:"gofi"`
}

type tokenValue struct {
	Value string `json:"$value"`
}

func main() {
	err := run(os.Args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

// run generates one TOML file per theme into the output directory, replacing old files.
func run(args []string) error {
	if len(args) != argCount {
		return errUsage
	}

	data, err := os.ReadFile(args[1])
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

	old, err := filepath.Glob(filepath.Join(out, "*.toml"))
	if err != nil {
		return fmt.Errorf("list old themes: %w", err)
	}

	for _, name := range old {
		err = os.Remove(name)
		if err != nil {
			return fmt.Errorf("remove old theme: %w", err)
		}
	}

	err = os.MkdirAll(out, 0o755) //nolint:mnd // Ordinary source directory.
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}

	for i, id := range order {
		err = writeTheme(out, i+1, id, tokens.Themes[id])
		if err != nil {
			return err
		}
	}

	return nil
}

// writeTheme validates one theme through the theme package and writes it.
func writeTheme(out string, index int, id string, src tokenTheme) error {
	appearance, err := theme.ParseAppearance(src.Extensions.Gofi.Appearance)
	if err != nil {
		return err
	}

	hex := make(map[theme.Token]string, len(src.Color))
	for name, value := range src.Color {
		hex[theme.Token(name)] = value.Value
	}

	built, err := theme.New(id, src.Description, appearance, hex)
	if err != nil {
		return err
	}

	path := filepath.Join(out, fmt.Sprintf("%02d-%s.toml", index, id))

	err = os.WriteFile(path, append([]byte(header), built.Encode()...), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", id, err)
	}

	return nil
}

// themeOrder returns the theme IDs in the order the token file lists them.
func themeOrder(data []byte) ([]string, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(data, &top)
	if err != nil {
		return nil, fmt.Errorf("parse tokens: %w", err)
	}

	dec := json.NewDecoder(bytes.NewReader(top["themes"]))

	_, err = dec.Token() // the opening brace
	if err != nil {
		return nil, fmt.Errorf("parse themes: %w", err)
	}

	var order []string

	for dec.More() {
		key, tokErr := dec.Token()
		if tokErr != nil {
			return nil, fmt.Errorf("parse themes: %w", tokErr)
		}

		id, _ := key.(string)
		order = append(order, id)

		var skip json.RawMessage

		err = dec.Decode(&skip)
		if err != nil {
			return nil, fmt.Errorf("parse themes: %w", err)
		}
	}

	return order, nil
}
