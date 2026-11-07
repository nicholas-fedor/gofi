// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/listenbrainz"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// scrobbleUnlinkedMsg delivers the outcome of unlinking a scrobbling service.
type scrobbleUnlinkedMsg struct {
	// err is the failure, or nil.
	err error
}

// scrobbleLinkMsg asks for the dialog that links a scrobbling service, once the secrets store is
// open.
type scrobbleLinkMsg struct {
	// service is [scrobble.ListenBrainz] or [scrobble.Lastfm].
	service string
}

// scrobbleUnlinkMsg asks for the dialog that asks before a scrobbling service is unlinked, once the
// secrets store is open.
type scrobbleUnlinkMsg struct {
	// service is [scrobble.ListenBrainz] or [scrobble.Lastfm].
	service string
}

// Copy of the dialog that asks before a scrobbling service is unlinked.
const (
	// unlinkTitleCopy starts the dialog's title, before the service's name.
	unlinkTitleCopy = "Unlink "
	// dropsCopy starts the line that counts the queued plays the unlink drops.
	dropsCopy = "Drops "
	// queuedPlayCopy follows a count of one queued play.
	queuedPlayCopy = " queued play"
	// queuedPlaysCopy follows a count of queued plays.
	queuedPlaysCopy = " queued plays"
	// nothingQueuedCopy says no play waits for the service.
	nothingQueuedCopy = "No plays are queued for it"
)

// scrobbleChanged returns the command that tells the Settings view a service was linked or
// unlinked.
//
// Returns:
//   - tea.Cmd: the command, which delivers a scrobbleChangedMsg.
func scrobbleChanged() tea.Cmd {
	return func() tea.Msg { return scrobbleChangedMsg{} }
}

// scrobbleAsk opens the flow of a scrobbling service the Settings view asks for: the one that
// links it, or the one that asks before it is unlinked. Each opens once the secrets store is open,
// which delivers the ask that opens it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the ask of the secrets gate, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) scrobbleAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case settingsview.ActionMsg:
		switch msg.Act {
		case settingsview.ActionLink:
			return tuiview.Ask(tuiview.SecretsMsg{Then: scrobbleLinkMsg{service: msg.Arg}, Err: nil}), true
		case settingsview.ActionUnlink:
			return tuiview.Ask(tuiview.SecretsMsg{Then: scrobbleUnlinkMsg{service: msg.Arg}, Err: nil}), true
		default:
			return nil, false
		}
	case scrobbleLinkMsg:
		m.openScrobbleLink(msg.service)

		return nil, true
	case scrobbleUnlinkMsg:
		m.openScrobbleUnlink(msg.service)

		return nil, true
	default:
		return nil, false
	}
}

// openScrobbleLink opens the link dialog of a scrobbling service, unless the model has nothing
// to link with.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
func (m *Model) openScrobbleLink(service string) {
	linker := m.opts.Hooks.Scrobble
	if linker == nil {
		return
	}

	switch service {
	case scrobble.ListenBrainz:
		m.openDialog(listenbrainzdialog.New(listenbrainzdialog.Deps{Linker: linker, Run: m.run}))
	case scrobble.Lastfm:
		m.openDialog(lastfmdialog.New(lastfmdialog.Deps{Parent: m.ctx, Linker: linker, Run: m.run}))
	default:
		// No other service links.
	}
}

// openScrobbleUnlink opens the dialog that asks before a scrobbling service is unlinked. The dialog
// warns of the queued plays the unlink drops. Nothing opens when the model has nothing to unlink
// with.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
func (m *Model) openScrobbleUnlink(service string) {
	linker, state := m.opts.Hooks.Scrobble, m.view.settings
	if linker == nil || state == nil {
		return
	}

	status := state.Link(service)
	user, queued := status.User, status.Queued

	drops := nothingQueuedCopy

	switch {
	case queued == 1:
		drops = dropsCopy + "1" + queuedPlayCopy
	case queued > 1:
		drops = dropsCopy + format.Thousands(queued) + queuedPlaysCopy
	default:
		// No play waits.
	}

	lines := []confirmdialog.Line{{Text: drops, Tone: theme.TextDim}}
	if user != "" {
		lines = append([]confirmdialog.Line{{Text: settingsview.LinkedAsCopy + user, Tone: theme.TextMuted}}, lines...)
	}

	run := m.run

	unlink := func() tea.Cmd {
		return run(func(ctx context.Context) tea.Msg {
			return scrobbleUnlinkedMsg{err: linker.UnlinkScrobble(ctx, service)}
		})
	}

	m.openDialog(confirmdialog.New(unlinkTitleCopy+scrobbleName(service), settingsview.UnlinkCopy, lines, unlink))
}
