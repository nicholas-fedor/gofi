// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themes_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/nicholas-fedor/gofi/internal/cause"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	gofisettings "github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themekeeper "github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	keyringmocks "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
)

// flowRig is the whole TUI with what it logged.
type flowRig struct {
	*rig.Rig

	// log holds what the TUI logged.
	log *strings.Builder
}

// shownToast is a toast as the frame shows it.
type shownToast struct {
	// title is the toast's title.
	title string
	// body is the toast's body.
	body string
	// kind is the kind its mark shows.
	kind ask.Kind
}

// listedTheme is a row of the Settings view's theme list as the frame shows it.
type listedTheme struct {
	// name is the theme's name.
	name string
	// kept reports whether the row shows the mark of the theme the settings keep.
	kept bool
	// cursor reports whether the cursor is on the row.
	cursor bool
}

// logLine is a line the TUI logged, as zerolog writes it.
type logLine struct {
	// Message is the line's message.
	Message string `json:"message"`
	// Error is the line's error, or empty for none.
	Error string `json:"error"`
}

// fallbackMessage is the message the TUI logs as it paints with the gofi theme in place of a
// theme it does not know.
const fallbackMessage = "using the gofi theme"

// saveFailedTitle is the title of the toast of a theme the editor did not save.
const saveFailedTitle = "Could not save theme"

// toastBodyWidth is how many cells a toast's body takes.
const toastBodyWidth = 46

var (
	// errDiskFull is a save that fails.
	errDiskFull = cause.Mark(errors.New("no space left on device"), cause.DiskFull)
	// toastPattern matches the top row of a toast and captures its mark and its title.
	toastPattern = regexp.MustCompile(`╭─ (` + style.GlyphFailed + `|` + style.GlyphSignIn + `|i) (.+?) ─+╮`)
	// listPattern matches a row of the Settings view's theme list and captures its mark and the
	// theme's name.
	listPattern = regexp.MustCompile(`│  ([ ●]) (\S.*?) +(?:dark|light|auto) `)
	// namePattern matches the theme editor's row of the name and the appearance. It captures the
	// whole name, which the field's blank cells part from Appearance.
	namePattern = regexp.MustCompile(`│  Name   (\S(?:.*?\S)?)  +Appearance `)
)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// editorRig returns the TUI in the full layout with the Settings view open on gofi Dark, which
// keeps themes with keeper.
//
// A theme the user saved, Dusk, follows the built-in themes.
//
// Parameters:
//   - t: the test.
//   - keeper: keeps the themes.
//
// Returns:
//   - *flowRig: the rig.
func editorRig(t *testing.T, keeper *settings.ThemeFiles) *flowRig {
	t.Helper()

	return editorRigWith(t, keeper, func(*assembly.Options) {})
}

// editorRigWith returns the editor rig over options that a function changes further, such as by
// giving the TUI a secrets store.
//
// Parameters:
//   - t: the test.
//   - keeper: keeps the themes.
//   - change: changes the options further.
//
// Returns:
//   - *flowRig: the rig.
func editorRigWith(t *testing.T, keeper *settings.ThemeFiles, change func(opts *assembly.Options)) *flowRig {
	t.Helper()

	logged := &strings.Builder{}
	r := rig.New(t, &rig.Config{
		Settings: nil, Sources: nil, HoldTimers: true,
		Options: func(opts *assembly.Options) {
			opts.Log = zerolog.New(logged)
			opts.ThemeFiles, opts.ReadTheme = keeper, keeper.ReadTheme
			opts.Hooks.Dirs.Config = t.TempDir()

			_, err := themekeeper.SaveDir(opts.Hooks.Dirs.Themes(), settings.UserTheme(t))
			require.NoError(t, err)

			change(opts)
		},
	})

	r.Size(120, 36)
	r.Press(keymap.Settings)
	require.Contains(t, r.Frame(), "╭─ Settings")

	return &flowRig{Rig: r, log: logged}
}

// openedEditor asserts that the theme editor shows over the screen.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func openedEditor(t *testing.T, r *rig.Rig) {
	t.Helper()

	shown := r.Frame()
	require.True(t, strings.Contains(shown, "╭─ New theme ─") || strings.Contains(shown, "╭─ Edit theme ─"),
		"the theme editor is open")
}

// editedEditor returns the editor rig's theme editor of a copy, opened with n.
//
// The board's accent is typed into the hex field, which has focus.
//
// Parameters:
//   - t: the test.
//   - keeper: keeps the themes.
//
// Returns:
//   - *flowRig: the rig.
func editedEditor(t *testing.T, keeper *settings.ThemeFiles) *flowRig {
	t.Helper()

	return editOn(t, editorRig(t, keeper))
}

