// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2e"
)

// tomorrowNight is the Tomorrow Night base16 scheme.
const tomorrowNight = `scheme: "Tomorrow Night"
author: "Chris Kempson"
base00: "1d1f21"
base01: "282a2e"
base02: "373b41"
base03: "969896"
base04: "b4b7b4"
base05: "c5c8c6"
base06: "e0e0e0"
base07: "ffffff"
base08: "cc6666"
base09: "de935f"
base0A: "f0c674"
base0B: "b5bd68"
base0C: "8abeb7"
base0D: "81a2be"
base0E: "b294bb"
base0F: "a3685a"
`

// rosePineMoon returns Rosé Pine Moon as Ghostty ships it.
//
// Returns:
//   - string: the theme file.
func rosePineMoon() string {
	lines := make([]string, 0, 18)
	lines = append(lines, "background = 232136", "foreground = e0def4")

	for i, hex := range []string{
		"393552", "eb6f92", "3e8fb0", "f6c177", "9ccfd8", "c4a7e7", "ea9a97", "e0def4",
		"6e6a86", "eb6f92", "3e8fb0", "f6c177", "9ccfd8", "c4a7e7", "ea9a97", "e0def4",
	} {
		lines = append(lines, fmt.Sprintf("palette = %d=#%s", i, hex))
	}

	return strings.Join(lines, "\n") + "\n"
}

// isRGB reports whether c is the opaque color with the channels given.
func isRGB(c color.Color, r, g, b uint8) bool {
	if c == nil {
		return false
	}

	cr, cg, cb, _ := c.RGBA()

	return uint8(cr>>8) == r && uint8(cg>>8) == g && uint8(cb>>8) == b
}

// TestImportThemeDialog covers importing a Ghostty theme from Settings: a click on Import…
// opens the Import theme dialog, the file's path reads it after a pause, the dialog shows its
// format, its name, which takes a number since a built-in theme has it, and its variant, and
// Import & apply keeps it in the themes directory, lists it, paints the screen with its
// background and keeps it in ui.theme for the next start. A base16 scheme imported with gofi
// theme import before start is listed too, and gofi theme export writes it.
func TestImportThemeDialog(t *testing.T) {
	t.Parallel()

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			err := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if err != nil {
				return err
			}

			files := map[string]string{"rose-pine-moon": rosePineMoon(), "tomorrow-night.yaml": tomorrowNight}
			for name, data := range files {
				err = os.WriteFile(filepath.Join(sb.Home, name), []byte(data), 0o600)
				if err != nil {
					return err
				}
			}

			_, err = sb.Run(ctx, "", "theme", "import", filepath.Join(sb.Home, "tomorrow-night.yaml"))

			return err
		},
		// The sandbox outlives gofi, so the test can read the setting gofi kept once it quits.
		Binary: binary, Passphrase: "", Args: nil, Env: nil, Width: fullWidth, Height: fullHeight, Keep: true,
	})
	t.Cleanup(func() { _ = tui.Sandbox().Remove() })
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press(",")
	tui.WaitForFunc(t, "the Settings view", containsAll("gofi › Settings › Appearance", "Import…"), screenTimeout)
	tui.ClickText("Import…")
	tui.WaitFor(t, "╭─ Import theme ─", screenTimeout)

	tui.Type("~/rose-pine-moon")
	tui.WaitForFunc(t, "the theme read", containsAll("Format    Ghostty", "Name      Rose Pine Moon 2",
		"Variant   dark", "✓ Readable"), screenTimeout)
	tui.Snapshot("import-theme")

	tui.Press("tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the theme listed", func(screen []string) bool {
		return !e2e.Contains(screen, "Import theme") && e2e.Contains(screen, "Rose Pine Moon 2") &&
			e2e.Contains(screen, "Tomorrow Night")
	}, screenTimeout)
	tui.WaitForFunc(t, "the theme's background", func([]string) bool {
		return isRGB(backgroundAt(t, tui, panelBlankCol, panelBlankRow), 0x23, 0x21, 0x36)
	}, screenTimeout)

	kept := filepath.Join(tui.Sandbox().Root, "config", "gofi", "themes", "rose-pine-moon-2.toml")
	assert.FileExists(t, kept)

	out, err := tui.Sandbox().Run(t.Context(), "", "theme", "export", "tomorrow-night")
	require.NoError(t, err)
	assert.Contains(t, out, "name = \"Tomorrow Night\"")

	tui.Close()

	out, err = tui.Sandbox().Run(t.Context(), "", "config", "get", "ui.theme")
	require.NoError(t, err)
	assert.Contains(t, out, "rose-pine-moon-2")
}
