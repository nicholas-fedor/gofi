// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/desktop"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// shownToast is a toast as the frame shows it.
type shownToast struct {
	// mark is the mark before the title, which tells the toast's kind.
	mark string
	// title is the title in the top border.
	title string
	// body is the body inside, as wide as a toast at its full width shows it.
	body string
}

// Frame copy the tests find the Settings view and the toasts by.
const (
	// settingsTitle is the top border of the Settings view's panel.
	settingsTitle = "╭─ " + caption.SettingsLabel + " "
	// toastTop starts the top border of a toast, before its mark.
	toastTop = "╭─ "
	// infoMark marks an info toast.
	infoMark = "i"
	// helpTitle is the title of the help overlay.
	helpTitle = "Keyboard shortcuts"
)

// Fake failures of what the TUI calls.
var (
	// errDiskFull is a write failure of the fake theme keeper.
	errDiskFull = cause.Mark(errors.New("no space left on device"), cause.DiskFull)
	// errFake is a failed write of a setting.
	errFake = errors.New("fake failure")
)

// settingsRig returns a rig at 120x36 that plays the design state, with the Settings view open.
//
// The system supports the desktop integrations and opening the TUI on gofi serve, for the Desktop
// section to show its rows. Change, when it is not nil, changes the TUI's options on top. The test
// calls it inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - change: what to change of the TUI's options, or nil.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *strings.Builder: what the TUI logged.
func settingsRig(t *testing.T, change func(opts *assembly.Options)) (*rig.Rig, *strings.Builder) {
	t.Helper()

	logs := &strings.Builder{}

	r := rig.New(t, &rig.Config{Settings: nil, Sources: nil, Options: func(opts *assembly.Options) {
		opts.Log = zerolog.New(logs)
		opts.Accounts = accountstest.NewSourceAdmin()
		opts.Hooks.Platform = platform.Features{Integrations: true, Attach: true}

		if change != nil {
			change(opts)
		}
	}})
	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.State()))
	r.Press(keymap.Settings)
	require.Contains(t, r.Frame(), settingsTitle, "the Settings view shows")

	return r, logs
}

// crumbs returns the breadcrumb the header shows after gofi.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the crumbs in the order the header shows them.
func crumbs(r *rig.Rig) []string {
	header := strings.TrimSpace(r.Lines()[0])
	header, _, _ = strings.Cut(header, "   ")

	return strings.Split(header, " › ")[1:]
}

// toasts returns the toasts the frame shows from the top down.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []shownToast: the toasts.
func toasts(r *rig.Rig) []shownToast {
	lines := r.Lines()
	marks := []string{infoMark, style.GlyphFailed, style.GlyphSignIn}

	var shown []shownToast

	for row, line := range lines[:len(lines)-1] {
		for _, mark := range marks {
			before, after, ok := strings.Cut(line, toastTop+mark+" ")
			if !ok {
				continue
			}

			title, _, _ := strings.Cut(after, " ─")
			body := ansi.Cut(lines[row+1], canvas.Width(before)+2, canvas.Width(before)+2+toast.BodyWidth)
			shown = append(shown, shownToast{mark: mark, title: title, body: body})
		}
	}

	return shown
}

// paletteOf returns the styles of a built-in theme.
//
// Parameters:
//   - t: the test.
//   - id: the theme's ID.
//
// Returns:
//   - *style.Palette: the styles.
func paletteOf(t *testing.T, id string) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	at := slices.IndexFunc(themes, func(th *theme.Theme) bool { return th.ID == id })
	require.GreaterOrEqual(t, at, 0, "%s is a built-in theme", id)

	pal := style.New(themes[at])

	return &pal
}

// paints reports whether the TUI paints with a built-in theme.
//
// It reads the corner of the main panel. That corner shows in the theme's focused or plain border
// over its ground.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - id: the theme's ID.
//
// Returns:
//   - bool: whether the corner shows in the theme's colors.
func paints(t *testing.T, r *rig.Rig, id string) bool {
	t.Helper()

	pal := paletteOf(t, id)
	col, row := r.Cell("╮╭─")
	corner := designtest.CellStyle(t, r.Rows()[row], col+1)

	return corner == designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false)) ||
		corner == designtest.SGR(pal.Style(theme.Border, theme.Background, false))
}

