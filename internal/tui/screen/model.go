// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/mouse"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// Model is the root Bubble Tea model.
type Model struct {
	// log receives errors.
	log *zerolog.Logger
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// state is the latest playback snapshot, which the views and the Up next panel act on.
	state *playback.State
	// toasts is the stack of notifications drawn over the main panel.
	toasts *toast.Stack
	// motion is the clock of the animations.
	motion *motion.Motion
	// reports holds the scrobbler's latest report and the services whose queued plays a toast
	// reported.
	reports *scrobble.Reports
	// follower holds the sources and what the TUI learns of each.
	follower *sourcelist.Follower
	// kinds declares the kinds of source, which word the warning for a server that needs signing
	// in to. It is nil to declare none.
	kinds accounts.Declarer
	// sources holds which source is active, and the generation of its requests.
	sources *active.Sources
	// panel is the main panel: the tabs with their views, what shows in the open tab's place, and
	// the marks of the favorites the views show.
	panel *panel.Panel
	// keys are the player's transport keys, which keep the volume a mute restores.
	keys *transport.Keys
	// upNext is the Up next panel's scroll and cursor and the Mini player queue's cursor, with
	// their keys.
	upNext *upnext.Panel
	// dialogs holds the dialog open over the screen, such as Add Navidrome / Subsonic, and the
	// first run's Welcome dialog beneath the others.
	dialogs *dialog.Host
	// art holds the album covers the art tiles draw and the sixel images the frame places.
	art *artwork.Artwork
	// themes holds the themes the TUI paints with, the pick it shows and the styles in use.
	themes *themes.Themes
	// quit holds the last key press and what q does, which tell whether gofi serve stops as the
	// TUI quits.
	quit *terminal.Quit
	// mouse is the state of the mouse: the zones of the frame on screen, the last click and the
	// drag of the progress bar.
	mouse *mouse.Mouse
	// regions builds what each region of the screen shows, and holds which panel has focus.
	regions *frame.Regions
	// drawn is the frame the last update drew to keep its zones and pictures, which View
	// renders rather than drawing it again, or nil when the update drew none.
	drawn *canvas.Canvas
	// canvas is what every frame is drawn on, kept from one frame to the next.
	canvas *canvas.Canvas
	// opening is what the dialogs the model opened with start, such as the first run's count of
	// its folder, which the first Init hands the program.
	opening tea.Cmd
	// side is the sidebar's cursor, which shows while the sidebar has focus.
	side sidebar.Cursor
	// width is the window width in cells.
	width int
	// height is the window height in cells.
	height int
	// started reports whether a program ran the model already, so a model that opens again as
	// it was left warns and counts nothing again.
	started bool
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help help.State
	// end is what the time at the end of the players' progress shows, the length until a click on
	// it shows the time left.
	end transport.EndTime
}

// Deps is what a [Model] holds: the owners the TUI root builds, and the state the screen shares
// with them.
type Deps struct {
	// Log receives errors.
	Log *zerolog.Logger
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// State is the playback snapshot the screen keeps current, which the views read.
	State *playback.State
	// Toasts is the stack of notifications.
	Toasts *toast.Stack
	// Motion is the clock of the animations.
	Motion *motion.Motion
	// Reports holds the scrobbler's latest report.
	Reports *scrobble.Reports
	// Follower holds the sources and what the TUI learns of each.
	Follower *sourcelist.Follower
	// Kinds declares the kinds of source, which word the warning for a server that needs signing
	// in to. It is nil to declare none.
	Kinds accounts.Declarer
	// Sources holds which source is active.
	Sources *active.Sources
	// Panel is the main panel, whose Key is the screen's [Model.Key].
	Panel *panel.Panel
	// Dialogs holds the dialogs.
	Dialogs *dialog.Host
	// Themes holds the themes the screen paints with.
	Themes *themes.Themes
	// Ctrl is the controller the player's transport keys and the Up next panel drive.
	Ctrl Controls
	// Covers loads the album covers the art tiles draw.
	Covers artwork.CoverLoader
	// Stop stops gofi serve, which the quit keys of an attached TUI call, or is nil when the TUI
	// is gofi itself.
	Stop func()
	// CoverArt is the ui.cover_art setting: auto, kitty, sixel or blocks.
	CoverArt string
	// Quits is the ui.q setting as the TUI starts, which says whether q quits gofi serve rather than
	// closing the TUI.
	Quits bool
	// Mouse is the ui.mouse setting: whether gofi takes the mouse, which it then hears in cell
	// motion mode. Off, the terminal keeps the mouse for its own selection.
	Mouse bool
}

