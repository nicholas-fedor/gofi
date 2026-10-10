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

// settingsChangedMsg reports that the settings changed, such as through gofi config set, which
// the running gofi writes itself.
type settingsChangedMsg struct {
	// pick is the theme and appearance the settings hold now.
	pick themePick
}

// The settings are what the TUI follows.
var _ settingReader = (*settings.Settings)(nil)

// forwardSettings hands the program a settingsChangedMsg after each change of the settings,
// until changes closes as its context ends. Changes made while the program is busy collapse into
// one, and each message carries the settings as they are when it is sent, so the TUI only ever
// sees the latest. A failed read is logged, and the next change reads again. The TUI writes no
// settings in answer: it follows them, as it follows the playback state.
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

			continue
		}

		send(settingsChangedMsg{pick: pick})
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

// settingsMsg handles the settings after a change.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the change starts, or nil.
//   - bool: whether the message was a settingsChangedMsg.
func (m *Model) settingsMsg(msg tea.Msg) (tea.Cmd, bool) {
	changed, ok := msg.(settingsChangedMsg)
	if !ok {
		return nil, false
	}

	return m.settingsChanged(&changed), true
}

// settingsChanged takes in the settings after a change. A theme or appearance other than the
// one the screen shows repaints the whole TUI at once. While the Settings view or the first run
// previews a theme, the new pick becomes the one it puts back, so the preview stays until the
// view closes. The Sources view, while it is the open tab, reads its details again, since they
// show the music folders.
//
// Parameters:
//   - msg: the settings after the change.
//
// Returns:
//   - tea.Cmd: the read of the Sources view's details, or nil.
func (m *Model) settingsChanged(msg *settingsChangedMsg) tea.Cmd {
	switch {
	case m.view.settings != nil:
		m.view.settings.stored(msg.pick)
	case m.view.welcome != nil:
		m.view.welcome.stored(msg.pick)
	case msg.pick != themePick{name: m.opts.Theme, mode: m.opts.Appearance}:
		m.applyTheme(msg.pick.name, msg.pick.mode)
	default:
		// The screen shows the pick already.
	}

	if m.view.tab == tabSources {
		return m.view.sources.open()
	}

	return nil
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