// editOn opens the theme editor of a copy over an editor rig with n, and types the board's accent
// into the hex field, which has focus.
//
// Parameters:
//   - t: the test.
//   - r: the editor rig.
//
// Returns:
//   - *flowRig: the rig.
func editOn(t *testing.T, r *flowRig) *flowRig {
	t.Helper()

	r.Press("n")
	openedEditor(t, r.Rig)

	r.Click(r.Cell(string(theme.Tokens()[settings.BoardAccentRow]) + "  "))
	r.Click(hexField(t, r.Rig))
	r.Press(keymap.ClearLine)
	r.Send(tea.PasteMsg{Content: settings.BoardAccent})
	require.Equal(t, settings.BoardAccent, listedValue(t, r.Rig, theme.Accent))

	return r
}

// editorTitled asserts that the screen shows the theme editor under a title.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: New theme or Edit theme.
func editorTitled(t *testing.T, r *rig.Rig, title string) {
	t.Helper()

	assert.Contains(t, r.Frame(), "╭─ "+title+" ─")
}

// readThemesFor changes the settings to a pick and hands the TUI the change, as the program
// would.
//
// It runs the commands the change starts one at a time, as [rig.Rig.Run] does, and hands the TUI
// every message they deliver but one. The message held back is the one delivered by the command
// that read the themes directory.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - keeper: the keeper the TUI reads the themes directory with.
//   - pick: the theme and appearance the settings hold.
//
// Returns:
//   - tea.Msg: the themes read, which the TUI has not taken in yet.
func readThemesFor(t *testing.T, r *rig.Rig, keeper *settings.ThemeFiles, pick theme.Pick) tea.Msg {
	t.Helper()

	loads := keeper.Loads

	cmd := changeSettings(t, r, pick)
	require.NotNil(t, cmd, "an unknown theme reads the themes directory")

	var read []tea.Msg

	waiting := []tea.Cmd{cmd}
	for len(waiting) > 0 {
		next := waiting[0]
		waiting = waiting[1:]

		if next == nil {
			continue
		}

		before := keeper.Loads

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			waiting = append(waiting, msg...)
		default:
			if keeper.Loads > before {
				read = append(read, msg)

				continue
			}

			r.Send(msg)
		}
	}

	require.Len(t, read, 1)
	require.Equal(t, loads+1, keeper.Loads, "the change reads the themes directory once")

	return read[0]
}

// changeSettings keeps a pick in the session's settings and hands the TUI the change, as the
// program would.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - pick: the theme and appearance.
//
// Returns:
//   - tea.Cmd: the command the change starts, which has not run.
func changeSettings(t *testing.T, r *rig.Rig, pick theme.Pick) tea.Cmd {
	t.Helper()

	_, err := r.Session.Settings.SetAll(t.Context(), map[string][]string{
		gofisettings.ThemeKey: {pick.Name}, gofisettings.AppearanceKey: {pick.Mode},
	})
	require.NoError(t, err)

	return r.Update(live.SettingsMsg{Pick: pick})
}

// assertPaints asserts that a theme paints the frame.
//
// It reads the header's text and accent over the surface, and the text over the background.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - th: the theme.
//   - msgAndArgs: what the assertions say when they fail.
func assertPaints(t *testing.T, r *rig.Rig, th *theme.Theme, msgAndArgs ...any) {
	t.Helper()

	pal := style.New(th)
	header := r.Rows()[0]

	assert.Equal(t, designtest.SGR(pal.Style(theme.Text, theme.Surface, false)),
		designtest.CellStyle(t, header, 0), msgAndArgs...)
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Surface, true)),
		designtest.StyleAt(t, header, "gofi"), msgAndArgs...)
	assert.Contains(t, r.Screen().View().Content, designtest.SGR(pal.Style(theme.Text, theme.Background, false)),
		msgAndArgs...)
}

// shownToasts returns the toasts the frame shows, top down, and fails the test for a toast whose
// mark does not show bold in its kind's color in the theme.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - th: the theme that paints the frame.
//
// Returns:
//   - []shownToast: the toasts.
func shownToasts(t *testing.T, r *rig.Rig, th *theme.Theme) []shownToast {
	t.Helper()

	pal := style.New(th)
	lines, rows := r.Lines(), r.Rows()

	var shown []shownToast

	for at, line := range lines {
		match := toastPattern.FindStringSubmatchIndex(line)
		if match == nil || at+1 >= len(lines) {
			continue
		}

		kind, tone := ask.Info, theme.Accent

		switch line[match[2]:match[3]] {
		case style.GlyphFailed:
			kind, tone = ask.Error, theme.Error
		case style.GlyphSignIn:
			kind, tone = ask.Warning, theme.Warning
		default:
			// The "i" marks an info toast.
		}

		assert.Equal(t, designtest.SGR(pal.Style(tone, theme.Surface, true)),
			designtest.CellStyle(t, rows[at], canvas.Width(line[:match[2]])), "the mark shows bold in its kind's color")

		left := len([]rune(line[:match[0]]))
		below := []rune(lines[at+1])
		body := string(below[min(left+2, len(below)):min(left+2+toastBodyWidth, len(below))])

		shown = append(shown, shownToast{
			title: line[match[4]:match[5]], body: strings.TrimRight(body, " "), kind: kind,
		})
	}

	return shown
}

