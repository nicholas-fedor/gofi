// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// stateMsg delivers a new playback snapshot.
type stateMsg playback.State

// errMsg reports a failed controller call.
type errMsg struct {
	// err is the error the call returned.
	err error
}

// Model is the root Bubble Tea model.
type Model struct {
	// opts holds the settings the model was built with.
	opts modelOptions
	// log receives errors.
	log zerolog.Logger
	// ctx is the model's lifetime, which the flows' waits derive from.
	ctx context.Context //nolint:containedctx // A flow's wait stops on its own when its dialog closes.
	// ctrl receives the playback commands.
	ctrl Controls
	// run turns work into a command that runs outside the update loop.
	run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// lineup holds the sources, which one is active, and the generation of its requests.
	lineup *lineup
	// changes signals each change of the settings, which [Run] forwards. [New] takes it before it
	// reads the settings. It is nil for a model built without settings.
	changes <-chan struct{}
	// listings delivers what the source registry lists after each change, which [Run] forwards,
	// or is nil for a model built without a registry.
	listings <-chan source.Listing
	// events delivers the changes made outside the TUI for the model's lifetime, or is nil. [Run]
	// forwards them while a program runs the model, and they wait for the next program meanwhile.
	events <-chan changes.Change
	// drawn is the frame the last update drew to keep its zones and pictures, which View
	// renders rather than drawing it again, or nil when the update drew none.
	drawn *canvas.Canvas
	// canvas is what every frame is drawn on, kept from one frame to the next.
	canvas *canvas.Canvas
	// held is the theme and appearance the settings hold, as their latest change reported them.
	held theme.Pick
	// lastKey is the last key press, which tells a quit from a close.
	lastKey string
	// palette holds the styles of the current theme.
	palette style.Palette
	// sixel draws the sixel images the frame places once it is on the screen.
	sixel artwork.SixelPainter
	// pointer is the state of the mouse: the zones of the frame on screen and the last click.
	pointer pointer
	// view is the state of the TUI itself.
	view view
	// state is the latest playback snapshot.
	state playback.State
	// detected is the terminal appearance, used when ui.appearance is auto.
	detected theme.Appearance
	// unmuted is the volume to restore when mute ends, or zero when not muted.
	unmuted float64
	// width is the window width in cells.
	width int
	// height is the window height in cells.
	height int
	// qQuits reports whether ui.q makes q quit gofi serve, as the settings last said.
	qQuits bool
	// started reports whether a program ran the model already, so a model that opens again as
	// it was left warns and counts nothing again.
	started bool
}

const (
	// appName is shown in the title bar and the window title.
	appName = build.Name
	// seekStep is the seek distance of an arrow key.
	seekStep = 5 * time.Second
	// seekJump is the seek distance of a shift+arrow key.
	seekJump = 30 * time.Second
	// volumeStep is how much one volume key press changes the volume.
	volumeStep = 0.05
)

