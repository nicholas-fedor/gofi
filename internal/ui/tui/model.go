// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// Controls is the part of the playback controller the TUI drives: the playback keys, and the
// queue edits of the Queue view.
type Controls interface {
	queueControls

	Play(ctx context.Context, items []playback.Item, start int) error
	Add(ctx context.Context, items []playback.Item) error
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
}

// stateMsg delivers a new playback snapshot.
type stateMsg playback.State

// errMsg reports a failed controller call.
type errMsg struct {
	// err is the error the call returned.
	err error
}

// Options configures [NewModel].
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Admin changes the sources the Sources view lists and reads the details its cards show.
	Admin SourceAdmin
	// Adder adds the Subsonic servers the add flows ask for. A model without one opens no add
	// flow.
	Adder ServerAdder
	// Jellyfin adds the Jellyfin servers the flows ask for, or is nil.
	Jellyfin JellyfinAdder
	// Plex links the Plex servers the flows ask for, or is nil.
	Plex PlexLinker
	// Secrets opens the secrets store before a flow that keeps credentials opens, or is nil to
	// open the flows at once.
	Secrets SecretsKeeper
	// ThemeFiles reads the theme files the Import theme dialog names and keeps the themes it
	// imports, or is nil to offer no import.
	ThemeFiles ThemeKeeper
	// Setup keeps the music folders and stations the first run picks. A model without one
	// shows no first run.
	Setup LibrarySetup
	// Hooks are what the Settings view reaches beyond the settings themselves.
	Hooks SettingsHooks
	// Radio holds what the Radio view's dialogs and Browse work with.
	Radio RadioOptions
	// Store is the open database, which lists the radio stations. A model without one lists no
	// stations.
	Store *store.Store
	// Covers loads the album covers the art tiles draw. A model without it draws placeholders.
	Covers CoverLoader
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed, which the Radio view
	// shows for the stations only ffmpeg decodes.
	FFmpeg *audio.FFmpeg
	// Output is what the audio output plays through, which the Now playing view and the
	// Settings view name. The zero device leaves their rows out.
	Output audio.Device
	// Settings keeps the theme the Settings view keeps. A model without them keeps it for the
	// session only.
	Settings *settings.Settings
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Sources are the sources the TUI browses, in display order: the local files first, then
	// the servers by name. The first one is active at startup.
	Sources []Source
	// Folder is the folder the first run offers, such as ~/Music, or "".
	Folder string
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Mouse is the ui.mouse setting: whether gofi takes the mouse, which it then hears in cell
	// motion mode. Off, the terminal keeps the mouse for its own selection.
	Mouse bool
	// Welcome shows the first run's Welcome dialog at startup, for a gofi with no music
	// folders and no servers whose first run was not dismissed.
	Welcome bool
}

// Model is the root Bubble Tea model.
type Model struct {
	// log receives errors.
	log zerolog.Logger
	// ctx is the model's lifetime, which the flows' waits derive from.
	ctx context.Context //nolint:containedctx // A flow's wait stops on its own when its dialog closes.
	// ctrl receives the playback commands.
	ctrl Controls
	// run turns work into a command that runs outside the update loop.
	run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// lineup holds the sources, which one is active, and the generation of its requests.
	lineup *sourceSet
	// held is the theme and appearance the settings hold, as their latest change reported them.
	held themePick
	// palette holds the styles of the current theme.
	palette palette
	// opts holds the settings the model was built with.
	opts Options
	// pointer is the state of the mouse: the zones of the frame on screen and the last click.
	pointer pointer
	// state is the latest playback snapshot.
	state playback.State
	// view is the state of the TUI itself.
	view view
	// detected is the terminal appearance, used when ui.appearance is auto.
	detected theme.Appearance
	// unmuted is the volume to restore when mute ends, or zero when not muted.
	unmuted float64
	// width is the window width in cells.
	width int
	// height is the window height in cells.
	height int
}

const (
	// appName is shown in the title bar and the window title.
	appName = "gofi"
	// fallbackTheme is used when ui.theme names no known theme. It is the theme family named
	// after the app.
	fallbackTheme = appName
	// seekStep is the seek distance of an arrow key.
	seekStep = 5 * time.Second
	// seekJump is the seek distance of a shift+arrow key.
	seekJump = 30 * time.Second
	// volumeStep is how much one volume key press changes the volume.
	volumeStep = 0.05
)

// NewModel returns the root model. Controller calls run with ctx, outside the update loop, and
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
func NewModel(ctx context.Context, ctrl Controls, opts *Options) *Model {
	lineup := newSourceSet(ctx, opts.Sources)

	model := &Model{
		ctx:      ctx,
		ctrl:     ctrl,
		run:      runUnder(ctx),
		lineup:   lineup,
		log:      opts.Log,
		opts:     *opts,
		palette:  palette{},
		state:    playback.State{},
		view:     newView(ctx, opts, lineup),
		detected: theme.Dark,
		pointer:  newPointer(time.Now),
		held:     themePick{name: opts.Theme, mode: opts.Appearance},
		unmuted:  0,
		width:    0,
		height:   0,
	}

	model.view.queue = newQueueState(ctrl, model.call)
	model.view.nextList = newQueueState(ctrl, model.call)
	model.view.radio = newRadioState(radioStore{db: opts.Store, ff: opts.FFmpeg}, ctrl, model.run, time.Now)
	model.view.radio.finder = radioFinder{
		root: ctx, dir: opts.Radio.Directory, noter: opts.Radio.Picks, adder: opts.Radio.Stations,
	}
	model.view.sources = newSourcesState(lineup, opts.Admin, model.run, &model.log)
	model.view.artists = newArtistsState(lineup, &model.view.sort, ctrl, model.run, model.call, &model.log)
	model.view.tracks = newTrackState(lineup, ctrl, model.call, model.loadAlbum, &model.log)
	model.view.grid = newAlbumGrid(model.fetchAlbums)

	model.showSource()
	model.listSources()
	model.repaint()
	model.openWelcome(ctx)

	return model
}

