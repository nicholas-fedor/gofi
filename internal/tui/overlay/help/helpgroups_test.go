// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help_test

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// boardCovers is a cover loader that knows one cover, of the album whose ref is cover.
type boardCovers struct {
	// cover is the cover it serves.
	cover image.Image
}

// coverRef is the ref of the one album with a cover.
const coverRef = "cover"

// boardCovers loads the covers of the style test.
var _ artwork.CoverLoader = boardCovers{}

// Load returns the cover of the album whose ref is cover.
//
// Parameters:
//   - album: the album's ref.
//
// Returns:
//   - [image.Image]: the cover.
//   - error: [source.ErrNoArt] for any other album.
func (c boardCovers) Load(
	_ context.Context, _ source.ArtFetcher, _, album string, _ image.Point,
) (image.Image, error) {
	if album != coverRef {
		return nil, source.ErrNoArt
	}

	return c.cover, nil
}

// Picture returns no file, since the style test draws the covers as cells.
//
// Returns:
//   - []byte: nil.
//   - error: [source.ErrNoArt].
func (c boardCovers) Picture(context.Context, source.ArtFetcher, string, string, image.Point) ([]byte, error) {
	return nil, source.ErrNoArt
}

// cutRows returns the part of each row inside box.
//
// Each row has one cell per rune.
//
// Parameters:
//   - rows: the rows.
//   - box: the box.
//
// Returns:
//   - []string: the cut rows.
func cutRows(rows []string, box layout.Rect) []string {
	cut := make([]string, 0, box.Height)

	for _, row := range rows[box.Row : box.Row+box.Height] {
		cut = append(cut, string([]rune(row)[box.Col:box.Col+box.Width]))
	}

	return cut
}

// outsideBox returns the rows with the cells inside box blanked.
//
// A test then compares two frames by what they show around the box, with one cell per rune in each
// row.
//
// Parameters:
//   - rows: the rows.
//   - box: the box.
//
// Returns:
//   - []string: the blanked rows.
func outsideBox(rows []string, box layout.Rect) []string {
	out := make([]string, 0, len(rows))

	for i, row := range rows {
		cells := []rune(row)
		if i >= box.Row && i < box.Row+box.Height {
			cells = append(append(cells[:box.Col:box.Col], []rune(strings.Repeat(" ", box.Width))...),
				cells[box.Col+box.Width:]...)
		}

		out = append(out, string(cells))
	}

	return out
}

// overlayBox returns where the help overlay shows on a frame, border included.
//
// Its title marks the top-left corner. The top-right corner ends that row, and the bottom-left
// corner ends the column below.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows.
//
// Returns:
//   - layout.Rect: the box.
func overlayBox(t *testing.T, rows []string) layout.Rect {
	t.Helper()

	for at, row := range rows {
		before, _, ok := strings.Cut(row, "╭─ Keyboard shortcuts")
		if !ok {
			continue
		}

		cells := []rune(row)
		col := len([]rune(before))
		width := slices.Index(cells[col:], '╮') + 1

		for end := at + 1; end < len(rows); end++ {
			if []rune(rows[end])[col] == '╰' {
				return layout.Rect{Col: col, Row: at, Width: width, Height: end - at + 1}
			}
		}
	}

	require.Fail(t, "the help overlay is not on the frame", strings.Join(rows, "\n"))

	return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}
}

// overlayInside returns the rows of the help overlay on a frame inside its border.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows.
//
// Returns:
//   - []string: the overlay's rows.
func overlayInside(t *testing.T, rows []string) []string {
	t.Helper()

	box := overlayBox(t, rows)

	return cutRows(rows, layout.Rect{Col: box.Col + 1, Row: box.Row + 1, Width: box.Width - 2, Height: box.Height - 2})
}

// headings returns the titles of the groups the help overlay on a frame shows, from the left.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows.
//
// Returns:
//   - []string: the titles.
func headings(t *testing.T, rows []string) []string {
	t.Helper()

	for _, row := range overlayInside(t, rows) {
		if strings.Contains(row, "GLOBAL") {
			return strings.Fields(row)
		}
	}

	require.Fail(t, "the help overlay shows no headings", strings.Join(rows, "\n"))

	return nil
}