// Controls is the part of the playback controller the screen drives: the player's transport keys,
// and the jumps and queue edits of the Up next panel.
type Controls interface {
	transport.Controls
	table.QueuePlayer
}

const (
	// appName is shown in the title bar and the window title.
	appName = build.Name
)

// New returns the root model, which lists the sources as the sidebar shows them.
//
// It builds what it holds of its own: the player's transport keys, the Up next panel, the album
// covers, the quit rules, the mouse and the regions.
//
// Parameters:
//   - ctx: the context the covers load under.
//   - deps: the owners the model holds, and the state it shares with them.
//
// Returns:
//   - *Model: the model, with no window size yet and the main panel in focus.
func New(ctx context.Context, deps *Deps) *Model {
	call := ask.Calling(deps.Run)
	model := &Model{
		log: deps.Log, run: deps.Run, state: deps.State, toasts: deps.Toasts, motion: deps.Motion,
		reports: deps.Reports, follower: deps.Follower, kinds: deps.Kinds, sources: deps.Sources, panel: deps.Panel,
		keys: transport.NewKeys(deps.Ctrl, call), upNext: nil, dialogs: deps.Dialogs, themes: deps.Themes,
		art: artwork.New(ctx, deps.Covers, deps.CoverArt, deps.Log), quit: terminal.NewQuit(deps.Stop, deps.Quits),
		mouse: nil, regions: nil,
		drawn: nil, canvas: nil, opening: nil, side: sidebar.Cursor{}, help: help.State{Open: false},
		end:   transport.EndLength,
		width: 0, height: 0, started: false,
	}

	model.upNext = upnext.New(
		table.NewQueueCursor(deps.Ctrl, call, func() *playback.State { return model.state }), deps.Ctrl, call,
	)

	model.mouse = mouse.New(&mouse.Deps{
		Clock: time.Now, State: func() *playback.State { return model.state }, Size: model.Size, Key: model.Key,
		Focus: model.focusPress, Panel: model.panel, Keys: model.keys, UpNext: model.upNext, Dialogs: model.dialogs,
		Toasts: model.toasts, Help: &model.help, End: &model.end, On: deps.Mouse,
	})
	model.regions = frame.New(&frame.Deps{
		Panel: model.panel, UpNext: model.upNext, Dialogs: model.dialogs, Toasts: model.toasts, Art: model.art,
		Help: &model.help, Side: &model.side, Follower: model.follower, End: &model.end, Clock: time.Now,
	})

	model.panel.Listed().ListSources()

	return model
}

// Detach returns the message that quits the TUI as its program's context ends, leaving gofi
// serve running.
//
// Returns:
//   - tea.Msg: a [terminal.DetachMsg].
//
//nolint:ireturn // The program takes the detach as a tea.Msg.
func (m *Model) Detach() tea.Msg {
	return terminal.DetachMsg{}
}

// Farewell returns the sequences that delete every image gofi uploaded as kitty graphics and turn
// pixel reports of the pointer off, as gofi leaves the terminal. It returns "" for neither.
//
// Returns:
//   - string: the sequences.
func (m *Model) Farewell() string {
	return m.art.Farewell() + m.mouse.Farewell()
}

// Filter decides, as the TUI quits, whether gofi serve stops with it, and puts the pointer's
// reports in cells, dropping those that change nothing. Every other message passes untouched.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Msg: the message, the report the mouse makes of it, or nil.
//
//nolint:ireturn // [tea.WithFilter] takes a filter that returns a tea.Msg.
func (m *Model) Filter(msg tea.Msg) tea.Msg {
	return m.mouse.Filter(m.quit.Filter(msg))
}