// cursorTheme returns the name of the theme under the cursor of the theme list.
//
// The Settings view previews the theme under its cursor. The cursor's row is then the one row whose
// name shows bold on the cursor's fill in that theme's own colors. The theme list draws it so with
// the focus or without.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the theme's name.
func cursorTheme(t *testing.T, r *rig.Rig) string {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	rows, lines := r.Rows(), r.Lines()

	var found []string

	for _, th := range themes {
		pal := style.New(th)
		looks := []string{
			designtest.StyleCode(t, pal.CursorBold), designtest.StyleCode(t, pal.Style(theme.Text, theme.SurfaceAlt, true)),
		}

		for at, line := range lines {
			if strings.Contains(line, " "+th.Name+"  ") && slices.Contains(looks, designtest.StyleAt(t, rows[at], th.Name)) {
				found = append(found, th.Name)
			}
		}
	}

	require.Len(t, found, 1, "one theme row shows the cursor")

	return found[0]
}

// delivered runs a command and every command of its batches, without handing the TUI what they
// deliver.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages the commands deliver, in order.
func delivered(cmd tea.Cmd) []tea.Msg {
	var msgs []tea.Msg

	waiting := []tea.Cmd{cmd}

	for len(waiting) > 0 {
		next := waiting[0]

		waiting = waiting[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			waiting = append(waiting, msg...)
		default:
			msgs = append(msgs, msg)
		}
	}

	return msgs
}

// export clicks "Export…" and gives the TUI the outcome of the export. It does not run the command
// the outcome starts. That leaves a toast showing where its timer would end it.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func export(t *testing.T, r *rig.Rig) {
	t.Helper()

	col, row := r.Cell("Export…")

	var outcome []tea.Msg

	for _, msg := range delivered(r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})) {
		if _, ok := msg.(ask.ThemeExportedMsg); ok {
			outcome = append(outcome, msg)

			continue
		}

		r.Send(msg)
	}

	require.Len(t, outcome, 1, "the click exports the theme")
	r.Update(outcome[0])
}

// closeSettings presses esc until the Settings view closes, up to three times.
//
// The first esc may only leave a section's controls or put back a preview.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func closeSettings(t *testing.T, r *rig.Rig) {
	t.Helper()

	for range 3 {
		if !strings.Contains(r.Frame(), settingsTitle) {
			return
		}

		r.Press(keymap.Esc)
	}

	require.NotContains(t, r.Frame(), settingsTitle, "the Settings view closed")
}

// TestSettingsKeepsPicks covers enter in the Settings view keeping the pick in the settings.
func TestSettingsKeepsPicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)

		r.Press(keymap.Down)
		r.Press(keymap.Enter)

		name, err := r.Session.Settings.Get(t.Context(), settings.ThemeKey)
		require.NoError(t, err)
		assert.Equal(t, "gofi", name.Text)

		mode, err := r.Session.Settings.Get(t.Context(), settings.AppearanceKey)
		require.NoError(t, err)
		assert.Equal(t, theme.ModeLight, mode.Text)
	})
}

// TestSettingsOpenSources covers Open Sources view.
//
// The Settings view closes, and the Sources view opens in its place.
func TestSettingsOpenSources(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)

		r.Send(pane.ActionMsg{Act: pane.ActionOpenSources})
		assert.NotContains(t, r.Frame(), settingsTitle)
		assert.Equal(t, []string{"Sources"}, crumbs(r))
		assert.Contains(t, r.Frame(), "╭─ Sources ")
	})
}

// TestSettingsWelcomeAgain covers the ask of Show the welcome again.
//
// The Welcome dialog shows in place of the Settings view, which closes.
func TestSettingsWelcomeAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)

		r.Send(ask.WelcomeMsg{})
		assert.NotContains(t, r.Frame(), settingsTitle)
		require.Contains(t, r.Frame(), "Welcome to gofi")
		assert.Equal(t, []string{caption.FirstRunLabel}, crumbs(r))
	})
}

// TestSettingsClosedUnderTheWelcome covers the Settings view closing as the Welcome dialog opens
// in its place.
//
// Closing the Welcome dialog shows the open tab, the Albums view, and not the Settings view.
func TestSettingsClosedUnderTheWelcome(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)

		r.Send(ask.WelcomeMsg{})
		require.Contains(t, r.Frame(), "Welcome to gofi")

		r.Press(keymap.Esc)
		require.NotContains(t, r.Frame(), "Welcome to gofi", "esc closes the Welcome dialog")
		assert.NotContains(t, r.Frame(), settingsTitle)
		assert.Equal(t, []string{"Albums"}, crumbs(r))
	})
}