// groupEntries returns the entries the help overlay on a frame lists under a group's heading.
//
// Each entry is its keys and what they do joined with a space, and the group is the rightmost
// column.
//
// Parameters:
//   - t: the test.
//   - rows: the frame's rows.
//   - title: the group's heading.
//
// Returns:
//   - []string: the entries, from the top.
func groupEntries(t *testing.T, rows []string, title string) []string {
	t.Helper()

	inside := overlayInside(t, rows)
	entries := []string{}

	for i, row := range inside {
		before, _, ok := strings.Cut(row, title)
		if !ok {
			continue
		}

		col := len([]rune(before))

		// A blank row parts the heading from the entries, and the entries end at the next blank.
		for _, entry := range inside[i+2:] {
			fields := strings.Fields(string([]rune(entry)[col:]))
			if len(fields) == 0 {
				break
			}

			entries = append(entries, fields[0]+" "+strings.Join(fields[1:], " "))
		}

		return entries
	}

	require.Failf(t, "the help overlay has no group", "%s in\n%s", title, strings.Join(rows, "\n"))

	return nil
}

// boundGroups returns the global table with the keys the TUI binds. Those are a key for each view,
// v for the grid, and the seek distances of the arrow keys and of shift with an arrow.
//
// Returns:
//   - []keymap.Group: the groups.
func boundGroups() []keymap.Group {
	tabs := panelview.AllTabs()
	views := make([]string, 0, len(tabs))

	for _, each := range tabs {
		views = append(views, each.Key())
	}

	return help.Groups(&help.Bindings{
		Views: views, Grid: keymap.ViewToggle, Seek: transport.SeekStep,
		Jump: transport.SeekJump,
	})
}

// drawnGroups returns the plain rows of a blank window of a size with the help overlay drawn over
// it, listing groups.
//
// Parameters:
//   - t: the test.
//   - groups: the groups.
//   - width: the window's width in cells.
//   - height: the window's height in cells.
//
// Returns:
//   - []string: the rows.
func drawnGroups(t *testing.T, groups []keymap.Group, width, height int) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)
	area := dialog.Area(width, height)

	help.Draw(cv, &area, groups, pal)

	return strings.Split(cv.Plain(), "\n")
}

// sourcesRig returns a rig of 120x36 on the Sources view over the local files and a Navidrome server.
//
// The cards change the sources through a fake admin. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func sourcesRig(t *testing.T) *rig.Rig {
	t.Helper()

	admin := accountstest.NewSourceAdmin()
	admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	lineup := rig.Over(rig.ListingBrowser(source.LocalKey, 2, 2), rig.ListingBrowser(designtest.ServerKey, 3, 3))
	lineup[0].Status = source.StatusConnected
	lineup[1].Searcher, lineup[1].Test = tested, tested.Test
	lineup[1].Key, lineup[1].Name, lineup[1].Kind, lineup[1].Label = designtest.ServerKey, "Navidrome",
		accounts.KindSubsonic, "Subsonic"

	r := rig.New(t, &rig.Config{Settings: nil, Sources: lineup, Options: func(opts *assembly.Options) {
		opts.Accounts, opts.Backend = admin, admin
	}})
	r.Size(120, 36)
	r.Press(panelview.TabSources.Key())

	return r
}

// listsRig returns a rig of 120x36 on the Albums view of the local files.
//
// The local files list the Albums board's albums. gofi keeps favorites, playlists, and plays. It is
// called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func listsRig(t *testing.T) *rig.Rig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	lineup := rig.Over(files)
	lineup[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	lineup[0].Status = source.StatusConnected

	r := rig.New(t, &rig.Config{Settings: nil, Sources: lineup, Options: func(opts *assembly.Options) {
		opts.Playlists, opts.Favorites, opts.History = playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat)), favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat)),
			history.NewLog(db)
	}})
	r.Size(120, 36)

	return r
}

