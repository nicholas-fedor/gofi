// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// outcome is what a key press leaves that a user sees.
type outcome struct {
	// frame is the styled frame once the Now playing view is closed. It shows the tab the view hid.
	frame []string
	// calls are the calls the playback controller received, each as its method and its arguments
	// after the context.
	calls []string
	// showing reports whether the Now playing view showed after the key.
	showing bool
	// quit reports whether the key quit the TUI.
	quit bool
}

// Window size and fixture values the tests share.
const (
	// width is the window width of the 120x36 board, whose main panel shows the Now playing view.
	width = 120
	// height is the window height of the 120x36 board.
	height = 36
	// artistRef is the ref of the artist whose albums the Albums tab lists under the Now playing
	// view.
	artistRef = "ar-1"
)

// uncovers maps each key that opens a view over the main panel to the key that closes that view
// again.
var uncovers = map[string]string{keymap.Search: keymap.Esc, keymap.Settings: keymap.Settings}

// controls lists each method of the playback controller with the number of arguments it takes.
var controls = map[string]int{
	"Play": 3, "Add": 2, "Toggle": 1, "Next": 1, "Prev": 1, "Seek": 2, "SetVolume": 2, "SetRepeat": 2,
	"SetShuffle": 2, "Jump": 2, "Remove": 2, "Move": 3, "Clear": 1, "Reshuffle": 1,
}

// TestNowViewSource covers the source line of the Now playing view.
//
// Each case names one of these sources:
//   - a server the sidebar lists with its host.
//   - a source the sidebar lists without a host, such as the local files.
//   - a source the sidebar does not list, such as a radio station, which shows its kind.
func TestNowViewSource(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		designtest.ServerKey: "Navidrome · music.home.lan",
		source.LocalKey:      "Local",
		"jellyfin:1":         "Jellyfin",
		source.RadioKey:      "Internet radio",
		"plex:9":             "Plex",
	}

	for key, want := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: menuSources()})
				r.Size(width, height)

				st := designtest.State()
				for i := range st.Queue {
					st.Queue[i].Item.Source = key
				}

				r.Send(live.StateMsg(st))
				r.Press(keymap.NowPlaying)

				assert.Equal(t, want, detail(t, r, caption.SourceLabel))
			})
		})
	}
}

// TestNowPlayingKey covers the Now playing view's keys from the keymap board.
//
// The keys fall into these groups:
//   - o opens the view and closes it.
//   - esc closes it.
//   - the global and playback keys pass through to the model while it shows.
//   - the keys of another view close it and pass through.
//   - the list keys do nothing.
//
// A key the view takes leaves the TUI as it was before the key. A key the view passes on leaves
// the TUI as the same key leaves it without the view. Each key acts on the TUI without the view,
// so the two outcomes differ.
//
// The Search and Settings views cover the main panel and its title. Once the covering view closes
// again, the frame matches the one a TUI without the Now playing view shows, so a Now playing view
// left open underneath fails the case.
func TestNowPlayingKey(t *testing.T) {
	t.Parallel()

	// tests lists the key presses. Each names whether the view shows before the key. It names
	// whether the view takes the key and whether the view shows afterwards.
	tests := []struct {
		// name names the case.
		name string
		// key is the key press, as [tea.KeyPressMsg.String] names it.
		key string
		// open reports whether the view shows before the key.
		open bool
		// taken reports whether the view takes the key.
		taken bool
		// wantOpen reports whether the view shows after the key.
		wantOpen bool
		// detail reports whether the Albums tab under the view shows an album's detail rather than
		// an artist's albums.
		//
		// A tab's key closes the detail.
		detail bool
	}{
		{name: "o opens", key: keymap.NowPlaying, open: false, taken: true, wantOpen: true, detail: false},
		{name: "esc while closed", key: keymap.Esc, open: false, taken: false, wantOpen: false, detail: false},
		{name: "a list key while closed", key: keymap.Enter, open: false, taken: false, wantOpen: false, detail: false},
		{name: "o closes", key: keymap.NowPlaying, open: true, taken: true, wantOpen: false, detail: false},
		{name: "esc closes", key: keymap.Esc, open: true, taken: true, wantOpen: false, detail: false},
		{name: "space plays", key: keymap.Space, open: true, taken: false, wantOpen: true, detail: false},
		{name: "n skips", key: "n", open: true, taken: false, wantOpen: true, detail: false},
		{name: "right seeks", key: keymap.Right, open: true, taken: false, wantOpen: true, detail: false},
		{name: "shift+right seeks", key: "shift+right", open: true, taken: false, wantOpen: true, detail: false},
		{name: "plus raises the volume", key: "+", open: true, taken: false, wantOpen: true, detail: false},
		{name: "q quits", key: "q", open: true, taken: false, wantOpen: true, detail: false},
		{name: "ctrl+c quits", key: keymap.Quit, open: true, taken: false, wantOpen: true, detail: false},
		{name: "a library view", key: "2", open: true, taken: false, wantOpen: false, detail: true},
		{name: "search", key: keymap.Search, open: true, taken: false, wantOpen: false, detail: false},
		{name: "settings", key: keymap.Settings, open: true, taken: false, wantOpen: false, detail: false},
		{name: "the source menu", key: keymap.SourceMenu, open: true, taken: false, wantOpen: false, detail: false},
		{name: "the sort menu", key: keymap.SortMenu, open: true, taken: false, wantOpen: false, detail: false},
		{name: "enter", key: keymap.Enter, open: true, taken: true, wantOpen: true, detail: false},
		{name: "j", key: "j", open: true, taken: true, wantOpen: true, detail: false},
		{name: "add to queue", key: keymap.Add, open: true, taken: true, wantOpen: true, detail: false},
		{name: "change source", key: "]", open: true, taken: true, wantOpen: true, detail: false},
		{name: "list or grid", key: keymap.ViewToggle, open: true, taken: true, wantOpen: true, detail: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				under := func() *rig.Rig {
					r := keyRig(t)
					if tt.detail {
						r.Press(keymap.Enter)
					}

					return r
				}

				pressed := under()
				if tt.open {
					show(t, pressed)
				}

				got := seen(pressed, press(pressed, tt.key))

				closed := under()
				passed := seen(closed, press(closed, tt.key))
				untouched := seen(under(), false)

				require.NotEqual(t, untouched, passed, "the key acts in a TUI without the view")

				want := passed
				if tt.taken {
					want = untouched
				}

				assert.Equal(t, want.frame, got.frame, "taken")
				assert.Equal(t, want.calls, got.calls, "taken")
				assert.Equal(t, want.quit, got.quit, "taken")
				assert.Equal(t, tt.wantOpen, got.showing, "open")

				if uncover, ok := uncovers[tt.key]; ok {
					pressed.Press(uncover)
					closed.Press(uncover)

					assert.False(t, showing(pressed), "the view shows once the covering view closes")
					assert.Equal(t, closed.Rows(), pressed.Rows(), "uncovered")
				}
			})
		})
	}
}

