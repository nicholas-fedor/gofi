// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// forwardSettings hands the program a [SettingsMsg], an [ask.LocalSearchMsg], an
// [artwork.ModeMsg], a [motion.SettingMsg] and a [QuitsMsg] after each change of the settings. It
// stops once ctx ends, or once changes closes as its own context ends. Changes made while the
// program is busy are forwarded as one. Each message gives the settings as they are when it is
// sent, which is always their latest state. A failed read is logged and sends nothing, while the
// other reads still send their messages. The next change reads again. The TUI writes no settings
// in answer: it follows them, as it follows the playback state.
//
// Parameters:
//   - ctx: bounds the forwarding and the reads.
//   - cfg: the settings.
//   - changes: the change signal, such as [settings.Settings.Changes] gives it.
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

		sendSettings(ctx, cfg, send, log)
	}
}

// sendSettings reads the settings the TUI follows and hands the program a message for each. A
// failed read is logged and sends nothing.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//   - send: hands a message to the program.
//   - log: receives the failed reads.
func sendSettings(ctx context.Context, cfg settings.Reader, send func(tea.Msg), log *zerolog.Logger) {
	pick, err := readPick(ctx, cfg)
	if err != nil {
		log.Warn().Err(err).Msg("could not read the theme settings")
	} else {
		send(SettingsMsg{Pick: pick})
	}

	on, err := settings.LocalSearch(ctx, cfg)
	if err != nil {
		log.Warn().Err(err).Msg("could not read whether search asks the music folders")
	} else {
		send(ask.LocalSearchMsg{On: on})
	}

	mode, err := settings.Get(ctx, cfg, settings.CoverArt)
	if err != nil {
		log.Warn().Err(err).Msg("could not read how covers draw")
	} else {
		send(artwork.ModeMsg{Mode: mode})
	}

	animates, err := settings.Get(ctx, cfg, settings.Motion)
	if err != nil {
		log.Warn().Err(err).Msg("could not read whether the TUI animates")
	} else {
		send(motion.SettingMsg{On: animates})
	}

	quits, err := settings.QuitsServe(ctx, cfg)
	if err != nil {
		log.Warn().Err(err).Msg("could not read what q does")
	} else {
		send(QuitsMsg{Quits: quits})
	}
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
