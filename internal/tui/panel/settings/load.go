// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// unlinkedMsg delivers the outcome of unlinking a scrobbling service.
type unlinkedMsg struct {
	// err is the failure, or nil.
	err error
}

// ReadMsg delivers the settings the sections show, read as the view opens and after each change
// of the settings. The caller logs Err whether the view still shows or not.
type ReadMsg struct {
	// Err is why the settings could not be read, or nil.
	Err error
	// values are the settings, in registry order.
	values []settings.Value
}

// WrittenMsg delivers the outcome of a change a section made. The caller logs Err whether the
// view still shows or not.
type WrittenMsg struct {
	// Err is the failed write, or nil.
	Err error
	// key is the setting.
	key string
	// value is the setting as it was stored.
	value settings.Value
}

// LinksMsg delivers how the scrobbling services are linked. The caller logs Err whether the view
// still shows or not.
type LinksMsg struct {
	// Err is why the links could not be read, or nil.
	Err error
	// statuses are ListenBrainz, Last.fm and the music servers.
	statuses []scrobble.Status
}

// DesktopMsg delivers the doctor's check of the desktop.
type DesktopMsg struct {
	// check is the outcome.
	check doctor.Check
}

// ExportedMsg reports the export of the theme under the cursor, which the caller reports in a
// toast whether the view still shows or not.
type ExportedMsg struct {
	// Err is why the theme was not written, or nil.
	Err error
	// Name is the theme's name.
	Name string
	// Path is where the theme went.
	Path string
}

// Export writes the theme under the cursor as gofi TOML, outside the update loop, unless the view
// has nothing to write themes with.
//
// Returns:
//   - tea.Cmd: the export, which delivers an [ExportedMsg], or nil when the list is empty or the
//     view has nothing to write themes with.
func (s *State) Export() tea.Cmd {
	exporter := s.deps.Exporter
	if exporter == nil {
		return nil
	}

	th, ok := s.Current()
	if !ok {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		path, err := exporter.ExportTheme(ctx, th)

		return ExportedMsg{Err: err, Name: th.Name, Path: path}
	})
}

// Update takes in the outcome of one of the view's calls: the settings it read, the outcome of a
// change, how the scrobbling services are linked, and the desktop check. It also takes text
// pasted while a text setting is edited in its field, and each playback snapshot, whose audio
// output the Output row names once an output reports one. A failed read keeps
// what the view shows. A failed change reads the settings again, so the view shows what they
// hold.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the write of a change that waited, the read after a failed change, or nil.
//   - bool: whether the message was the view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		return nil, s.paste(msg.Content)
	case panel.PlaybackMsg:
		if msg.State.Output.SampleRate > 0 {
			s.setOutput(msg.State.Output)
		}

		return nil, true
	default:
		return s.land(msg)
	}
}

// land takes in the outcome of one of the view's calls, as Update describes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read a failed change starts, or nil.
//   - bool: whether the message was such an outcome.
func (s *State) land(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ReadMsg:
		s.landValues(&msg)

		return nil, true
	case WrittenMsg:
		return s.landWritten(&msg), true
	case LinksMsg:
		if msg.Err == nil {
			s.links = msg.statuses
		}

		return nil, true
	case unlinkedMsg:
		if msg.err != nil {
			failed := panel.LogMsg{Err: msg.err, Msg: "could not unlink the scrobbling service"}

			return tea.Batch(panel.Ask(failed), s.LoadLinks()), true
		}

		return s.LoadLinks(), true
	case DesktopMsg:
		s.desktop.check, s.desktop.done = msg.check, true

		return nil, true
	case TerminalsMsg:
		s.terminals.preferred, s.terminals.found = msg.preferred, msg.found

		return nil, true
	default:
		return nil, false
	}
}
