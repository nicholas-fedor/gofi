// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Stations the Radio view tests keep, one for each kind of decoder.
const (
	// aacStation is a station whose stream is AAC, which ffmpeg decodes.
	aacStation = "Paradise"
	// mp3Station is a station whose stream is MP3, which gofi decodes itself.
	mp3Station = "Groove"
)

// menuRig builds the TUI at 80x24 over the local files and two servers, with the local files'
// first page loaded. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - []*library.AlbumsBrowser: the browsers of the local files and the two servers, in display
//     order.
func menuRig(t *testing.T) (*rig.Rig, []*library.AlbumsBrowser) {
	t.Helper()

	browsers := []*library.AlbumsBrowser{
		rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30),
		rig.ListingBrowser("server:2", 20, 20),
	}

	r := rig.New(t, &rig.Config{
		Settings: nil, Options: nil, Sources: rig.Over(browsers[0], browsers[1], browsers[2]),
	})
	r.Size(80, 24)

	return r, browsers
}

// pressed hands the TUI a key press and returns the message of the command it starts, without
// handing that message back to the TUI.
//
// Parameters:
//   - r: the rig.
//   - key: the key's name.
//
// Returns:
//   - tea.Msg: the message, or nil when the key starts no command.
func pressed(r *rig.Rig, key string) tea.Msg {
	cmd := r.Update(r.Key(key))
	if cmd == nil {
		return nil
	}

	return cmd()
}

// menuShows reports whether a source menu shows over the frame. Each of its entries starts a
// cell inside the menu's border with the source's dot.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether it shows.
func menuShows(r *rig.Rig) bool {
	for _, line := range r.Lines() {
		if strings.Contains(line, "│ ● ") {
			return true
		}
	}

	return false
}

// panelTitle returns the top row of the main panel, which shows the open view's title and the
// source it lists.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the view's title, such as Albums.
//
// Returns:
//   - string: the row.
func panelTitle(t *testing.T, r *rig.Rig, title string) string {
	t.Helper()

	_, row := r.Cell("╭─ " + title)

	return r.Lines()[row]
}

// clickAt clicks a cell a second after the last step, so the click never pairs with the one
// before it as a double-click.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
func clickAt(r *rig.Rig, col, row int) {
	time.Sleep(time.Second)
	r.Click(col, row)
}

// clickText clicks the first cell of the first place text shows on the frame.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
func clickText(r *rig.Rig, text string) {
	col, row := r.Cell(text)
	clickAt(r, col, row)
}

// radioRow returns the row of the Radio view that lists a station.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the station's name.
//
// Returns:
//   - string: the row, from the cell before the name, where the favorite mark shows.
func radioRow(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	_, row := r.Cell(" " + name + " ")
	line := r.Lines()[row]

	return line[strings.Index(line, " "+name+" ")-1:]
}

// keepStations adds the AAC and the MP3 station to the stations of a rig's session and marks the
// AAC station a favorite in its favorites.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func keepStations(t *testing.T, r *rig.Rig) {
	t.Helper()

	kept := stations.NewLibrary(r.Session.Store)
	details := stations.Details{Genre: "", Country: "", Codec: "AAC", Homepage: "", UUID: "", Kbps: 0, Variable: false}

	_, err := kept.AddStation(t.Context(), aacStation, "https://radio.example/aac", details)
	require.NoError(t, err)

	details.Codec = "MP3"

	_, err = kept.AddStation(t.Context(), mp3Station, "https://radio.example/mp3", details)
	require.NoError(t, err)

	favs := favorites.NewLibrary(r.Session.Store)

	fav, err := favs.Station(t.Context(), aacStation)
	require.NoError(t, err)

	_, err = favs.Add(t.Context(), &fav)
	require.NoError(t, err)
}

