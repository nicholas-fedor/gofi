// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobbling

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Settings and copy of the Scrobbling section, from its board.
const (
	// listenBrainzHintCopy follows ListenBrainz's link.
	listenBrainzHintCopy = "Takes your ListenBrainz user token."
	// lastfmHintCopy follows Last.fm's link.
	lastfmHintCopy = "Takes your own Last.fm API account."
	// sendPlaysCopy labels whether plays go to a service.
	sendPlaysCopy = "Send plays"
	// serversCopy labels whether the music servers hear of their plays.
	serversCopy = "Music servers"
	// serversHintCopy follows whether the music servers hear of their plays.
	serversHintCopy = "Each server hears of the plays of its own tracks."
	// clicksCopy labels whether radio-browser.info hears of the plays of its stations.
	clicksCopy = "radio-browser.info"
	// clicksHintCopy follows whether radio-browser.info hears of the plays of its stations.
	clicksHintCopy = "Counts plays of its stations, as the directory asks."
	// linkedAsCopy comes before the account of a linked service, here and in the dialog that
	// asks before it is unlinked.
	linkedAsCopy = linkedCopy + asCopy
	// linkedCopy says a service is linked to an account the view does not know yet.
	linkedCopy = "linked"
	// signInAgainCopy says a service refused the sign-in and the user must sign in again.
	signInAgainCopy = "sign in again"
	// asCopy comes between how a link stands and its account.
	asCopy = " as "
	// queuedCopy follows the count of a service's queued plays.
	queuedCopy = " queued"
	// linkButtonCopy is the button that links a service.
	linkButtonCopy = "Link…"
	// unlinkCopy is the button that unlinks a service, and the action of its confirm dialog.
	unlinkCopy = "Unlink"
	// unlinkTitleCopy starts the unlink question's title, before the service's name.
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

// LoadLinks reads how the scrobbling services are linked, outside the update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a [LinksMsg], or nil when the view has nothing to
//     read them with.
func (s *State) LoadLinks() tea.Cmd {
	reader := s.deps.Links
	if reader == nil {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		statuses, err := reader.ScrobbleStatuses(ctx)
		if err != nil {
			err = fmt.Errorf("read scrobble links: %w", err)
		}

		return LinksMsg{Err: err, statuses: statuses}
	})
}

// Lines returns the lines of the Scrobbling section.
//
// ListenBrainz and Last.fm come first, each with its link and whether plays go to it. Then come
// whether the music servers hear of their plays and whether radio-browser.info hears of the plays
// of the stations found in it. The next start of a station reads that last setting.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, "", nil)
	values := s.host.Values()

	for i, service := range []struct{ service, name, hint, send string }{
		{
			scrobble.ListenBrainz, s.deps.ServiceName(scrobble.ListenBrainz), listenBrainzHintCopy,
			settings.ListenBrainzKey,
		},
		{scrobble.Lastfm, s.deps.ServiceName(scrobble.Lastfm), lastfmHintCopy, settings.LastfmKey},
	} {
		if i > 0 {
			rows.Group()
		}

		rows.Add(service.name, service.hint, s.linkValue(service.service), pane.PressAct(func(int) tea.Cmd {
			if status := s.link(service.service); status.Linked && !status.Refused {
				return ask.Ask(ask.SecretsMsg{Then: s.unlinkQuestion(service.service), Err: nil})
			}

			return ask.Ask(ask.SecretsMsg{Then: ask.LinkScrobbleMsg{Service: service.service}, Err: nil})
		}))
		rows.Toggle(sendPlaysCopy, "", service.send, values)
	}

	rows.Group()
	rows.Toggle(serversCopy, serversHintCopy, settings.ScrobbleServersKey, values)
	rows.Group()
	rows.Toggle(clicksCopy, clicksHintCopy, settings.ReportClicksKey, values)

	return rows.Lines()
}

// link returns how a service is linked, as [scrobble.StatusOf] reads it from the links the view
// read and the scrobbler's latest report.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - scrobble.Status: whether the service is linked or refused the sign-in, its account, or ""
//     while it is not known, and how many plays wait for it.
func (s *State) link(service string) scrobble.Status {
	var reports []scrobble.ServiceReport

	if s.deps.Scrobble != nil {
		reports = s.deps.Scrobble.Report().Services
	}

	return scrobble.StatusOf(service, s.links, reports)
}

// unlinkQuestion returns the ask for the question before a scrobbling service is unlinked. The
// question shows the account and warns of the queued plays the unlink drops. Its yes unlinks the
// service outside the update loop.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//
// Returns:
//   - ask.ConfirmMsg: the ask.
func (s *State) unlinkQuestion(service string) ask.ConfirmMsg {
	status := s.link(service)

	drops := nothingQueuedCopy

	switch {
	case status.Queued == 1:
		drops = dropsCopy + "1" + queuedPlayCopy
	case status.Queued > 1:
		drops = dropsCopy + format.Thousands(status.Queued) + queuedPlaysCopy
	default:
		// The service has no queued play.
	}

	lines := []ask.ConfirmLine{{Text: drops, Tone: theme.TextDim}}
	if status.User != "" {
		lines = append([]ask.ConfirmLine{{Text: linkedAsCopy + status.User, Tone: theme.TextMuted}}, lines...)
	}

	return ask.ConfirmMsg{
		Yes: func() tea.Cmd { return s.unlink(service) }, Title: unlinkTitleCopy + s.deps.ServiceName(service),
		Button: unlinkCopy, Lines: lines,
	}
}

// unlink unlinks a scrobbling service outside the update loop.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - tea.Cmd: the unlink, which delivers an unlinkedMsg, or nil when the view has nothing to
//     unlink with.
func (s *State) unlink(service string) tea.Cmd {
	links := s.deps.Links
	if links == nil {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return unlinkedMsg{err: links.UnlinkScrobble(ctx, service)}
	})
}

// linkValue returns how a service's row shows its link.
//
// A linked service shows its account and the plays that wait for it, then Unlink. One that refused
// the sign-in asks to sign in again as its account, with the plays that wait, then Link…. A service
// that is not linked says so, then Link…. The plays come from the scrobbler's latest report while
// it has one. The account comes from the links the view read.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//
// Returns:
//   - pane.Value: the value.
func (s *State) linkValue(service string) pane.Value {
	status := s.link(service)

	switch {
	case !status.Linked:
		return pane.StatusValue("", theme.Text, sourcecard.NotLinkedCopy, linkButtonCopy)
	case status.Refused:
		text := account(signInAgainCopy, status.User) + queuedText(status.Queued)

		return pane.StatusValue(style.GlyphSignIn, theme.Warning, text, linkButtonCopy)
	default:
		text := account(linkedCopy, status.User) + queuedText(status.Queued)

		return pane.StatusValue(style.GlyphDone, theme.Success, text, unlinkCopy)
	}
}

// account returns how a link reads, with its account when known, such as linked as nick.
//
// Parameters:
//   - lead: how the link stands, such as linked.
//   - user: the account, or "".
//
// Returns:
//   - string: the text.
func account(lead, user string) string {
	if user == "" {
		return lead
	}

	return lead + asCopy + user
}

// queuedText returns how many plays wait, such as · 3 queued.
//
// Parameters:
//   - queued: the plays that wait.
//
// Returns:
//   - string: the text, with its separator first.
func queuedText(queued int) string {
	return style.Separator + strconv.Itoa(queued) + queuedCopy
}
