// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/query"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
)

// part takes a message the TUI dispatches, and reports whether it took it.
type part func(msg tea.Msg) (tea.Cmd, bool)

// dispatch offers a message to the TUI's parts one after another, and stops at the first that takes
// it. When several parts would take a message, the earliest in the order gets it. The parts come in
// this order:
//   - the clock of the animations.
//   - the pictures and the pointer.
//   - the dialogs and the help overlay.
//   - the typing in the Settings view and the Search view.
//   - the views and the art tiles.
//   - what follows the program's live inputs.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether a part took the message. A message that every part leaves is handled by the
//     update itself.
func (m *Model) dispatch(msg tea.Msg) (tea.Cmd, bool) {
	for _, take := range m.parts() {
		if cmd, ok := take(msg); ok {
			return cmd, true
		}
	}

	return nil, false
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
	case tea.ResumeMsg:
		return m.mouse.Resume()
	case tea.BackgroundColorMsg:
		m.themes.Background(&msg)
	case live.StateMsg:
		st := playback.State(msg)

		return m.setState(&st)
	case ask.CallFailedMsg:
		m.log.Warn().Err(msg.Err).Msg("playback command failed")

		return m.toasts.Fail(msg.Err, ask.PlayTitle)
	case toast.TickMsg:
		return m.toasts.Tick(msg)
	case tea.KeyPressMsg:
		return m.press(msg.String())
	case ask.PressMsg:
		return m.press(msg.Key)
	default:
		return m.panel.Lists(msg)
	}

	return nil
}

// liveMsg handles what changes while the TUI runs without the TUI asking for it:
//   - the settings after a change.
//   - the themes directory read again for a theme the TUI did not know.
//   - the radio stations after a gofi radio command changed them.
//   - gofi's own playlists after a gofi playlist command changed them.
//   - the favorites and the plays after a command or a play changed them.
//   - the scans and the watch of the music folders.
//   - a source a gofi source command put in search or took out, which the Sources view shows.
//   - the listings of a source that changed, which are listed again while the source is active.
//   - the registry's listing of the sources, after which each server whose status no call has told
//     yet is checked.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the change starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) liveMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.LocalSearchMsg:
		m.sources.FollowLocalSearch(&msg)

		return nil, true
	case live.SettingsMsg:
		read := m.themes.SettingsChanged(msg.Pick)

		// The Sources view, while it is the open tab, reads its details again, since they show the
		// music folders.
		if m.panel.Tabs().Current() == panelview.TabSources {
			return tea.Batch(read, m.panel.SourcesView().Reread()), true
		}

		return read, true
	case live.QuitsMsg:
		m.quit.SetQuits(msg.Quits)

		return nil, true

	case ask.ListedMsg:
		return m.takeListing(&msg), true
	case live.SearchMsg:
		found := panelview.SourceSearchMsg{Err: nil, Key: msg.Key, On: msg.On}

		return m.panel.Tabs().Msg(panelview.TabSources, found), true
	case live.ListingsMsg:
		return m.panel.RelistChanged(msg.Key), true
	case themes.ReadMsg:
		m.themes.LandThemes(&msg)

		return nil, true
	default:
		return nil, m.sources.LandLibrary(msg, m.panel.SourcesView(), m.log)
	}
}

// notify has the terminal show a notification while it has no focus. A terminal without
// notifications shows none.
//
// Parameters:
//   - notice: the notification.
//
// Returns:
//   - tea.Cmd: the command that shows it, or nil.
func (m *Model) notify(notice *live.NoticeMsg) tea.Cmd {
	if !m.motion.Blurred() {
		return nil
	}

	return tea.SendNotification(tea.Notification{
		Title: notice.Title, Body: notice.Body, ID: "", OnlyWhenUnfocused: true, Urgency: tea.UrgencyNormal, Icon: nil,
	})
}

// takeListing lists the sources as the registry lists them now, and checks each server whose status
// no call has told yet.
//
// Parameters:
//   - msg: the registry's listing.
//
// Returns:
//   - tea.Cmd: the listing of the active source and the checks, or nil.
func (m *Model) takeListing(msg *ask.ListedMsg) tea.Cmd {
	return tea.Batch(m.panel.TakeListing(msg), m.sources.Check(m.run))
}

