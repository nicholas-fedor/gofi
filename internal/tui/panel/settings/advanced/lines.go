// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package advanced

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// State is the Advanced section, which shows gofi's directories and its log level.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// host is the Settings view, which holds the settings and writes their changes.
	host pane.Host
	// logLevel is the level gofi logs at, such as info.
	logLevel string
	// dirs are gofi's directories.
	dirs dirs.Dirs
}

// Copy of the Advanced section, from its board.
const (
	// coverArtCopy labels how covers draw.
	coverArtCopy = "Cover art"
	// coverArtHintCopy follows how covers draw.
	coverArtHintCopy = "Auto uses kitty graphics or sixel where the terminal has them."
	// mouseCopy labels the mouse setting.
	mouseCopy = "Mouse"
	// mouseHintCopy follows the mouse setting.
	mouseHintCopy = "Off leaves the mouse to the terminal. " + pane.RestartCopy
	// motionCopy labels whether the TUI animates.
	motionCopy = "Motion"
	// motionHintCopy follows whether the TUI animates.
	motionHintCopy = "Off shows every change at once, without animation."
	// secretsCopy labels where credentials are kept.
	secretsCopy = "Secrets"
	// secretsHintCopy follows where credentials are kept.
	secretsHintCopy = "Set with gofi auth init or the keyring dialog. " + pane.RestartCopy
	// welcomeAgainCopy is the button that shows the first run again.
	welcomeAgainCopy = "Show the welcome again"
	// welcomeHintCopy follows the first run.
	welcomeHintCopy = "Music folders, servers and the theme."
	// logLevelCopy labels the log level.
	logLevelCopy = "Log level"
	// logLevelHintCopy follows the log level.
	logLevelHintCopy = "Set at start with --log-level, --debug or GOFI_LOG_LEVEL."
)

// New returns the Advanced section.
//
// Parameters:
//   - host: the Settings view, which holds the settings and writes their changes.
//   - directories: gofi's directories.
//   - logLevel: the level gofi logs at, such as info.
//
// Returns:
//   - *State: the section.
func New(host pane.Host, directories dirs.Dirs, logLevel string) *State {
	return &State{host: host, logLevel: logLevel, dirs: directories}
}

// Lines returns the lines of the Advanced section.
//
// They show the mouse, how covers draw, whether the TUI animates, and where credentials are kept.
// The button that shows the first run again follows and then gofi's directories and the log level.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, "", nil)
	values := s.host.Values()

	rows.Toggle(mouseCopy, mouseHintCopy, settings.MouseKey, values)

	covers := pane.ChoiceAct(settings.CoverArtKey, values[settings.CoverArtKey].Def.Choices...)
	rows.Add(coverArtCopy, coverArtHintCopy,
		pane.PillsValue(covers.Chosen(values), "Auto", "Kitty", "Sixel", "Blocks"), covers)
	rows.Toggle(motionCopy, motionHintCopy, settings.MotionKey, values)
	rows.Add(secretsCopy, secretsHintCopy,
		pane.TextValue("", theme.Text, sourcecard.BackendName(values.Text(settings.SecretsBackendKey)),
			theme.TextMuted), nil)
	rows.Add(caption.FirstRunLabel, welcomeHintCopy, pane.ButtonsValue(welcomeAgainCopy),
		pane.PressAct(func(int) tea.Cmd {
			return tea.Batch(s.host.Write(settings.FirstRunKey, settings.TextTrue), ask.Ask(ask.WelcomeMsg{}))
		}))
	rows.Group()

	for _, dir := range []struct{ label, path string }{
		{"Data", s.dirs.Data},
		{"Config", s.dirs.Config},
		{"Cache", s.dirs.Cache},
		{"State", s.dirs.State},
	} {
		rows.Path(dir.label, format.HomePath(dir.path))
	}

	rows.Blank()
	rows.Path(logLevelCopy, s.logLevel)
	rows.Hint(logLevelHintCopy)

	return rows.Lines()
}
