// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// siteThemes are the themes whose colors the docs site's style sheets have as CSS variables.
var siteThemes = []string{"gofi-light", "gofi-dark"}

var (
	// errNoBlock is returned when the style sheet lacks a theme's marked block.
	errNoBlock = errors.New("no generated block")
	// errNoToken is returned when a theme lacks a token the style sheet has a variable for.
	errNoToken = errors.New("theme lacks a token")
)

// writeCSS rewrites the blocks of one of the docs site's style sheets that define the colors of the
// gofi themes.
//
// Each token has one --gofi-<token> variable. Each block is between a begin and an end comment with
// its theme's name. The rest of the style sheet is left as it is.
//
// Parameters:
//   - path: the style sheet.
//   - tokens: the design tokens.
//
// Returns:
//   - error: a failure to read or write the style sheet, a theme without its block, or a theme
//     that lacks a token.
func writeCSS(path string, tokens *tokenFile) error {
	sheet, err := os.ReadFile(path) //nolint:gosec // The path is the generator's own argument.
	if err != nil {
		return fmt.Errorf("read style sheet: %w", err)
	}

	for _, id := range siteThemes {
		sheet, err = replaceBlock(sheet, id, tokens.Themes[id])
		if err != nil {
			return err
		}
	}

	//nolint:gosec // The path is the generator's own argument.
	err = os.WriteFile(path, sheet, fileMode)
	if err != nil {
		return fmt.Errorf("write style sheet: %w", err)
	}

	return nil
}

// replaceBlock returns the style sheet with one theme's block written anew from its tokens.
//
// Parameters:
//   - sheet: the style sheet.
//   - id: the theme, such as gofi-light.
//   - src: the theme's tokens.
//
// Returns:
//   - []byte: the style sheet, in a new slice.
//   - error: a theme without its block, or a theme that lacks a token.
func replaceBlock(sheet []byte, id string, src tokenTheme) ([]byte, error) {
	begin := []byte("  /* The " + id + " colors, generated from design/tokens.json by task generate. */\n")
	end := []byte("  /* End of the " + id + " colors. */\n")

	start := bytes.Index(sheet, begin)
	if start < 0 {
		return nil, fmt.Errorf("%w for %s", errNoBlock, id)
	}

	start += len(begin)

	stop := bytes.Index(sheet[start:], end)
	if stop < 0 {
		return nil, fmt.Errorf("%w for %s", errNoBlock, id)
	}

	var block strings.Builder

	for _, tok := range theme.Tokens() {
		value, ok := src.Color[string(tok)]
		if !ok {
			return nil, fmt.Errorf("%w: %s has no %s", errNoToken, id, tok)
		}

		block.WriteString("  --gofi-" + string(tok) + ": " + strings.ToLower(value.Value) + ";\n")
	}

	out := make([]byte, 0, len(sheet))

	out = append(out, sheet[:start]...)
	out = append(out, block.String()...)

	return append(out, sheet[start+stop:]...), nil
}
