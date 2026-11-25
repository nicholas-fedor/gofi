// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/sixel"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/mouse"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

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
	// keys are the player's transport keys, which keep the volume a mute restores.
	keys *transport.Keys
	// run turns work into a command that runs outside the update loop.
	run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// lineup holds which source is active, and the generation of its requests.
	lineup *active.Sources
	// follower holds the sources and what the TUI learns of each, which lineup shares.
	follower *sourcelist.Follower
	// runtimes hand each view what it reaches outside itself through.
	runtimes *active.Runtimes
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
	// opening is what the dialogs the model opened with start, such as the first run's count of
	// its folder, which the first Init hands the program.
	opening tea.Cmd
	// themes holds the themes the TUI paints with, the pick it shows and the styles in use.
	themes *themes.Themes
	// quit holds the last key press and what q does, which tell whether gofi serve stops as the
	// TUI quits.
	quit *terminal.Quit
	// sixel draws the sixel images the frame places once it is on the screen.
	sixel sixel.Painter
	// mouse is the state of the mouse: the zones of the frame on screen, the last click and the
	// drag of the progress bar.
	mouse *mouse.Mouse
	// regions builds what each region of the screen shows, and holds which panel has focus.
	regions *frame.Regions
	// view is the state of the TUI itself.
	view view
	// state is the latest playback snapshot.
	state playback.State
	// width is the window width in cells.
	width int
	// height is the window height in cells.
	height int
	// started reports whether a program ran the model already, so a model that opens again as
	// it was left warns and counts nothing again.
	started bool
}

const (
	// appName is shown in the title bar and the window title.
	appName = build.Name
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
	follower := sourcelist.NewFollower(opts.Listed)

	model := &Model{
		ctx:      ctx,
		ctrl:     ctrl,
		keys:     nil,
		run:      ask.Under(ctx),
		lineup:   active.NewSources(ctx, follower),
		follower: follower,
		runtimes: nil,
		changes:  nil,
		listings: nil,
		events:   nil,
		log:      opts.Log,
		opts:     *opts,
		state:    playback.State{},
		view:     newView(),
		themes:   nil,
		mouse:    nil,
		regions:  nil,
		drawn:    nil,
		canvas:   nil,
		opening:  nil,
		width:    0,
		height:   0,
		sixel:    sixel.New(),
		quit:     terminal.NewQuit(opts.Stop, opts.QQuits),
		started:  false,
	}

	model.themes = model.newThemes()
	model.view.dialogs = model.newDialogs()

	model.registerParts(warm.New(ctx, follower))

	model.keys = transport.NewKeys(ctrl, model.call)
	model.view.upNext = upnext.New(table.NewQueueCursor(ctrl, model.call, model.snapshot), ctrl, model.call)
	model.view.artwork = artwork.New(ctx, opts.Covers, opts.CoverArt, &model.log)
	model.mouse = model.newMouse()
	model.regions = model.newRegions()

	model.view.panel.Listed().ListSources()
	model.themes.Repaint()

	if opts.Welcome {
		model.opening, _ = model.view.dialogs.Ask(ask.WelcomeMsg{}, model.width, model.height)
	}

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
		warnings = tea.Batch(m.signInToasts(nil), m.opening, m.lineup.CountLocal(m.run))
	}

	if m.themes.Kept().Mode == theme.ModeAuto {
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
//   - it warns of each server that now needs signing in to, and of a dialog the theme editor's
//     edits held back.
//   - it keeps the zones of the frame the message leaves, with those warnings on it.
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
	before := m.view.panel.Listed().Choices()

	if cmd, ok := m.quit.Note(msg); ok {
		return m, cmd
	}

	cmd, ok := m.dispatch(msg)
	if !ok {
		cmd = m.handle(msg)
	}

	m.view.panel.Listed().ListSources()
	m.keepFocus()

	// The warnings push their toasts now, so the frame kept next shows them.
	warnings := tea.Batch(m.signInToasts(before), m.view.dialogs.RefusedToast())

	m.keepZones()

	return m, tea.Batch(
		cmd, warnings, m.regions.LoadArt(m.width, m.height, &m.state, m.themes.Palette().Theme),
		m.view.artwork.DrawModeIcons(m.themes.Palette().Theme), m.view.panel.LoadMarks(&m.state),
		m.askCellSize(msg), m.planSixels(msg),
		m.view.panel.FollowWarm(m.view.dialogs.Covers()),
	)
}

// View draws the current frame: the one the last update drew, or else a new one. It changes
// nothing: the update loop keeps the frame's zones.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title, and with the mouse
//     in cell motion mode while ui.mouse is on.
func (m *Model) View() tea.View {
	drawn := m.drawn
	if drawn == nil {
		drawn = m.frame()
	}

	out := tea.NewView(drawn.Render())

	out.AltScreen = true
	out.WindowTitle = appName

	if m.mouse.On() {
		out.MouseMode = tea.MouseModeCellMotion
	}

	if item, ok := m.state.NowPlaying(); ok {
		out.WindowTitle = format.Printable(item.Title, "") + style.Separator + appName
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
		m.themes.Background(&msg)
	case live.StateMsg:
		st := playback.State(msg)

		return m.setState(&st)
	case ask.CallFailedMsg:
		m.log.Warn().Err(msg.Err).Msg("playback command failed")

		return m.view.toasts.Fail(msg.Err, ask.PlayTitle)
	case toast.TickMsg:
		m.view.toasts.Tick(msg)
	case tea.KeyPressMsg:
		return m.press(msg.String())
	default:
		return m.view.panel.Lists(msg)
	}

	return nil
}

// reattach makes the model ready for another terminal. The covers and the sixel pictures forget the
// terminal before. The mouse forgets its zones, its clicks and its drag. No key has been pressed
// yet, and what q does stays as the settings last said.
func (m *Model) reattach() {
	m.view.artwork.Reattach()

	m.sixel = sixel.New()
	m.mouse.Reset()
	m.quit.Reset()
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

	if !layout.Browses(layout.For(width, height)) {
		m.view.panel.CloseMenus()

		m.view.help.Open = false
		m.view.panel.Cover().CloseCovers()
		m.view.panel.Cover().LeaveSearch()
	}

	// A layout without the main panel gives the parts no room, which closes their menus.
	area := layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}
	if layout.Browses(layout.For(width, height)) {
		area = layout.MainPanel(width, height)
	}

	return m.view.panel.Tabs().ResizeParts(area)
}

// setState stores a snapshot and keeps the cursor in range. It logs each new playback error and
// shows it as a toast. Every part follows the snapshot, such as the Radio view, which loads the
// stations again when a station's stream says something new about itself.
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

		cmd = m.view.toasts.PlayFailed(st)
	}

	m.state = *st

	m.view.upNext.Clamp(len(m.state.UpNext()))

	return tea.Batch(cmd, m.view.panel.Tabs().PartsAll(panelview.PlaybackMsg{State: &m.state}))
}

// snapshot returns the latest playback snapshot the model took, which the Queue view and the
// Up next list act on.
//
// Returns:
//   - *playback.State: the snapshot.
func (m *Model) snapshot() *playback.State {
	return &m.state
}