// Init asks the terminal for its background color when the appearance follows it, and whether it
// reports the pointer in pixels. It warns of the servers that need signing in to and counts the
// audio files of the first run's folder. It counts the local files' albums, artists and tracks. A
// model that opens again as it was left, on another terminal, only asks the terminal.
//
// Returns:
//   - tea.Cmd: the questions, the warnings' timers and the counts, or nil.
func (m *Model) Init() tea.Cmd {
	var warnings tea.Cmd

	// A model that opens again draws its first frame for the terminal it opens on.
	m.drawn = nil

	if !m.started {
		m.started = true
		warnings = tea.Batch(m.signInToasts(nil), m.opening, m.sources.CountLocal(m.run))
	}

	if m.themes.Kept().Mode == theme.ModeAuto {
		return tea.Batch(tea.RequestBackgroundColor, warnings, m.mouse.Probe())
	}

	return tea.Batch(warnings, m.mouse.Probe())
}

// Reattach makes the model ready for another terminal. The covers, the sixel pictures and the clock
// of the animations forget the terminal before. The mouse forgets its zones, its clicks and its
// drag. No key has been pressed yet, and what q does stays as the settings last said.
func (m *Model) Reattach() {
	m.art.Reattach()
	m.motion.Reset()
	m.mouse.Reset()
	m.quit.Reset()
}

// Size returns the window's size, which the themes fit the Settings view to and the dialogs
// check before a flow opens.
//
// Returns:
//   - width: the window width in cells, or 0 before the first size.
//   - height: the window height in cells, or 0 before the first size.
//
//nolint:nonamedreturns // Same-type returns need names.
func (m *Model) Size() (width, height int) {
	return m.width, m.height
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
//   - it asks which of the rows near the ones the frame shows are favorites.
//   - it loads the covers the frame shows, once no drag moves a scrollbar's thumb.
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
	before := m.panel.Listed().Choices()

	if cmd, ok := m.quit.Note(msg); ok {
		return m, cmd
	}

	cmd, ok := m.dispatch(msg)
	if !ok {
		cmd = m.handle(msg)
	}

	m.panel.Listed().ListSources()
	m.keepFocus()

	// The warnings push their toasts now, so the frame kept next shows them.
	warnings := tea.Batch(m.signInToasts(before), m.dialogs.RefusedToast())

	m.keepZones()

	return m, tea.Batch(cmd, warnings, m.frameLoads(msg), m.mouse.FollowMenus())
}

// View draws the current frame: the one the last update drew, or else a new one. It changes
// nothing: the update loop keeps the frame's zones.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title, the reports of the
//     terminal's focus, and the mouse in cell motion mode while ui.mouse is on.
func (m *Model) View() tea.View {
	drawn := m.drawn
	if drawn == nil {
		drawn = m.Frame()
	}

	out := tea.NewView(drawn.Render())

	out.AltScreen = true
	out.ReportFocus = true
	out.WindowTitle = appName

	if m.mouse.On() {
		out.MouseMode = tea.MouseModeCellMotion
	}

	if item, ok := m.state.NowPlaying(); ok {
		out.WindowTitle = format.Printable(item.Title, "") + style.Separator + appName
	}

	return out
}

// Welcome opens the first run's Welcome dialog, for a gofi that lacks both music folders and
// servers and whose first run was not dismissed.
//
// What the dialog starts, such as the count of its folder, waits for the first Init.
func (m *Model) Welcome() {
	m.opening, _ = m.dialogs.Ask(ask.WelcomeMsg{}, m.width, m.height)
}

// signInToasts pushes a warning for each server that needs signing in to and did not before, such
// as one whose token was refused. With no earlier listing, it warns of all the servers that need
// signing in to.
//
// A server of a kind that signs in by linking, such as Plex, is warned of as no longer linked, and
// any other by its name.
//
// Parameters:
//   - before: the sources as they were listed before, or nil to warn of every server that
//     needs signing in to.
//
// Returns:
//   - tea.Cmd: the timers of the warnings, or nil when none was pushed.
func (m *Model) signInToasts(before []sourcelist.Choice) tea.Cmd {
	signIns := m.follower.NewSignIns(before)
	cmds := make([]tea.Cmd, 0, len(signIns))

	for i := range signIns {
		title := toast.SignInTitle(signIns[i].Name)
		if decl := accounts.DeclarationOf(signIns[i].Kind, m.kinds); decl.Links() {
			title = toast.NotLinkedTitle(decl.Label)
		}

		cmds = append(cmds, m.toasts.Push(ask.Warning, title, toast.SignInBody))
	}

	return tea.Batch(cmds...)
}
