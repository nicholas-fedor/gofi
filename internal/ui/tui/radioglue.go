// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// StationEditor adds, changes and removes the radio stations the Radio view lists, and reads the
// playlists its Import dialog names. Its calls run outside the update loop.
type StationEditor interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
	// UpdateStation changes the name, the stream URL, the genre and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
	// Find returns the station the user keeps with an ID, as a play or a favorite names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the user added with a stream address, adding it first when the
	// stations do not hold it.
	Keep(ctx context.Context, entry *stations.Entry, details stations.Details) (stations.Station, error)
}

// stationsChangedMsg tells the model that a gofi radio command changed the stations while the TUI
// runs.
type stationsChangedMsg struct{}

// Toast copy of the Radio view. No board shows it.
const (
	// toastStationAddedTitle reports a station Browse added to the stations.
	toastStationAddedTitle = "Added to stations"
	// toastStationKnownTitle reports a station Browse found that the stations hold already.
	toastStationKnownTitle = "Already in stations"
	// toastStationAddTitle reports a station Browse could not add.
	toastStationAddTitle = "Could not add station"
	// toastImportedTitle reports the stations the Import dialog added.
	toastImportedTitle = "Stations imported"
	// importedCopy follows the count of the stations the Import dialog added.
	importedCopy = " added"
)

// The stations library keeps the stations the Radio view changes. The first run's setup adds the
// stations of the Add station dialog, and the editor those of Browse and of the station dialogs.
var (
	_ StationEditor          = (*stations.Library)(nil)
	_ stationdialog.Adder    = StationEditor(nil)
	_ stationdialog.Editor   = StationEditor(nil)
	_ stationdialog.Remover  = StationEditor(nil)
	_ stationimport.Importer = StationEditor(nil)
)

// newRadioView returns the Radio view of a model: it lists the stations list returns, and plays
// them and adds them to the queue through the model's controller.
//
// Parameters:
//   - model: the model.
//   - list: lists the stations, such as the one [radioRows] returns.
//
// Returns:
//   - *radio.State: the view, before it first opens.
func newRadioView(model *Model, list func(ctx context.Context) ([]radio.Station, error)) *radio.State {
	return radio.New(radio.Deps{
		Stations: list, Ctrl: model.ctrl, Call: model.call, Run: model.run, Now: time.Now, Log: &model.log,
	})
}

// radioRows returns how the Radio view lists the stations the options' listing holds: the
// favorites first and then the others, each group by name, each with what decodes its stream,
// which follows its codec and whether ffmpeg is installed. A model built without a listing, as
// the tests build it, lists no stations, and one without favorites marks none.
//
// Parameters:
//   - opts: the options, with the listing, the favorites and the ffmpeg decoder.
//
// Returns:
//   - func(context.Context) ([]radio.Station, error): lists the stations.
func radioRows(opts *modelOptions) func(ctx context.Context) ([]radio.Station, error) {
	if opts.Radio.Listing == nil {
		return func(context.Context) ([]radio.Station, error) { return nil, nil }
	}

	lister, favs, ff := opts.Radio.Listing, opts.Favorites, opts.FFmpeg

	return func(ctx context.Context) ([]radio.Station, error) {
		listed, err := lister.Stations(ctx)
		if err != nil {
			return nil, err //nolint:wrapcheck // stations errors already say what failed.
		}

		marked, err := favoriteStations(ctx, favs, listed)
		if err != nil {
			return nil, err
		}

		rows := make([]radio.Station, 0, len(listed))

		for i := range listed {
			row := radio.Listed(&listed[i], ffmpeg.SupportFor(listed[i].Codec, ff))

			row.Favorite = marked[listed[i].ID]

			rows = append(rows, row)
		}

		slices.SortStableFunc(rows, func(a, b radio.Station) int {
			switch {
			case a.Favorite == b.Favorite:
				return 0
			case a.Favorite:
				return -1
			default:
				return 1
			}
		})

		return rows, nil
	}
}

// favoriteStations tells which of the stations are favorites.
//
// Parameters:
//   - ctx: bounds the query.
//   - favs: the favorites, or nil to mark none.
//   - listed: the stations.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite station.
//   - error: the query failure.
func favoriteStations(ctx context.Context, favs *favorites.Library, listed []stations.Station) (map[int64]bool, error) {
	if favs == nil || len(listed) == 0 {
		return map[int64]bool{}, nil
	}

	ids := make([]int64, 0, len(listed))
	for i := range listed {
		ids = append(ids, listed[i].ID)
	}

	marked, err := favs.FavoriteStations(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	return marked, nil
}

// playToast pushes the toast of a snapshot's playback error. The failure of stations alone
// clears after its timer, so switching through stations that would not play leaves no stack of
// errors. Any other failure stays until it is dismissed or replaced.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil.
func (m *Model) playToast(st *playback.State) tea.Cmd {
	if _, alone := radio.FailedStations(st); alone {
		return m.view.toasts.FailBrief(st.Err, toast.PlayTitle)
	}

	return m.view.toasts.Fail(st.Err, toast.PlayTitle)
}

// drawRadioTab draws the Radio view's panel, or Browse in its place while it shows, with the
// zones of Browse's picker menus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing station.
//   - vw: the TUI state, which holds the Radio view and Browse.
//   - pal: the styles to draw with.
func drawRadioTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	if vw.browse.Showing() {
		look := radiobrowse.Look{
			Favorites: vw.radio.FavoriteStreams(),
			Failed:    vw.radio.FailedStreams(),
			Zones:     &radiobrowse.Zones{MenuBox: menuBoxZone{}, MenuItem: menuItem},
		}

		radiobrowse.Draw(cv, area, st, vw.browse, &look, pal)

		return
	}

	radio.Draw(cv, area, st, vw.radio, pal)
}

