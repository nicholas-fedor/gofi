// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseEntry covers reading a terminal's entry:
//   - the keys of the [Desktop Entry] group alone, without the localized ones.
//   - the terminal spec's keys with and without X-.
//   - the escapes.
func TestParseEntry(t *testing.T) {
	t.Parallel()

	entry, err := parseEntry("kitty.desktop", strings.NewReader(`# a comment
[Desktop Entry]
Type=Application
Name=kitty
Name[de]=Kätzchen
TryExec=kitty
Exec=kitty --single-instance %U
Categories=System;TerminalEmulator;
X-TerminalArgExec=--
TerminalArgTitle=--title=
X-TerminalArgAppId=--class
NotShowIn=GNOME;
Comment=A\sterminal\\with\nescapes

[Desktop Action New]
Exec=kitty --other
Name=Other
`))
	require.NoError(t, err)

	assert.Equal(t, "kitty", entry.Name)
	assert.Equal(t, "kitty", entry.TryExec)
	assert.Equal(t, []string{"kitty", "--single-instance"}, entry.Exec)
	assert.Equal(t, "--", entry.commandArg())
	assert.Equal(t, "--title=", entry.titleArg)
	assert.Equal(t, "--class", entry.appIDArg)
	assert.True(t, entry.isTerminal())
	assert.False(t, entry.showsIn([]string{"GNOME"}))
	assert.True(t, entry.showsIn([]string{"KDE"}))
}

// TestParseEntryDefaults covers:
//   - an entry that sets no execution argument, which takes -e.
//   - one with an empty one, which takes none.
//   - a missing name.
//   - the entries that are no terminals.
func TestParseEntryDefaults(t *testing.T) {
	t.Parallel()

	entry, err := parseEntry("xterm.desktop", strings.NewReader("[Desktop Entry]\nType=Application\nExec=xterm\n"+
		"Categories=TerminalEmulator;\nOnlyShowIn=XFCE;\n"))
	require.NoError(t, err)
	assert.Equal(t, "-e", entry.commandArg())
	assert.Equal(t, "xterm", entry.Name, "an entry without a name is called by its ID")
	assert.False(t, entry.showsIn([]string{"KDE"}))
	assert.True(t, entry.showsIn([]string{"xfce"}))

	empty, err := parseEntry("foot.desktop", strings.NewReader("[Desktop Entry]\nType=Application\nExec=foot\n"+
		"X-TerminalArgExec=\nCategories=TerminalEmulator;\n"))
	require.NoError(t, err)
	assert.Empty(t, empty.commandArg())

	for _, text := range []string{
		"[Desktop Entry]\nType=Application\nExec=gedit\nCategories=Utility;\n",
		"[Desktop Entry]\nType=Link\nExec=x\nCategories=TerminalEmulator;\n",
		"[Desktop Entry]\nType=Application\nExec=x\nHidden=true\nCategories=TerminalEmulator;\n",
	} {
		other, parseErr := parseEntry("other.desktop", strings.NewReader(text))
		require.NoError(t, parseErr)
		assert.False(t, other.isTerminal(), text)
	}
}

// TestParseEntryFails covers the entries that do not parse. They have no Exec, an empty one, or one
// whose quoting does not close.
func TestParseEntryFails(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"[Desktop Entry]\nName=none\n",
		"[Desktop Entry]\nExec= %U\n",
		"[Desktop Entry]\nExec=sh -c \"echo\n",
	} {
		_, err := parseEntry("bad.desktop", strings.NewReader(text))
		require.Error(t, err, text)
	}
}

// TestSplitExec covers the Exec quoting of the Desktop Entry Specification:
//   - spaces between arguments.
//   - quoted arguments with their escapes.
//   - the field codes left out.
//   - %%.
func TestSplitExec(t *testing.T) {
	t.Parallel()

	// tests lists each Exec value, with its string escapes expanded, and its arguments.
	tests := []struct {
		line string
		want []string
	}{
		{line: "konsole", want: []string{"konsole"}},
		{line: "wezterm start --cwd .", want: []string{"wezterm", "start", "--cwd", "."}},
		{line: `sh -c "echo \"a b\" \$HOME \\ \` + "`" + `"`, want: []string{"sh", "-c", "echo \"a b\" $HOME \\ `"}},
		{line: "app %U --flag=%f %%done", want: []string{"app", "--flag=", "%done"}},
		{line: `"" x`, want: []string{"", "x"}},
		{line: "  spaced\tout  ", want: []string{"spaced", "out"}},
	}

	for _, tt := range tests {
		got, err := splitExec(tt.line)
		require.NoError(t, err, tt.line)
		assert.Equal(t, tt.want, got, tt.line)
	}

	_, err := splitExec(`"open`)
	require.ErrorIs(t, err, errBadExec)

	_, err = splitExec(`"ends\`)
	require.ErrorIs(t, err, errBadExec)
}