// parts returns the TUI's parts in the order they are offered a message. Each reads the model's
// fields as it runs, so a view a part before it opened or closed is the one it sees.
//
// Returns:
//   - []part: the parts.
func (m *Model) parts() []part {
	return []part{
		m.motion.Msg, m.art.Update, m.mouse.Msg, m.flowMsg,
		func(msg tea.Msg) (tea.Cmd, bool) { return nil, m.helpMsg(msg) },
		func(msg tea.Msg) (tea.Cmd, bool) { return m.panel.Typed(msg, m.width, m.height) },
		m.panel.Cover().SearchMsg,
		m.panel.LandWarm,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.dialogs.Ask(msg, m.width, m.height) },
		m.panel.AddTo().Land,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.panel.Navigate(msg, m.width, m.height) },
		m.told,
		m.panel.Cover().SettingsMsg, m.panel.Tabs().PartsMsg, m.reported, m.liveMsg,
		func(msg tea.Msg) (tea.Cmd, bool) { return nil, m.sources.LandCheck(msg, m.log) },
	}
}

// reported takes the reports that no view shows:
//   - the scrobbling services' status.
//   - a notification for the terminal.
//   - the outcome of keeping a theme, whose failure is logged.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the report starts, or nil.
//   - bool: whether the message was such a report.
func (m *Model) reported(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case live.ScrobbleMsg:
		report := scrobble.Report(msg)

		return m.toasts.Scrobbled(m.reports, &report), true
	case live.NoticeMsg:
		return m.notify(&msg), true
	case themes.SettingsSavedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not keep the theme")
		}

		return nil, true
	default:
		return nil, false
	}
}

// told takes the views' asks that show no other place:
//   - a toast, whose failure the model logs.
//   - a failure to log.
//   - the asks of the menu of what plays that no key does, such as a stop of playback.
//   - text to copy. The model sends it to the terminal with OSC 52 and tells of it in a toast.
//   - a favorite to unmark.
//   - a change to gofi's own libraries or to where credentials go, which it tells every part of.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the ask starts, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) told(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.keys.Asked(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case ask.ToastMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Str("toast", msg.Title).Msg("view action failed")
		}

		return m.toasts.Report(&msg), true
	case ask.LogMsg:
		m.log.Warn().Err(msg.Err).Msg(msg.Msg)

		return nil, true
	case ask.CopyMsg:
		return tea.Batch(tea.SetClipboard(msg.Text), m.toasts.Push(ask.Info, ask.CopiedTitle, msg.Text)), true
	case panelview.UnfavorMsg:
		return m.panel.Favorites().Remove(msg.Favorites), true
	case ask.ChangedMsg:
		return m.panel.LibraryChanged(msg.Kind), true
	case ask.StoreChangedMsg:
		return m.panel.Tabs().PartsAll(msg), true
	default:
		return nil, false
	}
}

// resize takes the new window size.
//
// It keeps the album cursor in view and fits the search results, the Albums grid, and the Settings
// view to their panels. It asks for the albums, artists, and tracks the larger lists may now show.
//
// The first size starts loading the active source.
//
// A size whose layout has no main panel closes the menus, the help overlay, and the Now playing and
// Settings views, and puts back a theme preview. It also stops the search, which only the compact
// and full layouts draw.
//
// A change of font size makes a resize, so it asks the terminal its cell size again while the
// covers or the pointer's pixel reports use it. Bubble Tea asks by itself once the cover probe ended.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the question, or nil.
func (m *Model) resize(width, height int) tea.Cmd {
	m.width, m.height = width, height

	if !layout.Browses(layout.For(width, height)) {
		m.panel.CloseMenus()

		m.help.Open = false
		m.panel.Cover().CloseCovers()
		m.panel.Cover().LeaveSearch()
	}

	// A layout without the main panel gives the parts no room, which closes their menus.
	area := layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}
	if layout.Browses(layout.For(width, height)) {
		area = layout.MainPanel(width, height)
	}

	if m.art.Probed() || !m.art.UsesCellSize() && !m.mouse.UsesCellSize() {
		return m.panel.Tabs().ResizeParts(area)
	}

	return tea.Batch(m.panel.Tabs().ResizeParts(area), query.Terminal(query.CellSize))
}

// setState stores a snapshot and keeps the cursor in range.
//
// It logs each new playback error and shows it as a toast. Every part follows the snapshot, such as
// the Radio view. That view loads the stations again when a station's stream says something new
// about itself.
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

		// The failure of stations alone clears after its timer, so switching through stations that
		// would not play leaves no stack of errors. Any other failure stays until it is dismissed or
		// replaced.
		if _, alone := stations.Failed(st); alone {
			cmd = m.toasts.FailBrief(st.Err, ask.PlayTitle)
		} else {
			cmd = m.toasts.Fail(st.Err, ask.PlayTitle)
		}
	}

	*m.state = *st

	m.upNext.Clamp(len(m.state.UpNext()))

	return tea.Batch(cmd, m.panel.Tabs().PartsAll(panelview.PlaybackMsg{State: m.state}))
}