// TestPartMenuKeys covers the keys while the open tab's part shows a menu.
//
// The menu takes the playback and focus keys ahead of the global keys. It leaves the quit key to
// them. A source chosen in the Tracks view's menu becomes the active one, and the view lists it.
func TestPartMenuKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := menuRig(t)

		r.Press(panelview.TabTracks.Key(), keymap.SourceMenu)
		require.True(t, menuShows(r))

		assert.Nil(t, pressed(r, keymap.Next), "the menu takes the playback keys")
		assert.Nil(t, pressed(r, keymap.NextFocus), "and the focus keys")

		r.Press(keymap.Down, keymap.Enter)

		assert.False(t, menuShows(r))
		assert.Contains(t, panelTitle(t, r, "Tracks"), "server 1 ▾")

		r.Press(panelview.TabAlbums.Key())
		assert.Contains(t, panelTitle(t, r, "Albums"), "server 1 ▾", "the active source is server 1")

		r.Press(panelview.TabTracks.Key(), keymap.SourceMenu)
		require.True(t, menuShows(r))
		assert.Equal(t, tea.QuitMsg{}, pressed(r, keymap.Close))
	})
}

// TestPartMenuPointer covers the pointer while the open tab's part shows a menu.
//
// The part takes every click and wheel step. The wheel moves the menu's cursor. A click on an entry
// chooses it. A click elsewhere only closes the menu.
func TestPartMenuPointer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := rig.Over(&library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(), Queries: nil,
			Total: library.TracksTotal,
		}, rig.ListingBrowser("server:1", 30, 30))

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: srcs})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.State()))

		clickText(r, "♪ Tracks")

		listed := r.Rows()

		clickText(r, "Local ▾")
		require.True(t, menuShows(r))

		clickText(r, "Reckoner")
		assert.False(t, menuShows(r), "a click elsewhere closes the menu")
		assert.Equal(t, listed, r.Rows(), "and does nothing else")

		clickText(r, "Local ▾")

		menu := strings.Join(r.Lines(), "\n")
		require.Contains(t, menu, "│ ● "+srcs[0].Name, "the menu lists the local files")
		require.Contains(t, menu, "│ ● "+srcs[1].Name, "the menu lists the server")

		col, row := r.Cell(srcs[1].Name)
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		clickAt(r, col, row)

		assert.False(t, menuShows(r))
		assert.Contains(t, strings.Join(r.Lines(), "\n"), "▎ ● "+srcs[1].Name, "the sidebar marks it active")
	})
}

// TestPartsFollow covers each part receiving every playback snapshot.
//
// The Radio view is a tab's part, and it takes each snapshot. The Now playing view and the Settings
// view come after it and still name the output the snapshot reports.
func TestPartsFollow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)

		st := designtest.State()
		st.Output = designtest.NowPlayingOutput
		r.Send(live.StateMsg(st))

		named := caption.Output(designtest.NowPlayingOutput)

		r.Press(keymap.NowPlaying)
		assert.Contains(t, strings.Join(r.Lines(), "\n"), named, "the Now playing view names the output")

		r.Press(keymap.NowPlaying, keymap.Settings)
		clickText(r, "Playback")
		assert.Contains(t, strings.Join(r.Lines(), "\n"), named, "the Settings view names the output")
	})
}

// TestActivateSource covers a view's ask for another active source, either by its key or by a step
// through the sources. A step of none, and the source that is active already, change nothing.
func TestActivateSource(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, browsers := menuRig(t)
		shown := r.Rows()

		asked := make([]int, 0, len(browsers))
		for _, browser := range browsers {
			asked = append(asked, len(browser.Queries))
		}

		assert.Nil(t, r.Update(panelview.ActivateSourceMsg{Key: "", Step: 0}))
		assert.Nil(t, r.Update(panelview.ActivateSourceMsg{Key: source.LocalKey, Step: 0}))

		assert.Equal(t, shown, r.Rows())

		for i, browser := range browsers {
			assert.Len(t, browser.Queries, asked[i], "no source lists again")
		}

		r.Send(panelview.ActivateSourceMsg{Key: "server:2", Step: 0})
		assert.Contains(t, panelTitle(t, r, "Albums"), "server 2 ▾")

		r.Send(panelview.ActivateSourceMsg{Key: "", Step: -1})
		assert.Contains(t, panelTitle(t, r, "Albums"), "server 1 ▾")
	})
}