// TestFollowOutput covers the device a snapshot names reaching the Output row of the Now playing
// view while Settings is open.
//
// A switch to another rate, as an output that follows the tracks' rates makes, reaches it too. A
// snapshot that names no device leaves it as it is.
//
// The open Settings view names the device on its own Output row. Opened again, it names the
// device the Now playing view keeps for its Output row.
func TestFollowOutput(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(width, height)
		openPlayback(r)

		device := output.Device{Backend: "PipeWire", Format: "float32", SampleRate: 44_100}
		r.Send(live.StateMsg(playback.State{Output: device}))
		assert.Equal(t, caption.Output(device), detail(t, r, caption.OutputLabel), "Settings")
		assert.Equal(t, caption.Output(device), reopenedOutput(t, r))

		device.SampleRate = 192_000
		r.Send(live.StateMsg(playback.State{Output: device}))
		assert.Equal(t, caption.Output(device), detail(t, r, caption.OutputLabel), "Settings")
		assert.Equal(t, caption.Output(device), reopenedOutput(t, r))

		r.Send(live.StateMsg(playback.State{}))
		assert.Equal(t, caption.Output(device), detail(t, r, caption.OutputLabel), "Settings")
		assert.Equal(t, caption.Output(device), reopenedOutput(t, r),
			"a snapshot that names no device changes nothing")
	})
}

// menuSources returns the sources the source menu boards list.
//
// The sources stand as follows:
//   - the local files, connected.
//   - Navidrome at music.home.lan, connected.
//   - Jellyfin, not checked yet.
//   - Plex, waiting for a sign-in.
//
// Returns:
//   - []source.Connection: the sources, the local files first.
func menuSources() []source.Connection {
	keys := []string{source.LocalKey, "jellyfin:1", designtest.ServerKey, "plex:2"}

	browsers := make([]source.Browser, 0, len(keys))
	for _, key := range keys {
		browsers = append(browsers, rig.ListingBrowser(key, 0, 0))
	}

	srcs := rig.Over(browsers...)
	named := []struct {
		// name is the source's name.
		name string
		// kind is the kind of source.
		kind string
		// host is the server's host, or "".
		host string
		// status is how the source stands.
		status source.Status
	}{
		{name: "Local", kind: source.LocalKey, host: "", status: source.StatusConnected},
		{name: "Jellyfin", kind: "jellyfin", host: "", status: source.StatusUnchecked},
		{name: "Navidrome", kind: "subsonic", host: "music.home.lan", status: source.StatusConnected},
		{name: "Plex", kind: "plex", host: "", status: source.StatusSignIn},
	}

	for i := range srcs {
		srcs[i].Key, srcs[i].Name, srcs[i].Kind = keys[i], named[i].name, named[i].kind
		srcs[i].Host, srcs[i].Status = named[i].host, named[i].status
	}

	return srcs
}