// TestHelpGroups covers the table of key descriptions, which the help overlay over the Albums view
// lists in full:
//   - every group and entry says something.
//   - no key press is described twice.
//   - the entries built from the values of the key handling read as the board shows them.
func TestHelpGroups(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)
		r.Press(keymap.Help)

		groups := boundGroups()
		lines := r.Lines()
		box := overlayBox(t, lines)

		require.Equal(t, cutRows(drawnGroups(t, groups, 120, 36), box), cutRows(lines, box),
			"the overlay lists the global table and nothing more")

		described := map[string]string{}

		assert.Len(t, groups, 3)

		for _, group := range groups {
			assert.NotEmpty(t, group.Title)
			assert.NotEmpty(t, group.Entries, group.Title)

			for _, entry := range group.Entries {
				assert.NotEmpty(t, entry.Caps, group.Title)
				assert.NotEmpty(t, entry.Text, entry.Caps)
				assert.NotEmpty(t, entry.Keys, entry.Caps)

				for _, key := range entry.Keys {
					assert.NotContains(t, described, key, "%q is described by %q and %q", key, described[key], entry.Caps)
					described[key] = entry.Caps
				}
			}
		}

		assert.Equal(t, "1–7", described["1"], "the tab keys")
		assert.Equal(t, described["1"], described[panelview.TabSources.Key()], "the tab keys")
		assert.Equal(t, "seek ±5 s", groups[1].Entries[2].Text, "the seek step")
		assert.Contains(t, strings.Join(cutRows(lines, box), "\n"), "seek ±5 s", "the seek step")
		assert.Equal(t, "seek ±30 s", groups[1].Entries[3].Text, "the seek jump")
	})
}

// TestViewHelp covers the group named after the open view.
//
// The Sources view shows SOURCES with its keys, which ? lists after the global table. A view
// without keys the help names shows none. None shows either while the Search view covers the
// Sources view.
func TestViewHelp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lineup := rig.Over(rig.ListingBrowser(source.LocalKey, 30, 30))
		lineup[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, library.SearchResults(), nil)}

		r := rig.New(t, &rig.Config{Settings: nil, Sources: lineup, Options: func(opts *assembly.Options) {
			opts.Accounts = accountstest.NewSourceAdmin()
		}})
		r.Size(120, 36)
		r.Press(panelview.TabSources.Key(), keymap.Help)

		global := []string{"GLOBAL", "PLAYBACK", "LISTS"}

		require.Equal(t, []string{"GLOBAL", "PLAYBACK", "LISTS", "SOURCES"}, headings(t, r.Lines()))
		assert.Equal(t, []string{"n add", "e edit", "t test", "i in search", "x remove"},
			groupEntries(t, r.Lines(), "SOURCES"), "the help names the keys the key line names")

		// The search shows over the Sources view with its results in focus, where ? opens the help.
		r.Press(keymap.Esc, keymap.Search, "a", keymap.Down)
		require.Contains(t, r.Lines()[0], "gofi › Search")
		r.Press(keymap.Help)
		assert.Equal(t, global, headings(t, r.Lines()))

		// The first esc closes the help, the second returns to the search input, and the third closes
		// the search.
		r.Press(keymap.Esc, keymap.Esc, keymap.Esc)
		require.NotContains(t, r.Lines()[0], "gofi › Search")
		r.Press(panelview.TabAlbums.Key(), keymap.Help)
		assert.Equal(t, global, headings(t, r.Lines()))

		r.Press(keymap.Esc, panelview.TabSources.Key(), keymap.Help)
		assert.Len(t, headings(t, r.Lines()), 4, "the Sources view's group follows the global table")
	})
}

// TestDrawHelpBoard covers the overlay at 120x36, centered above the player.
//
// Every cell of its region matches the board. The screen around it keeps its characters, which the
// board shows dimmed.
func TestDrawHelpBoard(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.HistoryState()))

		frame := designtest.Frame(t, "help-overlay-120x36.txt")
		// box is where the board draws the overlay, border included.
		box := layout.Rect{Col: 14, Row: 5, Width: 92, Height: 20}
		before := r.Lines()

		require.Len(t, frame, 36)
		require.NotEqual(t, cutRows(frame, box), cutRows(before, box))

		r.Press(keymap.Help)

		got := r.Lines()

		assert.Equal(t, cutRows(frame, box), cutRows(got, box), "the overlay region")
		assert.Equal(t, outsideBox(before, box), outsideBox(got, box), "the whole frame")
	})
}