// themeList returns the rows of the Settings view's theme list the frame shows, top down.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - th: the theme that paints the frame, whose selection colors mark the cursor.
//
// Returns:
//   - []listedTheme: the rows.
func themeList(t *testing.T, r *rig.Rig, th *theme.Theme) []listedTheme {
	t.Helper()

	pal := style.New(th)
	selected := designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true))
	lines, rows := r.Lines(), r.Rows()

	var listed []listedTheme

	for at, line := range lines {
		match := listPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		listed = append(listed, listedTheme{
			name: match[2], kept: match[1] == "●", cursor: designtest.StyleAt(t, rows[at], match[2]) == selected,
		})
	}

	return listed
}

// listedNamed returns the rows of the theme list that name a theme.
//
// Parameters:
//   - listed: the rows.
//   - name: the theme's name.
//
// Returns:
//   - []listedTheme: the rows with that name.
func listedNamed(listed []listedTheme, name string) []listedTheme {
	var named []listedTheme

	for _, row := range listed {
		if row.name == name {
			named = append(named, row)
		}
	}

	return named
}

// listedValue returns the color the theme editor's token list shows for a token.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - tok: the token.
//
// Returns:
//   - string: the color, as the list shows it.
func listedValue(t *testing.T, r *rig.Rig, tok theme.Token) string {
	t.Helper()

	pattern := regexp.MustCompile(`\s` + regexp.QuoteMeta(string(tok)) + ` +(#[0-9A-Fa-f]{6})\s`)

	match := pattern.FindStringSubmatch(r.Frame())
	require.NotNil(t, match, "the editor lists %s", tok)

	return match[1]
}

// draftName returns the name the theme editor's name field shows.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the whole name, without the blank cells after it.
func draftName(t *testing.T, r *rig.Rig) string {
	t.Helper()

	match := namePattern.FindStringSubmatch(r.Frame())
	require.NotNil(t, match, "the editor shows the name field")

	return match[1]
}

// hexField returns the cell of the theme editor's hex field.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - col: the column of the field's first cell.
//   - row: its row.
func hexField(t *testing.T, r *rig.Rig) (col, row int) {
	t.Helper()

	_, row = r.Cell(" R  ‹")
	line := r.Lines()[row]

	at := strings.Index(line, "#")
	require.GreaterOrEqual(t, at, 0, "the hex field shows")

	return canvas.Width(line[:at]), row
}

// stepper returns the cells of the theme editor's R stepper.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - minus: the column of its ‹.
//   - plus: the column of its ›.
//   - row: its row.
func stepper(t *testing.T, r *rig.Rig) (minus, plus, row int) {
	t.Helper()

	_, row = r.Cell(" R  ‹")
	line := r.Lines()[row]

	at := strings.Index(line, " R  ‹")
	minusAt := at + len(" R  ")
	plusAt := minusAt + strings.Index(line[minusAt:], "›")

	return canvas.Width(line[:minusAt]), canvas.Width(line[:plusAt]), row
}

// fallbacks returns the errors of the lines that say the TUI paints with the gofi theme, in the
// order the TUI logged them.
//
// Parameters:
//   - t: the test.
//   - logged: what the TUI logged, one JSON object a line.
//
// Returns:
//   - []string: the errors, each naming the theme the TUI did not know.
func fallbacks(t *testing.T, logged string) []string {
	t.Helper()

	var errs []string

	for raw := range strings.Lines(logged) {
		var line logLine
		require.NoError(t, json.Unmarshal([]byte(raw), &line))

		if line.Message == fallbackMessage {
			errs = append(errs, line.Error)
		}
	}

	return errs
}

// builtin returns a built-in theme.
//
// Parameters:
//   - t: the test.
//   - id: the theme's ID.
//
// Returns:
//   - *theme.Theme: the theme.
func builtin(t *testing.T, id string) *theme.Theme {
	t.Helper()

	th, err := theme.Resolve(settings.BuiltinThemes(t), id, theme.Dark)
	require.NoError(t, err)

	return th
}

// importedTheme returns a theme as an import keeps it, under an ID of its own.
//
// It is Rosé Pine Moon's colors named Dusk. A frame painted with it differs from one painted with
// gofi Dark.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *theme.Theme: the theme.
func importedTheme(t *testing.T) *theme.Theme {
	t.Helper()

	th := builtin(t, "rose-pine-moon")
	th.ID, th.Name = "dusk", "Dusk"

	return th
}

// withValue returns a dark copy of a theme with one color changed.
//
// Parameters:
//   - t: the test.
//   - th: the theme.
//   - tok: the token whose color changes.
//   - hex: the new color.
//
// Returns:
//   - *theme.Theme: the copy.
func withValue(t *testing.T, th *theme.Theme, tok theme.Token, hex string) *theme.Theme {
	t.Helper()

	values := make(map[theme.Token]string, len(theme.Tokens()))
	for _, each := range theme.Tokens() {
		values[each] = th.Value(each)
	}

	values[tok] = hex

	changed, err := theme.New(th.ID, th.Name, theme.Dark, values)
	require.NoError(t, err)

	return changed
}

