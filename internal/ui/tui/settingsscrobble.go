// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// scrobbleLinksMsg delivers how the scrobbling services are linked.
type scrobbleLinksMsg struct {
	// err is why the links could not be read, or nil.
	err error
	// statuses are ListenBrainz, Last.fm and the music servers.
	statuses []scrobble.Status
}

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
	// notLinkedCopy says a service is not linked.
	notLinkedCopy = "not linked"
	// linkedAsCopy comes before the account of a linked service.
	linkedAsCopy = "linked as "
	// linkedCopy says a service is linked to an account the view does not know yet.
	linkedCopy = "linked"
	// queuedCopy follows the count of a service's queued plays.
	queuedCopy = " queued"
	// linkButtonCopy is the button that links a service.
	linkButtonCopy = "Link…"
	// unlinkCopy is the button that unlinks a service, and the action of its confirm dialog.
	unlinkCopy = "Unlink"
)

// linkOf returns how a service is linked: from the links the view read, with the plays the
// scrobbler's latest report counts, or from the report alone before the links are read.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - bool: whether the service is linked.
//   - string: the account, or "" while it is not known.
//   - int: how many plays wait for the service.
func (s *settingsState) linkOf(service string) (bool, string, int) {
	linked, user, queued := false, "", 0

	if s.live.scrobble != nil {
		reports := s.live.scrobble.report.Services

		at := slices.IndexFunc(reports, func(each scrobble.ServiceReport) bool { return each.Service == service })
		if at >= 0 {
			linked, queued = reports[at].Linked, reports[at].Queued
		}
	}

	if at := slices.IndexFunc(s.links, func(each scrobble.Status) bool { return each.Service == service }); at >= 0 {
		linked, user = s.links[at].Linked, s.links[at].User

		if s.live.scrobble == nil || len(s.live.scrobble.report.Services) == 0 {
			queued = s.links[at].Queued
		}
	}

	return linked, user, queued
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
func (s *settingsState) linkValue(service string) paneValue {
	linked, user, queued := s.linkOf(service)
	if !linked {
		return statusValue("", theme.Text, notLinkedCopy, linkButtonCopy)
	}

	text := linkedCopy
	if user != "" {
		text = linkedAsCopy + user
	}

	return statusValue(style.GlyphDone, theme.Success, text+style.Separator+strconv.Itoa(queued)+queuedCopy, unlinkCopy)
}

// loadLinks reads how the scrobbling services are linked, outside the update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a scrobbleLinksMsg, or nil when the view has nothing to
//     read them with.
func (s *settingsState) loadLinks() tea.Cmd {
	reader := s.live.links
	if reader == nil {
		return nil
	}

	return s.run(func(ctx context.Context) tea.Msg {
		statuses, err := reader.ScrobbleStatuses(ctx)
		if err != nil {
			err = fmt.Errorf("read scrobble links: %w", err)
		}

		return scrobbleLinksMsg{err: err, statuses: statuses}
	})
}

// scrobbleLines returns the lines of the Scrobbling section: ListenBrainz and Last.fm, each
// with its link and whether plays go to it, then whether the music servers hear of their plays,
// and whether radio-browser.info hears of the plays of the stations found in it, which the next
// start of a station reads.
//
// Returns:
//   - []paneLine: the lines.
func (s *settingsState) scrobbleLines() []paneLine {
	pane := newPaneRows(settingsSections()[sectionScrobbling], "", nil)

	for i, service := range []struct{ service, name, hint, send string }{
		{scrobble.ListenBrainz, listenBrainzName, listenBrainzHintCopy, listenBrainzSendKey},
		{scrobble.Lastfm, lastfmName, lastfmHintCopy, lastfmSendKey},
	} {
		if i > 0 {
			pane.group()
		}

		pane.add(service.name, service.hint, s.linkValue(service.service), pressAct(func(int) tea.Cmd {
			if linked, _, _ := s.linkOf(service.service); linked {
				return settingsAction(actionUnlink, service.service)
			}

			return settingsAction(actionLink, service.service)
		}))
		pane.toggle(sendPlaysCopy, "", service.send, s.values)
	}

	pane.group()
	pane.toggle(serversCopy, serversHintCopy, serversSendKey, s.values)
	pane.group()
	pane.toggle(clicksCopy, clicksHintCopy, stations.ReportClicksKey, s.values)

	return pane.lines
}
