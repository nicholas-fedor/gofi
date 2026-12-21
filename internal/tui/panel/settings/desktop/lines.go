// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Copy of the Desktop section, from its boards.
const (
	// trackChangesCopy labels the desktop notifications.
	trackChangesCopy = "Track changes"
	// trackChangesHintCopy follows the desktop notifications.
	trackChangesHintCopy = "A desktop notification shows when the track changes."
	// trayCopy labels the tray icon.
	trayCopy = "Tray icon"
	// trayHintCopy follows the tray icon.
	trayHintCopy = "An icon in the system tray with the player’s controls."
	// autostartCopy labels the start at login.
	autostartCopy = "Start at login"
	// autostartHintCopy follows the start at login.
	autostartHintCopy = "gofi starts in the background when you log in."
	// closeWithQCopy labels what q does.
	closeWithQCopy = "Close with q"
	// closeWithQHintCopy follows what q does.
	closeWithQHintCopy = "Q always quits gofi."
	// keepPlayingCopy is the pill of q closing the TUI while gofi keeps playing.
	keepPlayingCopy = "Keep playing"
	// quitGofiCopy is the pill of q quitting gofi.
	quitGofiCopy = "Quit gofi"
	// resumeCopy labels whether the TUI opens as it was left.
	resumeCopy = "Reopen where you left off"
	// resumeHintCopy follows whether the TUI opens as it was left.
	resumeHintCopy = "The TUI opens as you left it."
	// terminalCopy labels the terminal.
	terminalCopy = "Terminal"
	// terminalHintCopy follows the terminal.
	terminalHintCopy = "Opens gofi from the tray icon and the widget."
	// statusCopy labels the desktop check.
	statusCopy = "Status"
	// desktopHintCopy follows the desktop check.
	desktopHintCopy = "As gofi doctor reports it."
	// noDesktopCopy fills the Desktop section on a system with none of its features.
	noDesktopCopy = "No desktop settings on this system."
)

// Lines returns the lines of the Desktop section, each of which shows where the system supports it.
//
// The desktop notifications, the tray icon, and the start at login need the integrations. What q
// does and whether the TUI reopens as it was left need a system that can open the TUI of gofi
// serve.
//
// The terminal and the desktop as gofi doctor reports it come last, and they need the integrations
// too. A system with none of them reads so.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, "", nil)
	can := s.deps.Platform
	values := s.host.Values()

	if can.Integrations {
		rows.Toggle(trackChangesCopy, trackChangesHintCopy, settings.NotificationsKey, values)
		rows.Toggle(trayCopy, trayHintCopy, settings.TrayKey, values)
		rows.Toggle(autostartCopy, autostartHintCopy, settings.AutostartKey, values)
	}

	if can.Attach {
		quit := pane.ChoiceAct(settings.QActionKey, values[settings.QActionKey].Def.Choices...)
		rows.Add(closeWithQCopy, closeWithQHintCopy,
			pane.PillsValue(quit.Chosen(values), keepPlayingCopy, quitGofiCopy), quit)
		rows.Toggle(resumeCopy, resumeHintCopy, settings.ResumeKey, values)
	}

	if can.Integrations {
		rows.Add(terminalCopy, terminalHintCopy, s.pickerValue(), pane.MenuAct(settings.TerminalKey, s.terminalMenu))
		rows.Group()
		rows.Add(statusCopy, desktopHintCopy, s.desktopValue(), nil)
	}

	if !can.Integrations && !can.Attach {
		rows.Hint(noDesktopCopy)
	}

	return rows.Lines()
}

// Show reads what the section shows as it shows, where the system has the integrations.
//
// The first time, it runs the desktop check and reads the terminals the Terminal picker offers.
//
// Returns:
//   - tea.Cmd: the reads, or nil when they ran already or the system has no integrations.
func (s *State) Show() tea.Cmd {
	if !s.deps.Platform.Integrations {
		return nil
	}

	return tea.Batch(s.checkDesktop(), s.loadTerminals())
}

// checkDesktop runs the doctor's check of the desktop outside the update loop, the first time the
// Desktop section shows.
//
// Returns:
//   - tea.Cmd: the check, which delivers a [CheckMsg], or nil when it ran already or the view has
//     nothing to check with.
func (s *State) checkDesktop() tea.Cmd {
	probe := s.deps.Probe
	if probe == nil || s.check.asked {
		return nil
	}

	s.check.asked = true

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return CheckMsg{check: doctor.CheckDesktop(ctx, probe)}
	})
}

// desktopValue returns how the Status row shows the doctor's check.
//
// What passed shows after a ✓, what works with limits after a ▲, and a failure after a ×. While the
// check runs, the row says checking.
//
// Returns:
//   - pane.Value: the value, or no value when the view has nothing to check with.
func (s *State) desktopValue() pane.Value {
	check := &s.check.check

	switch {
	case !s.check.asked:
		return pane.NoValue()
	case !s.check.done:
		return pane.TextValue(style.GlyphLoading, theme.Accent, sourcecard.CheckingCopy, theme.TextMuted)
	case check.Err != nil:
		return pane.TextValue(style.GlyphFailed, theme.Error, check.Err.Error(), theme.TextMuted)
	case check.Warn != "":
		return pane.TextValue(style.GlyphSignIn, theme.Warning, check.Warn, theme.TextMuted)
	default:
		return pane.TextValue(style.GlyphDone, theme.Success, check.Detail, theme.TextMuted)
	}
}