// TestThemeEditorOpens covers n and New theme… opening the editor on a copy of the theme under the
// cursor. The editor paints the screen and takes the keys the player binds. It puts the screen back
// as esc closes it. e on a built-in theme opens a copy too. e on a theme the user saved opens Edit
// theme on it. A TUI with nothing to keep themes with opens nothing.
func TestThemeEditorOpens(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := editorRig(t, &settings.ThemeFiles{})
		before := builtin(t, "gofi-dark")
		assertPaints(t, r.Rig, before)

		r.Press("n")

		openedEditor(t, r.Rig)
		editorTitled(t, r.Rig, "New theme")
		assert.Equal(t, "gofi Dark copy", draftName(t, r.Rig))

		r.Press(keymap.NextFocus, keymap.NextFocus, keymap.Right)
		assertPaints(t, r.Rig, withValue(t, before, theme.Background, "#0F1416"), "the screen paints in the draft")
		r.Press(keymap.Left)

		r.Press(keymap.Space, "1")
		editorTitled(t, r.Rig, "New theme")
		assert.Equal(t, "#0E1416", listedValue(t, r.Rig, theme.Background), "the editor takes the keys")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")
		assert.Contains(t, r.Lines()[0], "gofi › Settings", "the player and the views get no key")
		assertPaints(t, r.Rig, before, "the screen paints as before")

		r.Click(r.Cell("New theme…"))
		openedEditor(t, r.Rig)
		editorTitled(t, r.Rig, "New theme")
		r.Press(keymap.Esc)

		r.Press("e")
		openedEditor(t, r.Rig)
		editorTitled(t, r.Rig, "New theme")
		r.Press(keymap.Esc)

		r.Press("G")
		r.Press("e")
		editorTitled(t, r.Rig, "Edit theme")
		assert.Equal(t, "Dusk", draftName(t, r.Rig))
		r.Press(keymap.Esc)

		bare := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: false})
		bare.Size(120, 36)
		bare.Press(keymap.Settings)
		assert.Nil(t, bare.Update(ask.EditThemeMsg{Theme: before, InPlace: false}))
		assert.NotContains(t, bare.Frame(), "╭─ New theme ─")
	})
}

// TestThemeEditorRefused covers a window smaller than the full layout opening no editor, with a
// warning toast that says how large a window the editor needs and how large this one is.
func TestThemeEditorRefused(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark := builtin(t, "gofi-dark")
		r := editorRig(t, &settings.ThemeFiles{})
		r.Size(80, 24)
		require.Contains(t, r.Frame(), "╭─ Settings")

		cmd := r.Update(ask.EditThemeMsg{Theme: dark, InPlace: false})
		assert.NotNil(t, cmd, "the toast's timer starts")
		r.Run(cmd)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")

		shown := shownToasts(t, r.Rig, dark)
		require.Len(t, shown, 1)
		assert.Equal(t, ask.Warning, shown[0].kind)
		assert.Equal(t, "Theme editor needs 120×28", shown[0].title)
		assert.Equal(t, "This window is 80×24", shown[0].body)
	})
}

// TestThemeEditorShrinks covers a window shrunk below the full layout keeping the editor and its
// edits while it neither draws it nor takes clicks or keys. The window grown back shows it again.
func TestThemeEditorShrinks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := editedEditor(t, &settings.ThemeFiles{})

		r.Size(80, 24)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")

		r.Click(r.Cell("Playback"))
		assert.Contains(t, r.Lines()[0], "Settings › Playback", "a click reaches the view beneath")

		r.Press("x")

		r.Size(120, 36)
		editorTitled(t, r.Rig, "New theme")
		assert.NotContains(t, r.Frame(), settings.BoardAccent+"x", "the hidden editor takes no key")

		r.Press("x")
		assert.Contains(t, r.Frame(), settings.BoardAccent+"x")
		assert.Equal(t, settings.BoardAccent, listedValue(t, r.Rig, theme.Accent), "the edits are kept")
	})
}

// TestThemeEditorSaved covers a new theme saved. The editor closes. The theme joins the TUI's
// themes and the Settings view's list with the cursor on it, in use and kept. The screen paints in
// it, and an info toast gives the file's path. The theme has the board's accent. A frame painted
// with it differs from one painted with gofi Dark.
func TestThemeEditorSaved(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &settings.ThemeFiles{SavePath: "/nowhere/themes/gofi-dark-copy.toml"}
		r := editedEditor(t, keeper)

		col, row := r.Cell(" Save ")
		r.Click(col+1, row)

		require.Len(t, keeper.Created, 1)
		saved := keeper.Created[0]
		assert.Equal(t, settings.BoardAccent, saved.Value(theme.Accent))
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")
		assertPaints(t, r.Rig, saved)

		listed := listedNamed(themeList(t, r.Rig, saved), saved.Name)
		require.Len(t, listed, 1)
		assert.True(t, listed[0].cursor, "the cursor is on the saved theme")
		assert.True(t, listed[0].kept, "the saved theme is kept")

		shown := shownToasts(t, r.Rig, saved)
		require.Len(t, shown, 1)
		assert.Equal(t, ask.Info, shown[0].kind)
		assert.Equal(t, "Saved theme gofi Dark copy", shown[0].title)
		assert.Equal(t, keeper.SavePath, shown[0].body)

		r.Press(keymap.Settings)
		assert.NotContains(t, r.Frame(), "╭─ Settings")
		assertPaints(t, r.Rig, saved, "the saved theme stays in use")

		ui, err := r.Session.Settings.Interface(t.Context())
		require.NoError(t, err)
		assert.Equal(t, saved.ID, ui.Theme, "the saved theme is kept")
	})
}

