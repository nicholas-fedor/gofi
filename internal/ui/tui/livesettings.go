// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// settingsChangedMsg reports that the settings changed, such as through gofi config set, which
// the running gofi writes itself.
type settingsChangedMsg struct {
	// pick is the theme and appearance the settings hold now.
	pick theme.Pick
}

// closeActionMsg reports the ui.q setting after a change of the settings, such as through the
// Settings view or gofi config set.
type closeActionMsg struct {
	// quits reports whether q quits gofi serve rather than closing the TUI.
	quits bool
}

// coverArtMsg reports the ui.cover_art setting after a change of the settings, such as through
// the Settings view or gofi config set.
type coverArtMsg struct {
	// mode is the ui.cover_art value.
	mode string
}

// forwardSettings hands the program a settingsChangedMsg, a localSearchMsg, a coverArtMsg and a
// closeActionMsg after each change of the settings. It stops once ctx ends, or once changes closes
// as its own context ends. Changes made while the program is busy collapse into one. Each message
// carries the settings as they are when it is sent, so the TUI only ever sees the latest. A failed
// read is logged and sends nothing, while the other reads still send their messages. The next
// change reads again. The TUI writes no settings in answer: it follows them, as it follows the
// playback state.
//
// Parameters:
//   - ctx: bounds the forwarding and the reads.
//   - cfg: the settings.
//   - changes: the change signal, such as [settings.Settings.Changes] gives it, taken before the
//     model read the settings so that no change goes unseen.
//   - send: hands a message to the program, such as [tea.Program.Send].
//   - log: receives the failed reads.
func forwardSettings(
	ctx context.Context, cfg settings.Reader, changes <-chan struct{}, send func(tea.Msg), log *zerolog.Logger,
) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok {
				return
			}
		}

		pick, err := readPick(ctx, cfg)
		if err != nil {
			log.Warn().Err(err).Msg("could not read the theme settings")
		} else {
			send(settingsChangedMsg{pick: pick})
		}

		on, err := readLocalSearch(ctx, cfg)
		if err != nil {
			log.Warn().Err(err).Msg("could not read whether search asks the music folders")
		} else {
			send(localSearchMsg{on: on})
		}

		mode, err := settings.Get(ctx, cfg, settings.CoverArt)
		if err != nil {
			log.Warn().Err(err).Msg("could not read how covers draw")
		} else {
			send(coverArtMsg{mode: mode})
		}

		quits, err := closeAction(ctx, cfg)
		if err != nil {
			log.Warn().Err(err).Msg("could not read what q does")
		} else {
			send(closeActionMsg{quits: quits})
		}
	}
}

// closeAction reads whether ui.q makes q quit gofi serve.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: whether q quits gofi serve.
//   - error: the read failure.
func closeAction(ctx context.Context, cfg settings.Reader) (bool, error) {
	action, err := settings.Get(ctx, cfg, settings.QAction)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", settings.QAction.Name(), err)
	}

	return action == closeQuits, nil
}

// readPick reads the theme and appearance the settings hold.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - theme.Pick: the ui.theme and ui.appearance values.
//   - error: the read failure.
func readPick(ctx context.Context, cfg settings.Reader) (theme.Pick, error) {
	name, err := settings.Get(ctx, cfg, settings.Theme)
	if err != nil {
		return theme.Pick{Name: "", Mode: ""}, fmt.Errorf("read %s: %w", settings.Theme.Name(), err)
	}

	mode, err := settings.Get(ctx, cfg, settings.Appearance)
	if err != nil {
		return theme.Pick{Name: "", Mode: ""}, fmt.Errorf("read %s: %w", settings.Appearance.Name(), err)
	}

	return theme.Pick{Name: name, Mode: mode}, nil
}

// liveMsg handles what changes while the TUI runs without the TUI asking for it:
//   - the settings after a change.
//   - the themes directory read again for a theme the TUI did not know.
//   - the radio stations after a gofi radio command changed them.
//   - gofi's own playlists after a gofi playlist command changed them.
//   - the favorites and the plays after a command or a play changed them.
//   - the scans and the watch of the music folders.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the change starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) liveMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case localSearchMsg:
		m.followLocalSearch(&msg)

		return nil, true
	case settingsChangedMsg:
		return m.settingsChanged(&msg), true
	case closeActionMsg:
		m.qQuits = msg.quits

		return nil, true
	case sourcesListedMsg:
		return m.takeListing(&msg), true
	case themesReadMsg:
		m.landThemes(&msg)

		return nil, true
	case stationsChangedMsg:
		return m.view.radio.Reload(), true
	case playlistsChangedMsg, historyChangedMsg:
		return m.view.lists.Changed(), true
	case favoritesChangedMsg:
		return m.favoritesChanged(), true
	default:
		return nil, m.landLibrary(msg)
	}
}

// settingsChanged takes in the settings after a change. A theme or appearance other than the one
// the screen shows repaints the whole TUI at once. A theme the TUI does not know, such as one gofi
// theme import kept while the TUI runs, reads the themes directory again first. The pick is taken
// in once the themes are read. While the Settings view or the first run previews a theme, the new
// pick becomes the one it puts back, so the preview stays until the view closes. The Settings view,
// while it shows, reads the settings its sections show again. The Sources view, while it is the
// open tab, reads its details again, since they show the music folders.
//
// Parameters:
//   - msg: the settings after the change.
//
// Returns:
//   - tea.Cmd: the read of the themes directory, of the Settings view's settings and of the
//     Sources view's details, or nil.
func (m *Model) settingsChanged(msg *settingsChangedMsg) tea.Cmd {
	m.held = msg.pick

	var read tea.Cmd

	if m.knowsTheme(msg.pick.Name) || m.opts.ThemeFiles == nil {
		m.takePick(msg.pick)
	} else {
		read = m.readThemes(msg.pick)
	}

	if m.view.settings != nil {
		read = tea.Batch(read, m.view.settings.Load())
	}

	if m.view.tab == tabSources {
		return tea.Batch(read, m.view.sources.Open())
	}

	return read
}

// takePick takes in the pick the settings hold. While the Settings view or the first run shows, it
// puts the pick back when it closes. Otherwise a pick other than the one the screen shows repaints
// the whole TUI.
//
// Parameters:
//   - pick: the theme and appearance the settings hold.
func (m *Model) takePick(pick theme.Pick) {
	switch {
	case m.view.settings != nil:
		m.view.settings.Stored(pick)
	case m.view.welcome != nil:
		m.view.welcome.Stored(pick)
	case pick != theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}:
		m.applyTheme(pick.Name, pick.Mode)
	default:
		// The screen shows the pick already.
	}
}

// reopenTab lists the active source again in the open Artists view, or opens the open tab's part
// again when it lists the active source, as the Tracks view does, after a source switch or a
// refresh started a new generation. Their listings follow the generation, so the view starts over
// from the top. The other views list no source of their own.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the open view, or nil.
func (m *Model) reopenTab() tea.Cmd {
	spec := m.view.spec(m.view.tab)

	switch {
	case spec.part != nil && spec.browses:
		return spec.part.Open()
	case spec.reopen != nil:
		return spec.reopen(m)
	default:
		return nil
	}
}
