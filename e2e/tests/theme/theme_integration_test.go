// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package theme_test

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

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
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

// aeroskobingDusk is a base16 scheme whose name carries letters outside ASCII.
const aeroskobingDusk = `scheme: "Ærøskøbing Dusk"
author: "gofi"
base00: "2a1f33"
base01: "3a2d45"
base02: "4b3b58"
base03: "8a7b99"
base04: "b0a3bf"
base05: "d8cfe2"
base06: "ece6f2"
base07: "faf7fc"
base08: "e06c75"
base09: "d19a66"
base0A: "e5c07b"
base0B: "98c379"
base0C: "56b6c2"
base0D: "61afef"
base0E: "c678dd"
base0F: "be5046"
`

// rosePineMoon returns the Rosé Pine Moon theme file that comes with Ghostty.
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
//
// Parameters:
//   - c: the color.
//   - r: the red channel.
//   - g: the green channel.
//   - b: the blue channel.
//
// Returns:
//   - bool: whether they match.
func isRGB(c color.Color, r, g, b uint8) bool {
	if c == nil {
		return false
	}

	cr, cg, cb, _ := c.RGBA()

	return uint8(cr>>8) == r && uint8(cg>>8) == g && uint8(cb>>8) == b
}

// TestImportThemeDialog covers importing a Ghostty theme from Settings:
//   - a click on Import… opens the Import theme dialog.
//   - the file's path reads it after a pause.
//   - the dialog shows its format, its name, and its variant. The name takes a number, since a
//     built-in theme has it.
//   - Import & apply keeps it in the themes directory and lists it. It paints the screen with
//     its background and keeps it in ui.theme for the next start.
//
// A base16 scheme imported with gofi theme import before start is listed too, and gofi theme
// export writes it.
func TestImportThemeDialog(t *testing.T) {
	t.Parallel()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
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
		// Keeping the sandbox lets the test read the setting gofi kept once it quits.
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: nil, Width: suite.FullWidth, Height: suite.FullHeight, Keep: true,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(",")
	tui.WaitForFunc(t, "the Settings view", suite.ContainsAll("gofi › Settings › Appearance", "Import…"), suite.ScreenTimeout)
	tui.ClickText("Import…")
	tui.WaitFor(t, "╭─ Import theme ─", suite.ScreenTimeout)

	tui.Type("~/rose-pine-moon")
	tui.WaitForFunc(t, "the theme read", suite.ContainsAll("Format    Ghostty", "Name      Rose Pine Moon 2",
		"Variant   dark", "✓ Readable"), suite.ScreenTimeout)
	tui.Snapshot("import-theme")

	tui.Press("tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the theme listed", func(screen []string) bool {
		return !terminal.Contains(screen, "Import theme") && terminal.Contains(screen, "Rose Pine Moon 2") &&
			terminal.Contains(screen, "Tomorrow Night")
	}, suite.ScreenTimeout)
	tui.WaitForFunc(t, "the theme's background", func([]string) bool {
		return isRGB(suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow), 0x23, 0x21, 0x36)
	}, suite.ScreenTimeout)

	kept := filepath.Join(tui.Term().Sandbox().Root, "config", "gofi", "themes", "rose-pine-moon-2.toml")
	assert.FileExists(t, kept)

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "theme", "export", "tomorrow-night")
	require.NoError(t, err)
	assert.Contains(t, out, "name = \"Tomorrow Night\"")

	tui.Close()

	out, err = tui.Term().Sandbox().Run(t.Context(), "", "config", "get", "ui.theme")
	require.NoError(t, err)
	assert.Contains(t, out, "rose-pine-moon-2")
}

// TestThemeImportWhileRunning covers a theme kept with gofi theme import while gofi runs.
//
// It reads its user themes at start. Setting ui.theme to the theme's ID with gofi config set makes
// the running gofi read the themes directory again and repaint with the theme's background. The
// Settings view lists the theme, whose name keeps its accents, while its ID and file name are
// ASCII.
func TestThemeImportWhileRunning(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	path := filepath.Join(sb.Home, "dusk.yaml")
	require.NoError(t, os.WriteFile(path, []byte(aeroskobingDusk), 0o600))

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	imported, err := importer.ReadImport(path, builtin)
	require.NoError(t, err)
	require.Equal(t, "aeroskobing-dusk", imported.Adjusted.ID)

	out, err := sb.Run(t.Context(), "", "theme", "import", path)
	require.NoError(t, err)
	assert.Contains(t, out, "Imported Ærøskøbing Dusk as aeroskobing-dusk (base16).")
	assert.FileExists(t, filepath.Join(sb.Root, "config", "gofi", "themes", "aeroskobing-dusk.toml"))

	out, err = sb.Run(t.Context(), "", "config", "set", "ui.theme", "aeroskobing-dusk")
	require.NoError(t, err)
	assert.Equal(t, "ui.theme = aeroskobing-dusk\n", out)

	background := imported.Adjusted.Color(theme.Background)
	tui.WaitForFunc(t, "the imported theme's repaint", func([]string) bool {
		return suite.SameColor(background, suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow))
	}, suite.ScreenTimeout)

	tui.Press(",")
	tui.WaitForFunc(t, "the theme listed", suite.ContainsAll("gofi › Settings › Appearance", "Ærøskøbing Dusk"),
		suite.ScreenTimeout)
}