// TestThemeEditorReplaced covers a theme the user saved, changed and saved again. It goes over
// its own file and takes its old place in the TUI's themes and the Settings view's list.
func TestThemeEditorReplaced(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &settings.ThemeFiles{SavePath: "/nowhere/themes/dusk.toml"}
		r := editorRig(t, keeper)

		r.Press("G")
		r.Press("e")
		editorTitled(t, r.Rig, "Edit theme")

		r.Click(hexField(t, r.Rig))
		r.Press(keymap.ClearLine)
		r.Send(tea.PasteMsg{Content: "#000000"})

		saveCol, saveRow := r.Cell(" Save ")
		r.Click(saveCol+1, saveRow)

		require.Len(t, keeper.Replaced, 1)
		assert.Empty(t, keeper.Created)

		replaced := keeper.Replaced[0]
		assert.Equal(t, "#000000", replaced.Value(theme.Background))
		assertPaints(t, r.Rig, replaced)

		listed := themeList(t, r.Rig, replaced)
		require.GreaterOrEqual(t, len(listed), 2)
		assert.Len(t, listedNamed(listed, "Dusk"), 1, "the list holds the theme once")
		assert.Equal(t, []string{"One Light", "Dusk"}, []string{listed[len(listed)-2].name, listed[len(listed)-1].name},
			"the list holds it where it was")
		assert.True(t, listed[len(listed)-1].cursor, "the cursor is on it")
	})
}

// TestThemeEditorSaveFails covers a failed save keeping the editor open with its edits. The failure
// is logged. An error toast over the open editor reports it and points at the log. A theme saved
// while the Settings view is closed paints the screen and is the theme in use. A name taken
// meanwhile raises no toast.
func TestThemeEditorSaveFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark := builtin(t, "gofi-dark")
		keeper := &settings.ThemeFiles{SaveErr: errDiskFull}
		r := editorRig(t, keeper)
		r.Press("n")

		saveCol, saveRow := r.Cell(" Save ")
		r.Click(saveCol+1, saveRow)

		editorTitled(t, r.Rig, "New theme")
		assert.Contains(t, r.log.String(), "could not save the theme")
		assert.Contains(t, r.log.String(), errDiskFull.Error(), "the log holds why the save failed")

		shown := shownToasts(t, r.Rig, dark)
		require.Len(t, shown, 1)
		assert.Equal(t, ask.Error, shown[0].kind)
		assert.Equal(t, saveFailedTitle, shown[0].title)
		assert.Equal(t, "Disk full · L shows the log", shown[0].body)

		closed := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: false})
		closed.Size(120, 36)
		closed.Send(ask.ThemeSavedMsg{
			Err: nil, Owner: nil, Saved: settings.UserTheme(t), Path: "/nowhere/dusk.toml", Gen: 0,
		})
		assertPaints(t, closed, settings.UserTheme(t), "the saved theme paints the screen")
		closed.Press(keymap.Settings)

		dusk := listedNamed(themeList(t, closed, dark), "Dusk")
		require.Len(t, dusk, 1)
		assert.True(t, dusk[0].kept, "the saved theme is in use")

		taken := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: false})
		taken.Size(120, 36)
		assert.Nil(t, taken.Update(ask.ThemeSavedMsg{
			Err: themekeeper.ErrThemeTaken, Owner: nil, Saved: nil, Path: "", Gen: 0,
		}))
		assert.Empty(t, shownToasts(t, taken, dark), "the editor says the name is taken")
	})
}

// TestToastOverEditor covers a click on the toast of a failed save, which shows over the theme
// editor. The click dismisses the toast and leaves the editor open.
func TestToastOverEditor(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark := builtin(t, "gofi-dark")
		r := editorRig(t, &settings.ThemeFiles{SaveErr: errDiskFull})
		r.Press("n")
		r.Press(keymap.Save)
		require.Len(t, shownToasts(t, r.Rig, dark), 1)

		// The toast's top row lies over the editor's bottom border.
		r.Click(r.Cell(saveFailedTitle))
		assert.Empty(t, shownToasts(t, r.Rig, dark), "the click dismisses the toast")
		editorTitled(t, r.Rig, "New theme")
	})
}

