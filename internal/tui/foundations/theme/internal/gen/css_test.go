// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sheetPaths are the docs site's committed style sheets, the theme's and the one of the pages at
// the site's root, relative to this package directory.
var sheetPaths = []string{
	"../../../../../../docs/assets/css/custom.css",
	"../../../../../../docs/root/site.css",
}

// TestSiteColorsMatchTokens fails when one of the docs site's style sheets has other colors than
// the design tokens generate for the gofi themes. Run task generate after re-exporting tokens from
// Penpot.
func TestSiteColorsMatchTokens(t *testing.T) {
	t.Parallel()

	for _, path := range sheetPaths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()

			committed, err := os.ReadFile(path)
			require.NoError(t, err)

			dir := t.TempDir()
			sheet := filepath.Join(dir, filepath.Base(path))
			require.NoError(t, os.WriteFile(sheet, committed, 0o600))

			require.NoError(t, run([]string{"gen", tokensPath, filepath.Join(dir, "builtin"), sheet}))

			fresh, err := os.ReadFile(sheet)
			require.NoError(t, err)
			assert.Equal(t, string(committed), string(fresh), "%s is stale, run task generate", path)
		})
	}
}

// TestWriteCSS covers the blocks written anew from the tokens while the rest of the style sheet
// stays, and the refusals of a style sheet without a theme's block and of a theme that lacks a
// token.
func TestWriteCSS(t *testing.T) {
	t.Parallel()

	tokens := &tokenFile{Themes: map[string]tokenTheme{}}

	for _, id := range siteThemes {
		colors := map[string]tokenValue{}
		for _, name := range []string{
			"bg", "surface", "surface-alt", "border", "border-focus", "text", "text-muted", "text-dim", "accent",
			"accent-alt", "accent-fg", "selection-bg", "selection-fg", "playing", "success", "warning", "error",
			"progress-fill", "progress-track", "art-placeholder",
		} {
			colors[name] = tokenValue{Value: "#ABCDEF"}
		}

		tokens.Themes[id] = tokenTheme{Color: colors, Extensions: extensions{}, Description: ""}
	}

	block := func(id, body string) string {
		return "  /* The " + id + " colors, generated from design/tokens.json by task generate. */\n" + body +
			"  /* End of the " + id + " colors. */\n"
	}

	dir := t.TempDir()
	sheet := filepath.Join(dir, "custom.css")
	before := ":root {\n" + block("gofi-light", "  --gofi-bg: #000000;\n") + "  --keep: 1;\n}\n.dark {\n" +
		block("gofi-dark", "") + "}\n"
	require.NoError(t, os.WriteFile(sheet, []byte(before), 0o600))

	require.NoError(t, writeCSS(sheet, tokens))

	after, err := os.ReadFile(sheet)
	require.NoError(t, err)
	assert.Contains(t, string(after), "  --gofi-bg: #abcdef;\n  --gofi-surface: #abcdef;\n")
	assert.Contains(t, string(after), "  --gofi-art-placeholder: #abcdef;\n  /* End of the gofi-dark colors. */\n")
	assert.Contains(t, string(after), "  --keep: 1;\n", "the rest of the style sheet stays")
	assert.Equal(t, 2, strings.Count(string(after), "--gofi-text-dim"))

	require.NoError(t, os.WriteFile(sheet, []byte(":root {\n}\n"), 0o600))
	require.ErrorIs(t, writeCSS(sheet, tokens), errNoBlock)

	delete(tokens.Themes["gofi-light"].Color, "accent")
	require.NoError(t, os.WriteFile(sheet, []byte(before), 0o600))
	require.ErrorIs(t, writeCSS(sheet, tokens), errNoToken)
}
