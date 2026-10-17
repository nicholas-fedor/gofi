// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// settingReader reads one setting, as [settings.Settings] does.
type settingReader interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (settings.Value, error)
}

// interfaceSettings are the ui settings the model starts with.
type interfaceSettings struct {
	// theme is the ui.theme value.
	theme string
	// appearance is the ui.appearance value.
	appearance string
	// coverArt is the ui.cover_art value.
	coverArt string
	// mouse is the ui.mouse value.
	mouse bool
}

// settingsChangedMsg reports that the settings changed, such as through gofi config set, which
// the running gofi writes itself.
type settingsChangedMsg struct {
	// pick is the theme and appearance the settings hold now.
	pick themePick
}

// coverArtMsg reports the ui.cover_art setting after a change of the settings, such as through
// the Settings view or gofi config set.
type coverArtMsg struct {
	// mode is the ui.cover_art value.
	mode string
}

// coverArtKey is the setting of how covers draw.
const coverArtKey = "ui.cover_art"

// The settings are what the TUI follows.
var _ settingReader = (*settings.Settings)(nil)

// forwardSettings hands the program a settingsChangedMsg, a localSearchMsg and a coverArtMsg
// after each change of the settings, until changes closes as its context ends. Changes made
// while the program is busy collapse into one, and each message carries the settings as they are
// when it is sent, so the TUI only ever sees the latest. A failed read is logged and sends
// nothing, the other reads still send their messages, and the next change reads again. The TUI writes no settings in
// answer: it follows them, as it follows the playback state.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//   - changes: the change signal, such as [settings.Settings.Changes] gives it, taken before the
//     model read the settings so that no change goes unseen.
//   - send: hands a message to the program, such as [tea.Program.Send].
//   - log: receives the failed reads.
func forwardSettings(
	ctx context.Context, cfg settingReader, changes <-chan struct{}, send func(tea.Msg), log *zerolog.Logger,
) {
	for range changes {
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

		mode, err := cfg.Get(ctx, coverArtKey)
		if err != nil {
			log.Warn().Err(err).Msg("could not read how covers draw")
		} else {
			send(coverArtMsg{mode: mode.Text})
		}
	}
}

// readPick reads the theme and appearance the settings hold.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - themePick: the ui.theme and ui.appearance values.
//   - error: the read failure.
func readPick(ctx context.Context, cfg settingReader) (themePick, error) {
	name, err := cfg.Get(ctx, themeSetting)
	if err != nil {
		return themePick{name: "", mode: ""}, fmt.Errorf("read %s: %w", themeSetting, err)
	}

	mode, err := cfg.Get(ctx, appearanceSetting)
	if err != nil {
		return themePick{name: "", mode: ""}, fmt.Errorf("read %s: %w", appearanceSetting, err)
	}

	return themePick{name: name.Text, mode: mode.Text}, nil
}

// liveMsg handles what changes while the TUI runs without the TUI asking for it: the settings
// after a change, the themes directory read again for a theme the TUI did not know, the radio
// stations after a gofi radio command changed them, gofi's own playlists after a gofi playlist
// command changed them, the favorites and the plays after a command or a play changed them, and
// the scans and the watch of the music folders.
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
	case themesReadMsg:
		m.landThemes(&msg)

		return nil, true
	case stationsChangedMsg:
		return m.view.radio.reload(), true
	case playlistsChangedMsg, historyChangedMsg:
		return m.playlistsChanged(), true
	case favoritesChangedMsg:
		return m.favoritesChanged(), true
	default:
		return nil, m.landLibrary(msg)
	}
}

// settingsChanged takes in the settings after a change. A theme or appearance other than the
// one the screen shows repaints the whole TUI at once. A theme the TUI does not know, such as one
// gofi theme import kept while the TUI runs, reads the themes directory again first, and the pick
// is taken in once the themes are read. While the Settings view or the first run previews a
// theme, the new pick becomes the one it puts back, so the preview stays until the view closes.
// The Settings view, while it shows, reads the settings its sections show again, and the Sources
// view, while it is the open tab, reads its details again, since they show the music folders.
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

	if m.knowsTheme(msg.pick.name) || m.opts.ThemeFiles == nil {
		m.takePick(msg.pick)
	} else {
		read = m.readThemes(msg.pick)
	}

	if m.view.settings != nil {
		read = tea.Batch(read, m.view.settings.load())
	}

	if m.view.tab == tabSources {
		return tea.Batch(read, m.view.sources.open())
	}

	return read
}

// takePick takes in the pick the settings hold: the Settings view or the first run, while it
// shows, puts it back when it closes, and otherwise a pick other than the one the screen shows
// repaints the whole TUI.
//
// Parameters:
//   - pick: the theme and appearance the settings hold.
func (m *Model) takePick(pick themePick) {
	switch {
	case m.view.settings != nil:
		m.view.settings.stored(pick)
	case m.view.welcome != nil:
		m.view.welcome.stored(pick)
	case pick != themePick{name: m.opts.Theme, mode: m.opts.Appearance}:
		m.applyTheme(pick.name, pick.mode)
	default:
		// The screen shows the pick already.
	}
}

// stored takes the pick the settings hold after a change made elsewhere, such as through gofi
// config set, as the one the view puts back when it closes without keeping another.
//
// Parameters:
//   - pick: the pick the settings hold.
func (s *settingsState) stored(pick themePick) {
	s.kept = pick
}

// stored takes the pick the settings hold after a change made elsewhere, such as through gofi
// config set, as the one Skip puts back.
//
// Parameters:
//   - pick: the pick the settings hold.
func (w *welcomeState) stored(pick themePick) {
	w.kept = pick
}

// readInterface reads the ui settings the model starts with.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - interfaceSettings: the settings.
//   - error: the first read that failed.
func readInterface(ctx context.Context, cfg *settings.Settings) (interfaceSettings, error) {
	none := interfaceSettings{theme: "", appearance: "", coverArt: "", mouse: false}

	name, err := cfg.Get(ctx, themeSetting)
	if err != nil {
		return none, fmt.Errorf("read theme: %w", err)
	}

	appearance, err := cfg.Get(ctx, appearanceSetting)
	if err != nil {
		return none, fmt.Errorf("read appearance: %w", err)
	}

	mouse, err := cfg.Bool(ctx, mouseKey)
	if err != nil {
		return none, fmt.Errorf("read mouse: %w", err)
	}

	coverArt, err := cfg.Get(ctx, coverArtKey)
	if err != nil {
		return none, fmt.Errorf("read cover art: %w", err)
	}

	return interfaceSettings{theme: name.Text, appearance: appearance.Text, coverArt: coverArt.Text, mouse: mouse}, nil
}

// reopenTab lists the active source again in the open Artists or Tracks view, after a source
// switch or a refresh started a new generation. Their listings follow the generation, so the
// view starts over from the top. The other views list no source of their own.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the open view, or nil.
func (m *Model) reopenTab() tea.Cmd {
	switch m.view.tab {
	case tabArtists:
		return m.view.artists.open()
	case tabTracks:
		return m.view.tracks.open()
	case tabAlbums, tabPlaylists, tabQueue, tabRadio, tabSources:
		return nil
	default:
		return nil
	}
}