// TestThemeEditorZones covers the editor's controls taking clicks. A token row moves the cursor,
// and an arrow nudges. Cancel closes an editor with no changes. Another zone is not the editor's.
func TestThemeEditorZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := editorRig(t, &settings.ThemeFiles{})
		r.Press("n")
		openedEditor(t, r.Rig)

		col, row := r.Cell(string(theme.Accent) + "  ")
		assert.Nil(t, r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		assert.Nil(t, r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))

		minus, plus, steps := stepper(t, r.Rig)
		r.Click(plus, steps)
		assert.Equal(t, "#62E0EE", listedValue(t, r.Rig, theme.Accent), "the cursor moved to the accent")

		r.Click(minus, steps)

		cancelCol, cancelRow := r.Cell(" Cancel ")
		r.Click(cancelCol+1, cancelRow)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─", "back to the colors it opened with, Cancel closes at once")

		r.Click(r.Cell("New theme…"))
		openedEditor(t, r.Rig)
	})
}

// TestEditorHeldWithoutEdits covers the flows a theme editor lets open: one asked while the editor
// shows in the full layout, and one asked while a smaller window hides an editor without edits.
// Neither raises a toast. The flow dialog replaces the editor, which does not show again in the
// full layout.
//
// The rig leaves the toasts' timers waiting. A toast that either flow raised would then show once
// esc closes the Import theme dialog.
func TestEditorHeldWithoutEdits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark := builtin(t, "gofi-dark")
		r := editorRig(t, &settings.ThemeFiles{})
		r.Press("n")
		openedEditor(t, r.Rig)

		r.Send(ask.ImportThemeMsg{})
		assert.Contains(t, r.Frame(), "╭─ Import theme", "the Import theme dialog takes the editor's place")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), "╭─ Import theme")
		assert.Empty(t, shownToasts(t, r.Rig, dark), "the editor shows")

		r.Press("n")
		openedEditor(t, r.Rig)

		r.Size(80, 24)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")

		r.Send(ask.ImportThemeMsg{})
		assert.Contains(t, r.Frame(), "╭─ Import theme", "the Import theme dialog takes the editor's place")

		r.Size(120, 36)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─")
		assert.Contains(t, r.Frame(), "╭─ Import theme")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), "╭─ Import theme")
		assert.Empty(t, shownToasts(t, r.Rig, dark), "the editor holds no edits")
	})
}

// TestEditorHeldRefusesFlows covers a flow dialog asked for while a hidden theme editor holds
// unsaved edits. The dialog does not open, and the editor keeps its place and its edits. A warning
// toast says why. The editor shows again with its edits once the window grows back.
//
// The secrets store is a mock that expects no call. The test fails if a flow that cannot open
// calls the store.
func TestEditorHeldRefusesFlows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		draft := withValue(t, builtin(t, "gofi-dark"), theme.Accent, settings.BoardAccent)
		secrets := keyringmocks.NewMockKeeper(t)
		r := editOn(t, editorRigWith(t, &settings.ThemeFiles{}, func(opts *assembly.Options) { opts.Secrets = secrets }))

		r.Size(80, 24)
		require.NotContains(t, r.Frame(), "╭─ New theme ─")

		cmd := r.Update(ask.ImportThemeMsg{})
		assert.NotNil(t, cmd, "the toast's timer starts")
		r.Run(cmd)
		assert.NotContains(t, r.Frame(), "╭─ Import theme", "the Import theme dialog does not open")

		shown := shownToasts(t, r.Rig, draft)
		require.Len(t, shown, 1)
		assert.Equal(t, ask.Warning, shown[0].kind)
		assert.Equal(t, "Finish the theme first", shown[0].title)
		assert.Equal(t, "Make the window larger", shown[0].body)

		r.Send(tea.FocusMsg{})
		assert.Len(t, shownToasts(t, r.Rig, draft), 1, "the refusal's toast went up once")

		r.Send(ask.AddStationMsg{})
		assert.NotContains(t, r.Frame(), "╭─ Add station", "the Add station dialog does not open")
		assert.Len(t, shownToasts(t, r.Rig, draft), 1, "the refusal raises the same warning")

		r.Send(ask.SecretsMsg{Then: ask.AddSourceMsg{Kind: accounts.KindSubsonic}, Err: nil})
		assert.Len(t, shownToasts(t, r.Rig, draft), 1, "the gate raises the same warning")

		r.Size(120, 36)
		editorTitled(t, r.Rig, "New theme")
		assert.NotContains(t, r.Frame(), "╭─ Import theme")
		assert.NotContains(t, r.Frame(), "╭─ Add station")
		assert.Equal(t, settings.BoardAccent, listedValue(t, r.Rig, theme.Accent), "the edits are kept")
	})
}