// TestSettingsRescan covers Rescan now going through the running gofi's scanner.
//
// A TUI without one scans nothing. A failed scan is logged, and a canceled one is not.
func TestSettingsRescan(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		none, _ := settingsRig(t, nil)
		assert.Nil(t, none.Update(pane.ActionMsg{Act: pane.ActionRescan}), "nothing to scan with")

		busy := errors.New("a scan of the music folders is running")
		scanner := viewmocks.NewMockScanner(t)
		scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(source.ScanResult{}, busy).Once()

		r, logs := settingsRig(t, func(opts *assembly.Options) { opts.Hooks.Scanner = scanner })

		r.Send(pane.ActionMsg{Act: pane.ActionRescan})
		assert.Contains(t, logs.String(), busy.Error())

		logs.Reset()
		scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(source.ScanResult{}, context.Canceled).Once()
		r.Send(pane.ActionMsg{Act: pane.ActionRescan})
		assert.Empty(t, logs.String(), "a canceled scan is not logged")
	})
}

// TestSettingsMsgsWithoutTheView covers the Settings view's messages once it closed.
//
// The TUI takes them and drops them. They are a write and a read that land after the view closed,
// and the links and checks it asked for. A failure in one of them is still logged, such as a write
// that fails once the store closed.
//
// A change to the stations is no message of the Settings view's, and the Radio view lists the
// stations again after it.
func TestSettingsMsgsWithoutTheView(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, logs := settingsRig(t, nil)

		// The view's write of the setting under the cursor, and its read as it opens again, land
		// once it closed.
		r.ClickText("Playback")

		col, row := r.Cell("Album   Auto")
		time.Sleep(rig.ClickApart)

		write := tea.Batch(
			r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}),
			r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}),
		)
		closed := designtest.RunCmds(write)
		closeSettings(t, r)

		read := designtest.RunCmds(r.Update(r.Key(keymap.Settings)))
		closeSettings(t, r)

		assert.Equal(t, []string{"settings.writtenMsg"}, typesOf(closed), "a click on Album writes the ReplayGain setting")
		assert.Contains(t, typesOf(read), "settings.readMsg", "the view reads the settings as it opens")

		// 6 opens the Radio view, which lists the stations.
		r.Press("6")
		require.Contains(t, r.Frame(), "╭─ Radio")

		shown := r.Frame()

		for _, msg := range slices.Concat(closed, read, []tea.Msg{
			scrobbling.LinksMsg{Err: errFake},
			ask.ScrobbleChangedMsg{},
			desktop.CheckMsg{},
		}) {
			assert.Nil(t, r.Update(msg), "%T", msg)
		}

		assert.Contains(t, logs.String(), errFake.Error())
		assert.Equal(t, shown, r.Frame(), "no dialog opens without the view")

		kept := stations.NewLibrary(r.Session.Store)
		_, err := kept.AddStation(t.Context(), "Night Owl FM", "http://radio.test/owl", stations.Details{})
		require.NoError(t, err)
		require.NotContains(t, r.Frame(), "Night Owl FM", "the Radio view lists the stations it read")

		r.Send(ask.ChangedMsg{Kind: changes.KindStations})
		assert.Contains(t, r.Frame(), "Night Owl FM")

		// The same write fails once the store closed, and the failure is logged.
		require.NoError(t, r.Session.Close())

		failed := designtest.RunCmds(write)
		require.Equal(t, []string{"settings.writtenMsg"}, typesOf(failed))

		logs.Reset()

		shown = r.Frame()

		for _, msg := range failed {
			assert.Nil(t, r.Update(msg), "%T", msg)
		}

		assert.Contains(t, logs.String(), "could not change the setting")
		assert.Equal(t, shown, r.Frame(), "no dialog opens without the view")
	})
}

// typesOf names the types of messages, in order.
//
// Parameters:
//   - msgs: the messages.
//
// Returns:
//   - []string: the types, such as settings.readMsg.
func typesOf(msgs []tea.Msg) []string {
	types := make([]string, 0, len(msgs))
	for _, msg := range msgs {
		types = append(types, fmt.Sprintf("%T", msg))
	}

	return types
}