// newModel returns the root model. Controller calls run with ctx, outside the update loop, and
// the requests made of the sources run under contexts derived from it.
//
// Parameters:
//   - ctx: the context controller calls run with, and the root of the source requests.
//   - ctrl: the controller the model drives.
//   - opts: the sources, the theme and appearance settings and the logger.
//
// Returns:
//   - *Model: the model, painted with the chosen theme, with the first source active and none
//     of its albums loaded, and an empty search of the sources.
func newModel(ctx context.Context, ctrl Controls, opts *modelOptions) *Model {
	lineup, lists := newLineup(ctx, opts.Listed), ownLists(opts)

	lineup.own = ownSource(lists)

	model := &Model{
		ctx:      ctx,
		ctrl:     ctrl,
		run:      runUnder(ctx),
		lineup:   lineup,
		changes:  nil,
		listings: nil,
		events:   nil,
		log:      opts.Log,
		opts:     *opts,
		palette:  style.Palette{},
		state:    playback.State{},
		view:     newView(),
		detected: theme.Dark,
		pointer:  newPointer(time.Now),
		drawn:    nil,
		canvas:   nil,
		held:     theme.Pick{Name: opts.Theme, Mode: opts.Appearance},
		unmuted:  0,
		width:    0,
		height:   0,
		sixel:    artwork.NewSixelPainter(),
		lastKey:  "",
		qQuits:   opts.QQuits,
		started:  false,
	}

	model.view.queue = queue.New(model.runtime(tabQueue))
	model.view.register(tabQueue, model.view.queue)

	model.view.tracks = tracks.New(model.runtime(tabTracks))
	model.view.register(tabTracks, model.view.tracks)

	model.view.nextList = queue.New(&tuiview.Runtime{
		Player: ctrl, Lineup: nil, Favorites: nil, Call: model.call, Load: model.loadItems, State: model.snapshot,
		Gone: nil,
	})
	model.view.search = newSearchView(ctx, model)

	model.view.radio = newRadioView(model, radioRows(opts))
	model.view.browse = newBrowseView(ctx, model)
	model.view.sources = newSourcesView(lineup, opts.Admin, model.run, &model.log)
	model.view.artists = newArtistsView(model)
	model.view.albums = newAlbumsView(model)
	model.view.lists = newPlaylistsView(model, lists)
	model.view.addTo = playlistsview.NewAddTo(ownLibrary(opts), model.run)
	model.view.artwork = artwork.New(ctx, opts.Covers, opts.CoverArt, &model.log)

	model.view.albums.Show()
	model.listSources()
	model.repaint()
	model.openWelcome(ctx)

	return model
}

// Init asks the terminal for its background color when the appearance follows it. It warns of the
// servers that need signing in to and counts the audio files of the first run's folder. It counts
// the local files' albums, artists and tracks from their index for the sidebar. It asks no server
// for anything: the first window size starts loading the active source's albums. A model that opens
// again as it was left, on another terminal, only asks for the background color.
//
// Returns:
//   - tea.Cmd: the background color request, the warnings' timers and the counts, or nil.
func (m *Model) Init() tea.Cmd {
	var warnings tea.Cmd

	// A model that opens again draws its first frame for the terminal it opens on.
	m.drawn = nil

	if !m.started {
		m.started = true
		warnings = tea.Batch(m.signInToasts(nil), m.countWelcome(), m.countLocal())
	}

	if m.opts.Appearance == theme.ModeAuto {
		return tea.Batch(tea.RequestBackgroundColor, warnings)
	}

	return warnings
}

// Update handles one message. The mouse messages go to the zones of the frame on screen first. The
// flows take theirs next. While one of their dialogs shows, they also take every key press but
// ctrl+c and every paste. The help overlay takes every key press but ctrl+c while it shows. A field
// of the Settings view takes them and every paste while it is edited. The Search view takes its own
// messages next, and every key press and paste while it shows. After the message, Update does
// these:
//   - it lists the sources as they are in the sidebar and the open source menu, so a status or
//     count that changes shows at once.
//   - it gives the focus back to the main panel when it should have it.
//   - it keeps the zones of the frame the message leaves.
//   - it warns of each server that now needs signing in to.
//   - it loads the covers the frame shows.
//   - it asks which of the rows the views hold are favorites.
//
// Parameters:
//   - msg: the message to handle.
//
// Returns:
//   - tea.Model: the model itself.
//   - tea.Cmd: the command the message starts, or nil.
//
//nolint:ireturn // The [tea.Model] interface requires returning tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.view.lineup

	if cmd, ok := m.noteQuit(msg); ok {
		return m, cmd
	}

	cmd, ok := m.dispatch(msg)
	if !ok {
		cmd = m.handle(msg)
	}

	m.listSources()
	m.keepFocus()
	m.keepZones()

	return m, tea.Batch(
		cmd, m.signInToasts(before), m.loadArt(), m.view.artwork.DrawModeIcons(m.palette.Theme), m.loadMarks(),
		m.askCellSize(msg), m.planSixels(msg), m.followWarm(), m.refusedToast(),
	)
}

// View draws the current frame: the one the last update drew, or else a new one. It changes
// nothing: the update loop keeps the frame's zones.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title, and with the mouse
//     in cell motion mode while ui.mouse is on.
func (m *Model) View() tea.View {
	frame := m.drawn
	if frame == nil {
		frame = m.frame()
	}

	out := tea.NewView(frame.Render())

	out.AltScreen = true
	out.WindowTitle = appName

	if m.opts.Mouse {
		out.MouseMode = tea.MouseModeCellMotion
	}

	if item, ok := m.state.NowPlaying(); ok {
		out.WindowTitle = media.Printable(item.Title, "") + style.Separator + appName
	}

	return out
}