// TestDrawHelpStyles covers the colors of the overlay and of the dimmed screen behind it.
//
// The overlay's colors are the board's. The Albums view lists albums with the cursor on its third
// row, over the player's art placeholder, and its grid shows the second album's cover.
func TestDrawHelpStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	const cursorRow = 6

	art := color.RGBA{R: 99, G: 77, B: 50, A: 255}

	// tests lists cells with the style the board gives them.
	tests := []struct {
		// name names the cell.
		name string
		// want is the style of the cell.
		want canvas.Style
		// col is the column of the cell.
		col int
		// row is the row of the cell.
		row int
		// grid reports whether the cell is read from the grid of covers rather than the list.
		grid bool
	}{
		{name: "corner", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 14, row: 5, grid: false},
		{name: "side", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 105, row: 12, grid: false},
		{name: "title", want: pal.Style(theme.Accent, theme.Surface, true), col: 17, row: 5, grid: false},
		{name: "heading", want: pal.Style(theme.TextDim, theme.Surface, true), col: 47, row: 7, grid: false},
		{name: "key", want: pal.Style(theme.Accent, theme.Surface, true), col: 77, row: 17, grid: false},
		{name: "description", want: pal.Style(theme.TextMuted, theme.Surface, false), col: 57, row: 12, grid: false},
		{name: "blank", want: pal.Style(theme.Text, theme.Surface, false), col: 60, row: 18, grid: false},
		{name: "mouse line", want: pal.Style(theme.TextDim, theme.Surface, false), col: 17, row: 22, grid: false},
		{name: "close hint", want: pal.Style(theme.TextDim, theme.Surface, false), col: 95, row: 23, grid: false},
		{name: "dimmed text", want: pal.Style(theme.TextDim, theme.Background, false), col: 27, row: 4, grid: false},
		{
			name: "dimmed cursor row", want: pal.Style(theme.TextDim, theme.SurfaceAlt, false), col: 110,
			row: cursorRow, grid: false,
		},
		{name: "cover art", want: canvas.Style{FG: art, BG: art}, col: 50, row: 4, grid: true},
		{name: "art placeholder", want: pal.Art, col: 2, row: 32, grid: false},
	}

	var list, grid []string

	synctest.Test(t, func(t *testing.T) {
		cover := image.NewRGBA(image.Rect(0, 0, 32, 32))
		for y := range 32 {
			for x := range 32 {
				cover.SetRGBA(x, y, art)
			}
		}

		files := rig.ListingBrowser(source.LocalKey, 30, 30)
		files.Listing[1].Ref = coverRef

		lineup := rig.Over(files)
		lineup[0].Art = sourcemocks.NewMockArtFetcher(t)

		r := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.CoverArtKey: "blocks"}, Sources: lineup,
			Options: func(opts *assembly.Options) { opts.Covers = boardCovers{cover: cover} },
		})
		r.Send(tea.EnvMsg{})
		r.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.HistoryState()))
		r.Press(keymap.Down, keymap.Down)
		require.Equal(t, designtest.SGR(pal.Cursor), designtest.CellStyle(t, r.Rows()[cursorRow], 110),
			"the cursor is on the third row")

		r.Press(keymap.Help)
		list = r.Rows()

		r.Press(keymap.Help, keymap.ViewToggle, keymap.Help)
		grid = r.Rows()
	})

	require.Len(t, list, 36, "the list frame was captured")
	require.Len(t, grid, 36, "the grid frame was captured")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := list
			if tt.grid {
				rows = grid
			}

			assert.Equal(t, designtest.SGR(tt.want), designtest.CellStyle(t, rows[tt.row], tt.col))
		})
	}
}

