// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FuzzSplitExec covers splitting any Exec line, which never panics. A line's arguments, quoted
// again as the Desktop Entry Specification quotes them, split back to the same arguments. The seeds
// are the Exec lines of common terminals and the quoting cases.
func FuzzSplitExec(f *testing.F) {
	for _, seed := range []string{
		"konsole", "wezterm start --cwd .", "/usr/bin/ghostty --gtk-single-instance=true", "kitty +open %U",
		`sh -c "echo \"a b\" \$HOME"`, `"" x`, "app %%done --flag=%f", `"open`, `"ends\`,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, line string) {
		args, err := splitExec(line)
		if err != nil {
			return
		}

		again, err := splitExec(requote(args))
		require.NoError(t, err)
		assert.Equal(t, args, again)
	})
}

// requote quotes arguments as an Exec line, each in double quotes with its reserved characters
// escaped and its percent signs doubled.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - string: the line.
func requote(args []string) string {
	quoted := make([]string, 0, len(args))

	for _, arg := range args {
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(arg)
		quoted = append(quoted, `"`+escaped+`"`)
	}

	return strings.Join(quoted, " ")
}