// handle updates the model for one message.
//
// Parameters:
//   - msg: the message to handle.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
func (m *Model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height)
	case tea.BackgroundColorMsg:
		m.background(&msg)
	case stateMsg:
		st := playback.State(msg)

		return m.setState(&st)
	case tracksMsg:
		return m.landTracks(&msg)
	case errMsg:
		m.log.Warn().Err(msg.err).Msg("playback command failed")

		return m.view.toasts.Fail(msg.err, toast.PlayTitle)
	case toast.TickMsg:
		m.view.toasts.Tick(msg)
	case tea.KeyPressMsg:
		return m.press(msg.String())
	default:
		return m.handleLists(msg)
	}

	return nil
}

// handleLists handles the favorites' answers for the marks, and the outcome of the favorite key,
// which handle leaves.
//
// Parameters:
//   - msg: the message to handle.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
func (m *Model) handleLists(msg tea.Msg) tea.Cmd {
	if m.view.marks.Update(msg) {
		return nil
	}

	switch msg := msg.(type) {
	case favoriteToggledMsg:
		return m.landFavorite(&msg)
	default:
		// Other messages change nothing.
	}

	return nil
}

// resize takes the new window size. It keeps the album cursor in view and the search results fitted
// to their panel. It fits the Albums grid and the Settings view to the main panel. It asks for the
// albums, artists and tracks the larger lists may now show. The first size starts loading the
// active source. A size whose layout has no main panel closes the menus, the help overlay and the
// Now playing and Settings views, putting back a theme preview. It also stops the search, which
// only the compact and full layouts draw.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (m *Model) resize(width, height int) tea.Cmd {
	m.width, m.height = width, height
	m.view.albums.Resize(listRows(height), mainPanelWidth(width, height), panelHeight(height))

	if !layout.Browses(layout.For(width, height)) {
		m.view.closeMenus()

		m.view.help.Open = false
		m.closeCovers()

		if m.view.search.Showing() {
			m.view.search.Close()
		}
	}

	m.view.search.Resize(searchRows(height))

	browsed := m.resizeRadio(panelHeight(height) - style.BorderCells)

	if m.view.detail != nil {
		m.view.detail.Resize(panelHeight(height))
	}

	if m.view.settings != nil {
		m.view.settings.Resize(panelHeight(height))
	}

	// A layout without the main panel gives the parts no room, which closes their menus.
	area := layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}
	if layout.Browses(layout.For(width, height)) {
		area = mainPanelRect(width, height)
	}

	return tea.Batch(
		m.view.resizeParts(area),
		m.view.albums.Load(), m.view.artists.Resize(artists.Rows(listRows(height))), browsed,
		m.view.lists.Resize(listRows(height), mainPanelWidth(width, height), panelHeight(height)),
	)
}

// setState stores a snapshot and keeps the cursor in range. It logs each new playback error and
// shows it as a toast. A station's stream that says something new about itself loads the stations
// again, so the details it filled in show.
//
// Parameters:
//   - st: the new playback snapshot.
//
// Returns:
//   - tea.Cmd: the commands that reload the stations and time a station's error toast, or nil.
func (m *Model) setState(st *playback.State) tea.Cmd {
	var cmd tea.Cmd

	if st.Err != nil && !errors.Is(st.Err, m.state.Err) {
		m.log.Error().Err(st.Err).Msg("playback")

		cmd = m.playToast(st)
	}

	m.state = *st
	m.followOutput(st)

	m.view.cursor = min(m.view.cursor, max(len(m.state.UpNext())-1, 0))

	return tea.Batch(cmd, m.view.radio.Observe(&m.state))
}

// snapshot returns the latest playback snapshot the model took, which the Queue view and the
// Up next list act on.
//
// Returns:
//   - *playback.State: the snapshot.
func (m *Model) snapshot() *playback.State {
	return &m.state
}
