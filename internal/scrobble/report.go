// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import "slices"

// PlayState is how the current play stands with one service.
type PlayState int

// Report is what the scrobbler says of ListenBrainz and Last.fm, for the TUI to show. It says
// whether each is linked and on and how the current play stands with it. It counts the plays that
// wait for each. It holds no account name and no credential.
type Report struct {
	// Stream is the stream title the current play is for, or "" for a track.
	Stream string
	// Services holds ListenBrainz, then Last.fm.
	Services []ServiceReport
	// Entry is the ID of the queue entry of the current play, or 0 before any play.
	Entry uint64
}

// ServiceReport is how one service stands.
type ServiceReport struct {
	// Service names the service: [ListenBrainz] or [Lastfm].
	Service string
	// Queued counts the plays waiting for the service.
	Queued int
	// Play is how the current play stands with the service.
	Play PlayState
	// Linked reports whether the service is linked.
	Linked bool
	// On reports whether the service's setting is on.
	On bool
	// Failing reports whether the service's calls have failed since it last took a submission.
	Failing bool
	// Refused reports whether the service refused the sign-in, so it waits for the user to sign
	// in again.
	Refused bool
}

// notices tells which changes of the scrobbler's reports the user hears of. A service that fails
// while plays wait for it is told once in each stretch it fails, and told again the next time it
// fails with plays waiting after it worked. A service that refused the sign-in is told once,
// until it is linked again.
//
// It holds no lock, so only one goroutine may use it.
type notices struct {
	// failing holds the services told of since they began to fail.
	failing map[string]bool
	// refused holds the services told of a refused sign-in.
	refused map[string]bool
}

// Notice is a change of a service the user hears of: plays that wait for it, or a refused
// sign-in.
type Notice struct {
	// Service names the service, such as [Lastfm].
	Service string
	// Queued counts the plays that wait for it, or is 0 for a refused sign-in.
	Queued int
	// Refused reports whether the service refused the sign-in.
	Refused bool
}

// Reports is what a frontend keeps of the scrobbler's reports: the latest one, which the Now
// playing view's Scrobble row and the Settings view's Scrobbling section show, and what the
// reports told the user of so far.
//
// It holds no lock, so only one goroutine may use it.
type Reports struct {
	// notices tells which changes of the reports the user hears of.
	notices notices
	// report is the scrobbler's latest report, or the zero report before the first one.
	report Report
}

// How a play stands with a service.
const (
	// PlayNone is no play, or a play the service does not take.
	PlayNone PlayState = iota
	// PlayPlaying is a play that has not counted yet.
	PlayPlaying
	// PlayCounted is a play that counted and goes out now.
	PlayCounted
	// PlaySent is a play the service recorded.
	PlaySent
	// PlayQueued is a play whose submission failed, which waits to go later.
	PlayQueued
	// PlayRefused is a play the service refused for good.
	PlayRefused
)

// newNotices returns notices that have told of nothing yet.
//
// Returns:
//   - notices: the notices.
func newNotices() notices {
	return notices{failing: map[string]bool{}, refused: map[string]bool{}}
}

// NewReports returns the reports before the first one: no service linked, and nothing told.
//
// Returns:
//   - Reports: the reports.
func NewReports() Reports {
	return Reports{notices: newNotices(), report: Report{Stream: "", Services: nil, Entry: 0}}
}

// Report returns the scrobbler's latest report.
//
// Returns:
//   - Report: the report, or the zero report before the first one.
func (r *Reports) Report() Report {
	return r.report
}

// Take keeps a report as the latest one and returns what it tells the user of. That is each
// service that became refused, or that began failing with plays waiting.
//
// Parameters:
//   - report: the scrobbler's report, which Take copies.
//
// Returns:
//   - []Notice: the notices, in the report's order, or none.
func (r *Reports) Take(report *Report) []Notice {
	r.report = *report
	r.report.Services = slices.Clone(report.Services)

	return r.notices.take(&r.report)
}

// take returns what a report tells the user of, as the stretches since the last report change.
//
// Parameters:
//   - report: the scrobbler's latest report.
//
// Returns:
//   - []Notice: the notices, in the report's order, or none.
func (n *notices) take(report *Report) []Notice {
	var told []Notice

	for i := range report.Services {
		service := &report.Services[i]

		if service.Refused {
			if !n.refused[service.Service] {
				n.refused[service.Service] = true

				told = append(told, Notice{Service: service.Service, Queued: 0, Refused: true})
			}

			continue
		}

		delete(n.refused, service.Service)

		switch {
		case !service.Failing:
			delete(n.failing, service.Service)
		case service.Queued > 0 && service.Linked && service.On && !n.failing[service.Service]:
			n.failing[service.Service] = true

			told = append(told, Notice{Service: service.Service, Queued: service.Queued, Refused: false})
		default:
			// A failing service already told of, or one with nothing waiting, tells nothing.
		}
	}

	return told
}
