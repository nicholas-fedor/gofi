// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"fmt"
	"io"
	"strings"

	themeflags "github.com/nicholas-fedor/gofi/internal/cli/flags/theme"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// importTheme keeps a theme file in the themes directory as gofi TOML. The file holds a gofi,
// Ghostty, base16 or base24 theme, which takes its name from the file. Its colors change to meet
// the contrast policy unless opts keeps the original. The theme's ID and name take a number when
// a theme has them.
//
// Parameters:
//   - out: where the result is reported.
//   - errOut: where kept themes that do not load are reported.
//   - themesDir: the themes directory.
//   - path: the file.
//   - opts: whether to keep the original colors.
//
// Returns:
//   - error: the refusal of a file that is no theme the importer reads, an error wrapping
//     [theme.ErrInvalidTheme], or the read or write failure.
func importTheme(out, errOut io.Writer, themesDir, path string, opts *themeflags.ImportFlags) error {
	themes, err := loadThemes(errOut, themesDir)
	if err != nil {
		return err
	}

	imported, err := importer.ReadImport(path, themes)
	if err != nil {
		return err //nolint:wrapcheck // theme errors already say what failed.
	}

	kept := imported.Adjusted
	if opts.KeepOriginal {
		kept = imported.Original
	}

	_, err = keeper.SaveDir(themesDir, kept)
	if err != nil {
		return err //nolint:wrapcheck // theme errors already say what failed.
	}

	return report(out, imported, opts)
}

// report says what was imported. It gives the theme's name, ID and format, and the colors changed
// for contrast or kept as the file gives them. It tells of any pair still below the policy, and
// how to use the theme.
//
// Parameters:
//   - out: where the report goes.
//   - imported: the import.
//   - opts: whether the original colors were kept.
//
// Returns:
//   - error: the write failure.
func report(out io.Writer, imported *importer.Imported, opts *themeflags.ImportFlags) error {
	kept := imported.Adjusted
	lines := []string{fmt.Sprintf("Imported %s as %s (%s).", kept.Name, kept.ID, imported.Format)}

	unmet := imported.Unmet

	switch {
	case opts.KeepOriginal:
		unmet = theme.Unmet(imported.Original)

		lines = append(lines, "Kept the original colours.") //nolint:misspell // gofi's copy spells it so.
	case len(imported.Adjustments) > 0:
		changes := make([]string, 0, len(imported.Adjustments))
		for _, change := range imported.Adjustments {
			changes = append(changes, change.String())
		}

		lines = append(lines, fmt.Sprintf("Adjusted %s for contrast: %s.",
			format.Count(len(changes), "colour", "colours"), //nolint:misspell // gofi's copy spells it so.
			strings.Join(changes, ", ")))
	default:
		// The file's colors meet the policy as they are.
	}

	switch len(unmet) {
	case 0:
		// Every pair meets the policy.
	case 1:
		lines = append(lines, "1 pair stays below the contrast policy.")
	default:
		lines = append(lines, fmt.Sprintf("%d pairs stay below the contrast policy.", len(unmet)))
	}

	lines = append(lines, "Pick it in Settings, or run gofi config set ui.theme "+kept.ID+".")

	return output.Line(out, "%s\n", strings.Join(lines, "\n"))
}