// TestThemeEditorClosedZone covers a click on the theme editor's Cancel, opened from the Settings
// view, which closes an editor with no changes and gives the screen back to the Settings view.
func TestThemeEditorClosedZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := editorRig(t, &settings.ThemeFiles{})
		r.Press("n")
		openedEditor(t, r.Rig)

		col, row := r.Cell(" Cancel ")
		r.Click(col+1, row)
		assert.NotContains(t, r.Frame(), "╭─ New theme ─", "Cancel closes an editor with no changes")
		assert.Contains(t, r.Frame(), "╭─ Settings")
	})
}

// TestSettingsChangedReadsThemes covers ui.theme changing to a theme the TUI does not know, such as
// one gofi theme import kept while the TUI runs. The screen waits while the TUI reads the themes
// directory again, then paints with the theme. A theme still unknown after the read paints with the
// gofi theme, as at start, with no second read. A theme that did not load is logged.
func TestSettingsChangedReadsThemes(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark, dusk := builtin(t, "gofi-dark"), importedTheme(t)
		logged := &strings.Builder{}
		files := &settings.ThemeFiles{Loaded: []*theme.Theme{dusk}, LoadErr: errors.New("bad.toml: invalid")}
		r := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil, HoldTimers: false,
			Options: func(opts *assembly.Options) {
				opts.Log = zerolog.New(logged)
				opts.ThemeFiles = files
			},
		})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.QueueState()))

		read := readThemesFor(t, r, files, theme.Pick{Name: "dusk", Mode: theme.ModeDark})
		assertPaints(t, r, dark, "the screen waits for the themes")

		assert.Nil(t, r.Update(read))
		assertPaints(t, r, dusk, "the new theme paints the TUI")
		assert.Contains(t, logged.String(), "some imported themes did not load")

		assert.Nil(t, changeSettings(t, r, theme.Pick{Name: "dusk", Mode: theme.ModeDark}),
			"a theme the TUI knows reads nothing")

		r.Send(readThemesFor(t, r, files, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
		assertPaints(t, r, dark, "an unknown theme paints with the gofi theme")
		assert.Equal(t, 2, files.Loads)

		r.Send(readThemesFor(t, r, files, theme.Pick{Name: "nope", Mode: theme.ModeDark}))

		r.Press(keymap.Settings)
		r.Press("G")
		listed := themeList(t, r, dusk)
		assert.Len(t, listedNamed(listed, "Dusk"), 1, "a theme the TUI has joins it once")
		require.NotEmpty(t, listed)
		assert.Equal(t, "Dusk", listed[len(listed)-1].name)
	})
}

// TestSettingsChangedReadsThemesInSettings covers a theme read while the Settings view shows. The
// view lists it at the end with the preview and the cursor where they were. The pick becomes the
// one the view puts back as it closes.
func TestSettingsChangedReadsThemesInSettings(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dark, dusk := builtin(t, "gofi-dark"), importedTheme(t)
		files := &settings.ThemeFiles{Loaded: []*theme.Theme{dusk}}
		r := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil, HoldTimers: false,
			Options: func(opts *assembly.Options) { opts.ThemeFiles = files },
		})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.QueueState()))

		r.Press(keymap.Settings)
		require.Contains(t, r.Frame(), "╭─ Settings")

		before := listedNamed(themeList(t, r, dark), "gofi Dark")
		require.Len(t, before, 1)
		require.True(t, before[0].cursor)

		r.Send(readThemesFor(t, r, files, theme.Pick{Name: "dusk", Mode: theme.ModeDark}))
		assertPaints(t, r, dark, "the preview stays")

		after := listedNamed(themeList(t, r, dark), "gofi Dark")
		require.Len(t, after, 1)
		assert.True(t, after[0].cursor, "the cursor stays")

		r.Press("G")

		listed := themeList(t, r, dusk)
		require.NotEmpty(t, listed)
		assert.Equal(t, "Dusk", listed[len(listed)-1].name, "the list ends on the theme read")
		assert.True(t, listed[len(listed)-1].cursor)

		r.Press("g")
		assertPaints(t, r, dark)

		r.Press(keymap.Settings)
		assertPaints(t, r, dusk, "closing puts back the theme the settings hold")
	})
}

// TestSettingsChangedReadsThemesStale covers themes read for a pick the settings changed again
// meanwhile. The TUI takes the themes in, but keeps the later pick.
func TestSettingsChangedReadsThemesStale(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := &settings.ThemeFiles{Loaded: []*theme.Theme{importedTheme(t)}}
		r := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil, HoldTimers: false,
			Options: func(opts *assembly.Options) { opts.ThemeFiles = files },
		})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.QueueState()))

		read := readThemesFor(t, r, files, theme.Pick{Name: "dusk", Mode: theme.ModeDark})

		nord := builtin(t, "nord")
		r.Run(changeSettings(t, r, theme.Pick{Name: "nord", Mode: theme.ModeDark}))
		assertPaints(t, r, nord)

		r.Send(read)
		assertPaints(t, r, nord, "the later pick stays")

		r.Press(keymap.Settings)
		r.Press("G")

		listed := themeList(t, r, importedTheme(t))
		require.NotEmpty(t, listed)
		assert.Equal(t, "Dusk", listed[len(listed)-1].name, "the TUI knows the theme read")
	})
}