// keyRig returns a rig at 120x36 playing the design state on the Albums tab.
//
// Each key the tests press acts in it:
//   - the Albums tab lists an artist's albums.
//   - esc leaves the albums.
//   - v shows the albums as a grid.
//   - enter opens an album.
//   - j moves to the next album.
//   - a adds an album to the queue.
//   - a second source, which ] switches to.
//   - the controller answers every call.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//
// Returns:
//   - *rig.Rig: the rig.
func keyRig(t *testing.T) *rig.Rig {
	t.Helper()

	local := rig.ListingBrowser(source.LocalKey, 10, 10)
	local.ByArtist, local.Counted = map[string][]catalog.Album{artistRef: library.ArtistAlbums()}, true

	r := rig.New(t, &rig.Config{
		Settings: nil, Options: nil, Sources: rig.Over(local, rig.ListingBrowser("server:1", 10, 10)),
	})

	for method, args := range controls {
		r.Ctrl.On(method, slices.Repeat([]any{mock.Anything}, args)...).Return(nil).Maybe()
	}

	r.Size(width, height)
	r.Send(live.StateMsg(designtest.State()))
	r.Send(view.OpenArtistMsg{
		Artist: catalog.Artist{Source: source.LocalKey, Ref: artistRef, Name: library.AlbumsArtist},
	})

	return r
}

// show opens the Now playing view.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func show(t *testing.T, r *rig.Rig) {
	t.Helper()

	r.Press(keymap.NowPlaying)
	require.True(t, showing(r), "the Now playing view shows")
}

// press presses a key and runs every command it starts.
//
// Parameters:
//   - r: the rig.
//   - key: the key, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key quit the TUI.
func press(r *rig.Rig, key string) bool {
	quit := false

	r.Run(noteQuit(r.Update(r.Key(key)), &quit))

	return quit
}

// noteQuit returns a command that runs cmd and sets quit when cmd or a command it batches quits
// the TUI.
//
// Parameters:
//   - cmd: the command, or nil.
//   - quit: set when the command quits.
//
// Returns:
//   - tea.Cmd: the wrapping command, or nil when cmd is nil.
func noteQuit(cmd tea.Cmd, quit *bool) tea.Cmd {
	if cmd == nil {
		return nil
	}

	return func() tea.Msg {
		msg := cmd()

		switch msg := msg.(type) {
		case tea.QuitMsg:
			*quit = true
		case tea.BatchMsg:
			for i := range msg {
				msg[i] = noteQuit(msg[i], quit)
			}
		default:
			// The command delivers some other message.
		}

		return msg
	}
}

// seen returns what a key press left, closing the Now playing view to show the tab it hid.
//
// Parameters:
//   - r: the rig.
//   - quit: whether the key quit the TUI.
//
// Returns:
//   - outcome: what the key left.
func seen(r *rig.Rig, quit bool) outcome {
	shown := showing(r)
	if shown {
		r.Press(keymap.NowPlaying)
	}

	calls := make([]string, 0, len(r.Ctrl.Calls))
	for _, call := range r.Ctrl.Calls {
		calls = append(calls, call.Method+fmt.Sprint(call.Arguments[1:]...))
	}

	return outcome{frame: r.Rows(), calls: calls, showing: shown, quit: quit}
}

// showing reports whether the Now playing view shows in the main panel.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the main panel's title names the view.
func showing(r *rig.Rig) bool {
	return strings.Contains(r.Lines()[1], "╭─ "+nowplaying.Title+" ")
}

// detail returns the value a detail row of the main panel shows after its label.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - label: the row's label.
//
// Returns:
//   - string: the value, or "" after failing the test when no row has the label.
func detail(t *testing.T, r *rig.Rig, label string) string {
	t.Helper()

	for _, line := range r.Lines() {
		if _, after, ok := strings.Cut(line, " "+label+"  "); ok {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(after), "│"))
		}
	}

	assert.Failf(t, "no detail row", "%q in\n%s", label, r.Frame())

	return ""
}

// openPlayback opens the Settings view on its Playback section.
//
// Parameters:
//   - r: the rig.
func openPlayback(r *rig.Rig) {
	r.Press(keymap.Settings)
	r.Click(r.Cell("Playback"))
}

// reopenedOutput closes the Settings view and opens it again on its Playback section.
//
// It returns what the Output row of the reopened view names.
//
// Parameters:
//   - t: the test.
//   - r: the rig, with the Settings view open.
//
// Returns:
//   - string: the Output row's value.
func reopenedOutput(t *testing.T, r *rig.Rig) string {
	t.Helper()

	r.Press(keymap.Settings)
	openPlayback(r)

	return detail(t, r, caption.OutputLabel)
}