// TestDrawHelpCompact covers the overlay at 80x24, inside the compact layout's main panel.
//
// The board's three columns are too wide and pack closer, with one cell between them. The panel is
// too short for the whole box, which leaves out the blank rows, then the mouse line and the close
// hint's line. Every key still shows, and the close hint shows in the bottom border.
func TestDrawHelpCompact(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(80, 24)
		r.Press(keymap.Help)

		box := layout.Rect{Col: 1, Row: 3, Width: 77, Height: 15}

		assert.Equal(t, []string{
			"╭─ Keyboard shortcuts ──────────────────────────────────────────────────────╮",
			"│  GLOBAL                 PLAYBACK                  LISTS                   │",
			"│  ?       this help      space   play / pause      ↑↓ j k  move            │",
			"│  /       search         n  p    next / prev track g G     top / bottom    │",
			"│  f       find in list   ← →     seek ±5 s         enter   open / play     │",
			"│  1–7     library views  ⇧← ⇧→   seek ±30 s        a       add to queue    │",
			"│  o       now playing    + −     volume            A       add album       │",
			"│  ,  L    settings / log s  r    shuffle / repeat  v       list / grid     │",
			"│  tab     next panel     m       mute              esc     back            │",
			"│  q       close          .       show playing      [ ]     change source   │",
			"│  Q       quit gofi                                * F     favorite / only │",
			"│  ctrl+r  refresh source                           P       add to playlist │",
			"│  ctrl+s  source menu                              ⇧F10    menu            │",
			"│  ctrl+o  sort menu                                t ⇧↑↓   select          │",
			"╰─────────────────────────────────────────────────────────────── esc close ─╯",
		}, cutRows(r.Lines(), box))
	})
}

// TestHelpKeysReachHandlers covers each key the help overlay lists reaching a handler.
//
// Each key of the global table starts a command or changes the frame. It is pressed on the Albums
// view of 120x36 with an album under the cursor and gofi keeping favorites and playlists.
//
// Esc goes back from the album that enter opens, and the Albums view's key opens it from the
// Artists view. The [ and ] keys change the source among two, and the select keys pick tracks of
// the Tracks view.
//
// Each key of the SOURCES group does the same from the Sources view over the local files and a
// server.
func TestHelpKeysReachHandlers(t *testing.T) {
	t.Parallel()

	// helpKey is a key the help names, with the title of the group that names it.
	type helpKey struct {
		key   string
		group string
	}

	// The help over the Sources view must draw this group, so it is the view's own.
	sourcesGroup := keymap.Group{Title: "SOURCES", Entries: []keymap.Entry{
		{Caps: "n", Text: "add", Keys: []string{keymap.New}},
		{Caps: "e", Text: "edit", Keys: []string{keymap.Edit}},
		{Caps: "t", Text: "test", Keys: []string{keymap.Test}},
		{Caps: "i", Text: "in search", Keys: []string{keymap.InSearch}},
		{Caps: "x", Text: "remove", Keys: []string{keymap.Remove}},
	}}
	sources := sourcesGroup.Title
	groups := append(boundGroups(), sourcesGroup)
	keys := []helpKey{}

	synctest.Test(t, func(t *testing.T) {
		r := sourcesRig(t)
		r.Press(keymap.Help)

		lines := r.Lines()
		box := overlayBox(t, lines)

		require.Equal(t, cutRows(drawnGroups(t, groups, 120, 36), box), cutRows(lines, box),
			"the help over the Sources view lists the groups")
	})

	for _, group := range groups {
		for _, entry := range group.Entries {
			for _, key := range entry.Keys {
				keys = append(keys, helpKey{key: key, group: group.Title})
			}
		}
	}

	for _, each := range keys {
		key := each.key

		t.Run(each.group+" "+key, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var r *rig.Rig

				switch {
				case each.group == sources:
					r = sourcesRig(t)
				case key == keymap.PrevSource || key == keymap.NextSource:
					r = rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(
						rig.ListingBrowser(source.LocalKey, 30, 30), rig.ListingBrowser("server:1", 30, 30),
					)})
					r.Size(120, 36)
				case key == keymap.Select || key == keymap.SelectUp || key == keymap.SelectDown:
					// The Tracks view picks its tracks.
					r = rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(&library.TracksBrowser{
						Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
						Queries: nil, Total: library.TracksTotal,
					})})
					r.Size(120, 36)
					r.Press(panelview.TabTracks.Key())
				default:
					r = listsRig(t)
				}

				r.Press(keymap.Down)

				switch {
				case each.group == sources:
					// The Sources view's keys act on the focused card.
				case key == keymap.Esc:
					r.Press(keymap.Enter)
				case key == panelview.TabAlbums.Key():
					r.Press(panelview.TabArtists.Key())
				default:
				}

				before := r.Screen().View().Content
				cmd := r.Update(r.Key(key))

				assert.True(t, cmd != nil || r.Screen().View().Content != before, "the key starts a command or changes the frame")
			})
		})
	}
}