// TestThemeExport covers a click on Export… writing the theme under the Settings view's cursor.
//
// An info toast shows the theme's name over the file's path. A failure shows an error toast that
// says what went wrong, and the log keeps the failure.
func TestThemeExport(t *testing.T) {
	t.Parallel()

	// tests lists what the keeper gives with the toast that follows.
	tests := []struct {
		err   error
		name  string
		path  string
		mark  string
		title string
		body  string
	}{
		{
			name: "written", path: "~/.config/gofi/themes/exported/gofi-dark.toml", mark: infoMark,
			title: "Exported gofi Dark", body: "~/.config/gofi/themes/exported/gofi-dark.toml",
		},
		{
			name: "failed", err: errDiskFull, mark: style.GlyphFailed, title: "Could not export theme",
			body: "Disk full · L shows the log",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				keeper := &settingstest.ThemeFiles{ExportErr: tt.err, ExportPath: tt.path}
				r, _ := settingsRig(t, func(opts *assembly.Options) { opts.ThemeFiles = keeper })
				chosen := cursorTheme(t, r)

				export(t, r)
				require.Len(t, keeper.Exported, 1)
				assert.Equal(t, chosen, keeper.Exported[0].Name, "the theme under the cursor")

				shown := toasts(r)
				require.Len(t, shown, 1)
				assert.Equal(t, tt.mark, shown[0].mark)
				assert.Equal(t, tt.title, shown[0].title)
				assert.Equal(t, tt.body, strings.TrimRight(shown[0].body, " "))
			})
		})
	}
}

// TestThemeExportLog covers a failed export logged once with its error.
func TestThemeExportLog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, logs := settingsRig(t, func(opts *assembly.Options) {
			opts.ThemeFiles = &settingstest.ThemeFiles{ExportErr: errDiskFull}
		})

		r.Click(r.Cell("Export…"))

		assert.Equal(t, 1, strings.Count(logs.String(), "could not export the theme"))
		assert.Contains(t, logs.String(), errDiskFull.Error())
	})
}

// TestThemeExportLongPath covers a path too long for the toast, cut from its start so the file's
// name shows.
func TestThemeExportLongPath(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		path := "~/.config/gofi/themes/exported/catppuccin-macchiato-imported-2.toml"
		r, _ := settingsRig(t, func(opts *assembly.Options) { opts.ThemeFiles = &settingstest.ThemeFiles{ExportPath: path} })

		r.Click(r.Cell("Catppuccin Macchiato"))
		export(t, r)

		shown := toasts(r)
		require.Len(t, shown, 1)
		assert.Equal(t, "Exported Catppuccin Macchiato", shown[0].title)
		assert.True(t, strings.HasPrefix(shown[0].body, "…"), "the start is cut: %q", shown[0].body)
		assert.True(t, strings.HasSuffix(shown[0].body, "/catppuccin-macchiato-imported-2.toml"), "%q", shown[0].body)
	})
}

// TestThemeExportNothing covers the exports that write nothing.
//
// One runs with the Settings view closed. The other runs with nothing to write themes with.
func TestThemeExportNothing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &settingstest.ThemeFiles{}
		closed, _ := settingsRig(t, func(opts *assembly.Options) { opts.ThemeFiles = keeper })
		col, row := closed.Cell("Export…")

		closeSettings(t, closed)

		click := tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}
		assert.Nil(t, closed.Update(click), "the Settings view is closed")
		assert.Empty(t, toasts(closed))

		none, _ := settingsRig(t, nil)
		col, row = none.Cell("Export…")

		assert.Nil(t, none.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}), "nothing writes themes")
		assert.Empty(t, toasts(none))
		assert.Empty(t, keeper.Exported)
	})
}

