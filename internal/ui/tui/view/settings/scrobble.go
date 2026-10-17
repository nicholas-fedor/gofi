// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// Settings and copy of the Scrobbling section, from its board.
const (
	// listenBrainzSendKey is whether plays go to ListenBrainz.
	listenBrainzSendKey = "scrobble.listenbrainz"
	// lastfmSendKey is whether plays go to Last.fm.
	lastfmSendKey = "scrobble.lastfm"
	// serversSendKey is whether the music servers hear of their plays.
	serversSendKey = "scrobble.servers"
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
	// LinkedAsCopy comes before the account of a linked service, here and in the dialog that
	// asks before it is unlinked.
	LinkedAsCopy = "linked as "
	// linkedCopy says a service is linked to an account the view does not know yet.
	linkedCopy = "linked"
	// queuedCopy follows the count of a service's queued plays.
	queuedCopy = " queued"
	// linkButtonCopy is the button that links a service.
	linkButtonCopy = "Link…"
	// UnlinkCopy is the button that unlinks a service, and the action of its confirm dialog.
	UnlinkCopy = "Unlink"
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

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		statuses, err := reader.ScrobbleStatuses(ctx)
		if err != nil {
			err = fmt.Errorf("read scrobble links: %w", err)
		}

		return LinksMsg{Err: err, statuses: statuses}
	})
}

// linkValue returns how a service's row shows its link: linked as its account with the plays
// that wait for it, and Unlink, or not linked, and Link…. The plays come from the scrobbler's
// latest report while it has one, and the account from the links the view read.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//
// Returns:
//   - paneValue: the value.
func (s *State) linkValue(service string) paneValue {
	linked, user, queued := s.Link(service)
	if !linked {
		return statusValue("", theme.Text, sourcesview.NotLinkedCopy, linkButtonCopy)
	}

	text := linkedCopy
	if user != "" {
		text = LinkedAsCopy + user
	}

	return statusValue(style.GlyphDone, theme.Success, text+style.Separator+strconv.Itoa(queued)+queuedCopy, UnlinkCopy)
}

// scrobbleLines returns the lines of the Scrobbling section: ListenBrainz and Last.fm, each
// with its link and whether plays go to it, then whether the music servers hear of their plays,
// and whether radio-browser.info hears of the plays of the stations found in it, which the next
// start of a station reads.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) scrobbleLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionScrobbling], "", nil)

	for i, service := range []struct{ service, name, hint, send string }{
		{scrobble.ListenBrainz, s.deps.ServiceName(scrobble.ListenBrainz), listenBrainzHintCopy, listenBrainzSendKey},
		{scrobble.Lastfm, s.deps.ServiceName(scrobble.Lastfm), lastfmHintCopy, lastfmSendKey},
	} {
		if i > 0 {
			pane.group()
		}

		pane.add(service.name, service.hint, s.linkValue(service.service), pressAct(func(int) tea.Cmd {
			if linked, _, _ := s.Link(service.service); linked {
				return action(ActionUnlink, service.service)
			}

			return action(ActionLink, service.service)
		}))
		pane.toggle(sendPlaysCopy, "", service.send, s.values)
	}

	pane.group()
	pane.toggle(serversCopy, serversHintCopy, serversSendKey, s.values)
	pane.group()
	pane.toggle(clicksCopy, clicksHintCopy, stations.ReportClicksKey, s.values)

	return pane.lines
}
