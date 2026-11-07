// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// reportOf returns a report of one service as linked and on, with plays waiting and failing as
// given.
func reportOf(queued int, failing, refused bool) *Report {
	return &Report{Stream: "", Entry: 0, Services: []ServiceReport{{
		Service: Lastfm, Queued: queued, Play: 0, Linked: true, On: true, Failing: failing, Refused: refused,
	}}}
}

// TestNotices covers what the reports tell the user of: a failing service with plays waiting
// once in each stretch it fails, nothing for one with none waiting, and a refused sign-in once
// until the service is linked again.
func TestNotices(t *testing.T) {
	t.Parallel()

	n := NewNotices()

	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 3, Refused: false}}, n.Take(reportOf(3, true, false)))
	assert.Empty(t, n.Take(reportOf(4, true, false)), "the same stretch tells once")
	assert.Empty(t, n.Take(reportOf(0, false, false)), "a service that works again tells nothing")
	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 1, Refused: false}}, n.Take(reportOf(1, true, false)),
		"a new stretch tells again")
	assert.Empty(t, n.Take(reportOf(0, true, false)), "nothing waiting tells nothing")

	assert.Equal(t, []Notice{{Service: Lastfm, Queued: 0, Refused: true}}, n.Take(reportOf(0, false, true)))
	assert.Empty(t, n.Take(reportOf(0, false, true)), "a refusal tells once")
	n.Take(reportOf(0, false, false))
	assert.Len(t, n.Take(reportOf(0, false, true)), 1, "a refusal after a new link tells again")
}