// TestSettingsZones covers the Settings view's theme list and appearance choice under the mouse.
//
// A click on a theme previews it, a double-click keeps it, and the wheel moves the cursor and
// previews the theme under it. A click on an appearance choice previews that appearance.
func TestSettingsZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		latte, mocha := paletteOf(t, "catppuccin-latte"), paletteOf(t, "catppuccin-mocha")

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.State()))
		r.Click(r.Cell("⚙ Settings"))
		require.Contains(t, r.Frame(), settingsTitle)

		col, row := r.Cell("Catppuccin Latte")
		r.Click(col, row)

		assert.Equal(t, "Catppuccin Latte", cursorTheme(t, r))
		assert.True(t, paints(t, r, "catppuccin-latte"), "the click previews the theme")

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelUp, Mod: 0})

		previewed := cursorTheme(t, r)
		assert.NotEqual(t, "Catppuccin Latte", previewed, "the wheel moves the cursor")

		r.ClickAlone(col, row)
		r.Click(col, row)

		assert.Equal(t, "Catppuccin Latte", cursorTheme(t, r))

		closeSettings(t, r)

		assert.True(t, paints(t, r, "catppuccin-latte"), "the double-click keeps the theme")

		r.Click(r.Cell("⚙ Settings"))

		_, choice := r.Cell("Auto")
		pill := func(label string) int {
			at := strings.Index(r.Lines()[choice], " "+label+" ")
			require.GreaterOrEqual(t, at, 0, "the %s choice shows", label)

			return canvas.Width(r.Lines()[choice][:at])
		}

		r.Click(pill("Dark"), choice)

		picked := designtest.StyleCode(t, mocha.Style(theme.AccentFg, theme.Accent, true))
		assert.Equal(t, picked, designtest.StyleAt(t, r.Rows()[choice], "Dark"), "the dark appearance is picked")
		assert.NotEqual(t, picked, designtest.StyleAt(t, r.Rows()[choice], "Light"), "the light appearance is not")
		assert.True(t, paints(t, r, "catppuccin-mocha"), "the dark appearance paints Catppuccin Mocha")
		assert.False(t, paints(t, r, "catppuccin-latte"))

		r.Click(pill("Light"), choice)

		picked = designtest.StyleCode(t, latte.Style(theme.AccentFg, theme.Accent, true))
		assert.Equal(t, picked, designtest.StyleAt(t, r.Rows()[choice], "Light"), "the light appearance is picked")
		assert.NotEqual(t, picked, designtest.StyleAt(t, r.Rows()[choice], "Dark"), "the dark appearance is not")
		assert.True(t, paints(t, r, "catppuccin-latte"), "the light appearance paints Catppuccin Latte")
		assert.Contains(t, r.Lines()[choice], "Light")
	})
}

// TestSettingsMouse covers the Settings view's sections under the mouse.
//
// A click on a section of the list opens it and names the breadcrumb. The wheel over its lines
// moves the cursor.
func TestSettingsMouse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)
		pal := designtest.Palette(t)

		r.Click(r.Cell("Advanced"))
		assert.Equal(t, []string{caption.SettingsLabel, "Advanced"}, crumbs(r))

		r.Press(keymap.Esc)
		assert.Contains(t, r.Frame(), settingsTitle,
			"the section's controls have focus, so esc goes back to the section list")

		col, row := r.Cell("Mouse ")
		_, cover := r.Cell("Cover art")
		cursor := designtest.StyleCode(t, pal.CursorBold)
		require.NotEqual(t, cursor, designtest.StyleAt(t, r.Rows()[cover], "Cover art"))

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, cursor, designtest.StyleAt(t, r.Rows()[cover], "Cover art"), "the wheel moves the cursor")
	})
}

// TestSettingsTyping covers the Terminal picker.
//
// Its menu takes the keys. Custom command opens its field. There q and ? type rather than close
// the TUI or open the help overlay. A paste goes in, and enter writes it.
func TestSettingsTyping(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := settingsRig(t, nil)

		r.Click(r.Cell("Desktop"))

		for range 5 {
			r.Press(keymap.Down)
		}

		r.Press(keymap.Enter)
		require.Contains(t, r.Frame(), "Custom command", "the Terminal menu takes the keys")

		// The menu lists System default, the terminals found, and Custom command, which is last.
		for range 8 {
			r.Press(keymap.Down)
		}

		r.Press(keymap.Enter)
		require.NotContains(t, r.Frame(), "Custom command", "the custom command's field takes the keys")

		for _, key := range []string{"ctrl+u", "q", "?"} {
			msgs := delivered(r.Update(r.Key(key)))
			assert.NotContains(t, msgs, tea.Msg(tea.QuitMsg{}), key)

			for _, msg := range msgs {
				r.Send(msg)
			}
		}

		assert.NotContains(t, r.Frame(), helpTitle, "? types into the field")

		r.Send(tea.PasteMsg{Content: " -e"})
		r.Press(keymap.Enter)

		value, err := r.Session.Settings.Get(t.Context(), "desktop.terminal")
		require.NoError(t, err)
		assert.Equal(t, "q? -e", value.Text)
	})
}
