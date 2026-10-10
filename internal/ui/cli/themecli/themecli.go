// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themecli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// ImportOptions are how a theme is imported.
type ImportOptions struct {
	// KeepOriginal keeps the file's colors as they are, without the changes the contrast
	// policy asks for.
	KeepOriginal bool
}

// exportMode is the mode of an exported theme file.
const exportMode = 0o600

// ErrUnknownTheme is returned for a theme name that no theme has.
var ErrUnknownTheme = errors.New("no theme has that name (gofi config get ui.theme names the one in use)")

// Import keeps a theme file in the themes directory as gofi TOML: a gofi, Ghostty, base16 or
// base24 theme, named by the file, with its colors changed to meet the contrast policy unless
// opts keeps the original. The theme's ID and name take a number when a theme has them.
//
// Parameters:
//   - out: where the result is reported.
//   - errOut: where kept themes that do not load are reported.
//   - themesDir: the themes directory.
//   - path: the file.
//   - opts: whether to keep the original colors.
//
// Returns:
//   - error: [theme.ErrUnknownFormat], an error wrapping [theme.ErrInvalidTheme], or the read
//     or write failure.
func Import(out, errOut io.Writer, themesDir, path string, opts ImportOptions) error {
	themes, err := loadThemes(errOut, themesDir)
	if err != nil {
		return err
	}

	imported, err := theme.ReadImport(path, themes)
	if err != nil {
		return err //nolint:wrapcheck // theme errors already say what failed.
	}

	kept := imported.Adjusted
	if opts.KeepOriginal {
		kept = imported.Original
	}

	_, err = theme.SaveDir(themesDir, kept)
	if err != nil {
		return err //nolint:wrapcheck // theme errors already say what failed.
	}

	return report(out, imported, opts)
}

// Export writes a theme as gofi TOML, to path, which only the user can read, or to out when path
// is empty. A family's name exports its dark theme.
//
// Parameters:
//   - out: where the theme goes when path is empty.
//   - errOut: where kept themes that do not load are reported.
//   - themesDir: the themes directory.
//   - name: the theme's ID, or a family's.
//   - path: the file to write, or "".
//
// Returns:
//   - error: [ErrUnknownTheme], or the write failure.
func Export(out, errOut io.Writer, themesDir, name, path string) error {
	themes, err := loadThemes(errOut, themesDir)
	if err != nil {
		return err
	}

	chosen, err := theme.Resolve(themes, name, theme.Dark)
	if err != nil {
		return fmt.Errorf("export %s: %w", name, ErrUnknownTheme)
	}

	if path == "" {
		_, err = out.Write(chosen.Encode())
		if err != nil {
			return fmt.Errorf("write theme: %w", err)
		}

		return nil
	}

	err = os.WriteFile(path, chosen.Encode(), exportMode)
	if err != nil {
		return fmt.Errorf("export %s: %w", name, err)
	}

	return nil
}

// loadThemes returns the built-in themes and the kept ones, reporting kept files that do not
// load.
//
// Parameters:
//   - errOut: where the failures are reported.
//   - themesDir: the themes directory.
//
// Returns:
//   - []*theme.Theme: the themes.
//   - error: the built-in themes' failure, or the report's.
func loadThemes(errOut io.Writer, themesDir string) ([]*theme.Theme, error) {
	builtin, err := theme.Builtin()
	if err != nil {
		return nil, err //nolint:wrapcheck // theme errors already say what failed.
	}

	kept, err := theme.LoadDir(themesDir, builtin)
	if err != nil {
		_, writeErr := fmt.Fprintf(errOut, "gofi: some kept themes did not load: %v\n", err)
		if writeErr != nil {
			return nil, fmt.Errorf("report themes: %w", writeErr)
		}
	}

	return append(builtin, kept...), nil
}

// report says what was imported: the theme's name, ID and format, the colors changed for
// contrast or kept as the file gives them, any pair still below the policy, and how to use it.
//
// Parameters:
//   - out: where the report goes.
//   - imported: the import.
//   - opts: whether the original colors were kept.
//
// Returns:
//   - error: the write failure.
func report(out io.Writer, imported *theme.Imported, opts ImportOptions) error {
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

		lines = append(lines, fmt.Sprintf("Adjusted %s for contrast: %s.", colors(len(changes)),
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

	_, err := fmt.Fprintln(out, strings.Join(lines, "\n"))
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

// colors counts colors with the word as gofi's copy spells it.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: the count and the word, in the singular for one.
func colors(n int) string {
	if n == 1 {
		return "1 colour" //nolint:misspell // gofi's copy spells it so.
	}

	return fmt.Sprintf("%d colours", n) //nolint:misspell // gofi's copy spells it so.
}
