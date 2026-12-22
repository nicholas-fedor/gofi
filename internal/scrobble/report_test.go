// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// reportOf returns a report of one service as linked and on, with plays waiting and failing as
// given.
//
// Parameters:
//   - queued: how many plays wait.
//   - failing: whether the service is failing.
//   - refused: whether the service refused the account.
//
// Returns:
//   - *Report: the report.
func reportOf(queued int, failing, refused bool) *Report {
	return &Report{Stream: "", Entry: 0, Services: []ServiceReport{{
		Service: Lastfm, Queued: queued, Play: 0, Linked: true, On: true, Failing: failing, Refused: refused,
	}}}
}

// TestNotices covers what the reports tell the user of:
//   - a failing service with plays waiting, once in each stretch it fails.
//   - nothing for one with none waiting.
//   - a refused sign-in, once until the service is linked again.
func TestNotices(t *testing.T) {
	t.Parallel()

	n := newNotices()

	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 3, Refused: false}}, n.take(reportOf(3, true, false)))
	assert.Empty(t, n.take(reportOf(4, true, false)), "the same stretch tells once")
	assert.Empty(t, n.take(reportOf(0, false, false)), "a service that works again tells nothing")
	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 1, Refused: false}}, n.take(reportOf(1, true, false)),
		"a new stretch tells again")
	assert.Empty(t, n.take(reportOf(0, true, false)), "nothing waiting tells nothing")

	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 0, Refused: true}}, n.take(reportOf(0, false, true)))
	assert.Empty(t, n.take(reportOf(0, false, true)), "a refusal tells once")
	n.take(reportOf(0, false, false))
	assert.Len(t, n.take(reportOf(0, false, true)), 1, "a refusal after a new link tells again")
}

// TestReports covers keeping the scrobbler's reports and what each tells the user of. It gives the
// zero report before the first one and then a copy of the latest, which a change to the report
// handed over leaves alone.
func TestReports(t *testing.T) {
	t.Parallel()

	r := NewReports()
	assert.Equal(t, Report{Stream: "", Services: nil, Entry: 0}, r.Report())

	report := reportOf(2, true, false)
	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 2, Refused: false}}, r.Take(report))

	report.Services[0].Queued = 7
	assert.Equal(t, 2, r.Report().Services[0].Queued, "the reports keep their own copy")
	assert.Empty(t, r.Take(reportOf(3, true, false)), "the same stretch tells once")
	assert.Equal(t, 3, r.Report().Services[0].Queued)
}