// TestSettingsChangedWithoutThemeFiles covers a TUI with no themes directory to read, which takes
// an unknown theme in at once and paints with the gofi theme.
//
// The TUI logs the name of the theme it keeps as it paints with the gofi theme. It keeps that name,
// so the same pick again repaints nothing.
func TestSettingsChangedWithoutThemeFiles(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		logged := &strings.Builder{}
		r := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil, HoldTimers: false,
			Options: func(opts *assembly.Options) { opts.Log = zerolog.New(logged) },
		})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.QueueState()))
		require.Empty(t, fallbacks(t, logged.String()))

		dusk := theme.Pick{Name: "dusk", Mode: theme.ModeDark}
		unknown := fmt.Sprintf("unknown theme: %q", dusk.Name)

		assert.Nil(t, changeSettings(t, r, dusk))
		assert.Equal(t, []string{unknown}, fallbacks(t, logged.String()), "the TUI takes dusk in")
		assertPaints(t, r, builtin(t, "gofi-dark"))

		assert.Nil(t, changeSettings(t, r, dusk))
		assert.Equal(t, []string{unknown}, fallbacks(t, logged.String()),
			"the TUI keeps dusk, so the same pick paints nothing again")
	})
}

// TestThemeEditorPaintsAsItOpens covers the screen painting in the editor's draft as soon as the
// editor opens, before any edit. The editor opens on a copy of Dusk over a screen in gofi Dark.
func TestThemeEditorPaintsAsItOpens(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := editorRig(t, &settings.ThemeFiles{})
		assertPaints(t, r.Rig, builtin(t, "gofi-dark"))

		dusk := importedTheme(t)
		r.Send(ask.EditThemeMsg{Theme: dusk, InPlace: false})
		openedEditor(t, r.Rig)
		assertPaints(t, r.Rig, dusk, "the screen paints in the draft as the editor opens")
	})
}

// TestDetectedAppearance covers the use of the terminal's appearance by what opens after it is
// known.
//
// With ui.appearance on auto and a light terminal, the first run's Welcome dialog names the light
// variant of the gofi theme. The Settings view's theme picker shows the same variant, and its list
// has its cursor on it.
func TestDetectedAppearance(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		welcome := rig.New(t, &rig.Config{
			Settings: map[string]string{gofisettings.AppearanceKey: theme.ModeAuto}, Options: nil, Sources: nil,
		})
		welcome.Size(120, 36)
		welcome.Send(tea.BackgroundColorMsg{Color: color.White})

		welcome.Send(ask.WelcomeMsg{})
		assert.Contains(t, welcome.Frame(), "gofi Light", "the first run resolves auto as light")

		r := rig.New(t, &rig.Config{
			Settings: map[string]string{gofisettings.AppearanceKey: theme.ModeAuto}, Options: nil, Sources: nil,
		})
		r.Size(120, 36)
		r.Send(tea.BackgroundColorMsg{Color: color.White})
		r.Press(keymap.Settings)

		assert.Contains(t, r.Frame(), "gofi Light ▾", "the Settings view resolves auto as light")
		assert.Contains(t, r.Frame(), "● gofi Light", "the list's cursor is on the light variant")
	})
}

// keepPick keeps a pick in a store through the themes and runs the write.
//
// Parameters:
//   - t: the test.
//   - store: the settings the pick is written to.
//   - pick: the pick.
//
// Returns:
//   - themes.SettingsSavedMsg: the outcome of the write.
func keepPick(t *testing.T, store gofisettings.Setter, pick theme.Pick) themes.SettingsSavedMsg {
	t.Helper()

	kept := themes.New(&themes.Deps{
		Log: nil, Files: nil, Store: store, Toasts: nil, Draft: nil, Settings: nil, Beneath: nil, Area: nil,
		Themes: nil, Name: "", Mode: "",
		Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
			return func() tea.Msg { return fn(t.Context()) }
		},
	})

	saved, ok := kept.KeepPick(pick)().(themes.SettingsSavedMsg)
	require.True(t, ok, "the write reports its outcome")

	return saved
}

// TestSavePick covers both settings being written, and a failed write wrapped with its cause.
//
// The pick is kept through [themes.Themes.KeepPick], whose write runs as its command runs.
func TestSavePick(t *testing.T) {
	t.Parallel()

	store := settings.NewSettingsStore()

	saved := keepPick(t, store, theme.Pick{Name: "nord", Mode: theme.ModeDark})
	require.NoError(t, saved.Err)
	assert.Equal(t, []string{"ui.theme=nord", "ui.appearance=dark"}, store.Writes())

	failed := errors.New("database is locked")
	store = settings.NewSettingsStore()
	store.Err = failed

	err := keepPick(t, store, theme.Pick{Name: "nord", Mode: theme.ModeDark}).Err
	require.ErrorIs(t, err, failed)
	assert.Contains(t, err.Error(), "keep theme")
	assert.Len(t, store.Writes(), 2, "a failed theme write still writes the appearance")
}