// TestTypingPart covers the part that takes the keys while a field of it has the focus.
//
// Only the open tab's part takes them, and only while it types. The layout must draw the main
// panel. Another tab leaves the keys to the TUI. So do a layout without the main panel and a part
// that does not type.
//
// The Radio view types while its Browse search field has the focus. The quit key types itself
// there, and quits wherever the keys stay with the TUI. The help key opens the help overlay only
// while the keys stay with the TUI.
func TestTypingPart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Sources: nil, Options: func(opts *tui.Options) {
			opts.Radio.Directory = radio.NewDirectory(radio.BrowseStations())
		}})
		r.Size(120, 36)
		r.Press(panelview.TabRadio.Key(), keymap.Browse, keymap.Search)

		assert.NotEqual(t, tea.QuitMsg{}, pressed(r, keymap.Close))
		assert.Contains(t, strings.Join(r.Lines(), "\n"), "/ q", "the field takes the key")

		r.Size(37, 12)
		assert.Equal(t, tea.QuitMsg{}, pressed(r, keymap.Close), "a layout without the main panel types nowhere")

		r.Size(120, 36)
		clickText(r, "≡ Queue")
		assert.Equal(t, tea.QuitMsg{}, pressed(r, keymap.Close), "the open tab's part alone takes the keys")

		clickText(r, "◎ Radio")
		assert.NotEqual(t, tea.QuitMsg{}, pressed(r, "w"))
		require.Contains(t, strings.Join(r.Lines(), "\n"), "/ qw", "the field kept the focus")

		r.Press(keymap.Esc)
		assert.Equal(t, tea.QuitMsg{}, pressed(r, keymap.Close))

		require.NotContains(t, strings.Join(r.Lines(), "\n"), "esc close")
		r.Press(keymap.Help)
		assert.Contains(t, strings.Join(r.Lines(), "\n"), "esc close", "the help key opens the help overlay")
	})
}

// TestRadioDeps covers what the Radio view lists from. Each station's decoder follows its codec and
// whether ffmpeg is installed. A TUI without favorites or a station editor hands the view none.
//
// The view shows each station's decoder in its Decoder column and marks the favorite stations.
// Browse adds the station under its cursor through the station editor.
func TestRadioDeps(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Sources: nil, Options: func(opts *tui.Options) {
			opts.Favorites, opts.Radio.Stations, opts.FFmpeg = nil, nil, nil
			opts.Radio.Directory = radio.NewDirectory(radio.BrowseStations())
		}})
		keepStations(t, r)
		r.Size(120, 36)
		r.Press(panelview.TabRadio.Key())

		assert.True(t, strings.HasPrefix(radioRow(t, r, aacStation), " "), "no station is a favorite")
		assert.Contains(t, radioRow(t, r, aacStation), "× needs ffmpeg")
		assert.Contains(t, radioRow(t, r, mp3Station), "✓ native")

		r.Press(keymap.Browse, keymap.Add)

		kept, err := stations.NewLibrary(r.Session.Store).Stations(t.Context())
		require.NoError(t, err)
		assert.Len(t, kept, 2, "nothing adds the station Browse found")
	})

	synctest.Test(t, func(t *testing.T) {
		editor := radio.NewStations()

		r := rig.New(t, &rig.Config{Settings: nil, Sources: nil, Options: func(opts *tui.Options) {
			sess, ok := opts.Backend.(*session.Session)
			require.True(t, ok, "the rig's backend is its session")

			opts.FFmpeg = &ffmpeg.Decoder{}
			opts.Radio.Stations = editor
			opts.Favorites = favorites.NewLibrary(sess.Store)
			opts.Radio.Directory = radio.NewDirectory(radio.BrowseStations())
		}})
		keepStations(t, r)
		r.Size(120, 36)
		r.Press(panelview.TabRadio.Key())

		assert.True(t, strings.HasPrefix(radioRow(t, r, aacStation), "*"), "the favorites mark the station")
		assert.Contains(t, radioRow(t, r, aacStation), "▸ ffmpeg", "ffmpeg decodes AAC once it is installed")

		r.Press(keymap.Browse, keymap.Add)
		assert.Len(t, editor.Added, 1, "the station editor adds the station Browse found")
	})
}