// Init asks the terminal for its background color when the appearance follows it, warns of the
// servers that need signing in to, and counts the audio files of the first run's folder. It
// asks no source for anything: the first window size starts loading the active source's albums.
//
// Returns:
//   - tea.Cmd: the background color request, the warnings' timers and the count, or nil.
func (m *Model) Init() tea.Cmd {
	warnings := tea.Batch(m.signInToasts(nil), m.countWelcome())

	if m.opts.Appearance == appearanceAuto {
		return tea.Batch(tea.RequestBackgroundColor, warnings)
	}

	return warnings
}

// Update handles one message. The mouse messages go to the zones of the frame on screen first.
// The flows take theirs next, and every key press but ctrl+c and every paste while one of their
// dialogs shows. The help overlay takes every key press while it shows, but ctrl+c. The Search
// view takes its own messages next, and every key press and paste while it shows. Update then
// lists the sources as they are after the message, in the sidebar and the open source menu, so
// a status or count that changes shows at once, gives the focus back to the main panel when it
// should have it, keeps the zones of the frame the message leaves,
// warns of each server that now needs signing in to, and loads the covers the frame shows.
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

	cmd, ok := m.mouseMsg(msg)
	if !ok {
		cmd, ok = m.flowMsg(msg)
	}

	if !ok {
		ok = m.helpMsg(msg)
	}

	if !ok {
		cmd, ok = m.searchMsg(msg)
	}

	if !ok {
		cmd, ok = m.viewMsg(msg)
	}

	if !ok {
		cmd, ok = m.liveMsg(msg)
	}

	if !ok {
		cmd = m.handle(msg)
	}

	m.listSources()
	m.keepFocus()
	m.keepZones()

	return m, tea.Batch(cmd, m.signInToasts(before), m.loadArt())
}

// View draws the current frame. It changes nothing: the update loop keeps the frame's zones.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title, and with the mouse
//     in cell motion mode while ui.mouse is on.
func (m *Model) View() tea.View {
	out := tea.NewView(m.frame().Render())

	out.AltScreen = true
	out.WindowTitle = appName

	if m.opts.Mouse {
		out.MouseMode = tea.MouseModeCellMotion
	}

	if item, ok := current(&m.state); ok {
		out.WindowTitle = item.Title + separator + appName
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
	case albumPageMsg:
		return m.landAlbums(&msg)
	case tracksMsg:
		return m.landTracks(&msg)
	case errMsg:
		m.log.Warn().Err(msg.err).Msg("playback command failed")

		return m.failed(msg.err, toastPlayTitle)
	case toastTickMsg:
		m.view.toasts.tick(msg)
	case tea.KeyPressMsg:
		return m.press(msg.String())
	default:
		// Other messages change nothing.
	}

	return nil
}

// resize takes the new window size, keeps the album cursor in view and the search results
// fitted to their panel, fits the Albums grid and the Settings view to the main panel, and asks
// for the albums, artists and tracks the larger lists may now show. The first size starts loading
// the active source. A size whose layout has no main panel closes the menus, the help overlay and
// the Now playing and Settings views, putting back a theme preview, and stops the search, which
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
	m.follow()

	if !browses(modeFor(width, height)) {
		m.view.closeMenus()

		m.view.help.open = false
		m.closeCovers()

		if m.view.searching {
			m.endSearch()
		}
	}

	m.view.search.resize(searchRows(height))
	m.view.queue.resize(panelHeight(height))

	browsed := m.view.radio.resize(panelHeight(height) - borderCells)

	if m.view.detail != nil {
		m.view.detail.resize(panelHeight(height))
	}

	if m.view.settings != nil {
		m.view.settings.resize(panelHeight(height))
	}

	m.view.grid.fit(mainPanelWidth(width, height), panelHeight(height))

	return tea.Batch(
		m.loadAlbums(), m.view.artists.resize(artistsRows(height)), m.view.tracks.resize(listRows(height)), browsed,
	)
}

// setState stores a snapshot, keeps the cursor in range, and logs each new playback error and
// shows it as a toast. A station's stream that says something new about itself loads the
// stations again, so the details it filled in show.
//
// Parameters:
//   - st: the new playback snapshot.
//
// Returns:
//   - tea.Cmd: the command that loads the stations again, or nil. An error toast has no timer.
func (m *Model) setState(st *playback.State) tea.Cmd {
	var cmd tea.Cmd

	if st.Err != nil && !errors.Is(st.Err, m.state.Err) {
		m.log.Error().Err(st.Err).Msg("playback")

		cmd = m.failed(st.Err, toastPlayTitle)
	}

	m.state = *st
	m.view.cursor = min(m.view.cursor, max(len(upNext(&m.state))-1, 0))

	return tea.Batch(cmd, m.view.radio.observe(&m.state))
}