// radioKey handles a key press of the Radio view before the global keys: Browse's keys while it
// shows, where esc goes back to the list, and the list's keys otherwise.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. Other keys, such as the playback keys, are left
//     to the caller.
func (m *Model) radioKey(key string) (tea.Cmd, bool) {
	if m.view.browse.Showing() {
		return m.browseKey(key)
	}

	return m.view.radio.Key(key)
}

// radioAsk opens what the Radio view asks for: the Add station dialog, the Edit station dialog
// of a station, the Import M3U/PLS dialog, or Browse. A model without a station editor opens none
// of the dialogs, and one without a directory offers no Browse.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for Browse's first stations, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) radioAsk(msg tea.Msg) (tea.Cmd, bool) {
	editor := m.opts.Radio.Stations

	switch msg := msg.(type) {
	case radio.AddStationAskMsg:
		if editor != nil {
			m.openAddStation(editor)
		}
	case radio.EditStationAskMsg:
		if editor != nil {
			m.openEditStation(&msg.Station)
		}
	case radio.ImportAskMsg:
		if editor != nil {
			m.openStationImport(msg.Stations)
		}
	case radio.BrowseAskMsg:
		return m.openBrowse(), true
	default:
		return nil, false
	}

	return nil, true
}

// radioMsg handles the messages of the Radio view and its Browse whether they show or not: the
// stations, what the view asks to open, Browse's pages, pauses and lists, and the outcome of its
// adds. While Browse's search
// field has focus in a layout that shows it, with nothing over it, it takes every key press but
// ctrl+c.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Radio view's or Browse's.
func (m *Model) radioMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.radio.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.radioAsk(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if !m.radioTyping() || msg.String() == keymap.Quit {
			return nil, false
		}

		return m.view.browse.TypeKey(msg.String(), msg.Text), true
	case radiobrowse.AddedMsg:
		return m.landBrowseAdd(&msg), true
	default:
		if m.view.browse == nil {
			return nil, false
		}

		return m.view.browse.Update(msg)
	}
}

// radioPaste puts pasted text into Browse's search field while it takes the keys.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the timer of the pause, or nil.
func (m *Model) radioPaste(text string) tea.Cmd {
	if !m.radioTyping() {
		return nil
	}

	return m.view.browse.Paste(form.OneLine(text))
}

// radioTyping reports whether Browse's search field takes the keys: Browse shows in the Radio
// view of a layout that draws it, with no view over it, and its field has focus.
//
// Returns:
//   - bool: whether the field takes the keys.
func (m *Model) radioTyping() bool {
	return m.view.tab == tabRadio && m.view.browse.Typing() && layout.Browses(layout.For(m.width, m.height)) &&
		!tabHidden(&m.view)
}

// resizeRadio takes the number of rows inside the Radio panel, which pages the Radio view's
// cursor and fits Browse.
//
// Parameters:
//   - rows: the rows inside the panel's border.
//
// Returns:
//   - tea.Cmd: the commands for the stations Browse may now show, or nil.
func (m *Model) resizeRadio(rows int) tea.Cmd {
	m.view.radio.Resize(rows)

	if m.view.browse == nil {
		return nil
	}

	return m.view.browse.Resize(rows)
}

// radioCrumbs returns what the breadcrumb shows after the open view's name for Browse: its title
// while it shows in the Radio view.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: Browse's title, or nil.
func radioCrumbs(vw *view) []string {
	if vw.tab != tabRadio || !vw.browse.Showing() {
		return nil
	}

	return []string{radiobrowse.Title}
}

// radioClick hands a click to the Radio view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Radio view's.
func (m *Model) radioClick(tag any) (tea.Cmd, bool) {
	return m.view.radio.Click(tag)
}

// radioDoubleClick hands a double-click to the Radio view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Radio view opens.
func (m *Model) radioDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.radio.DoubleClick(tag)
}

// radioScroll hands a step of the wheel to the Radio view when it turned over one of the view's
// rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Radio view scrolls.
func (m *Model) radioScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.radio.Scroll(tag, key)
}
