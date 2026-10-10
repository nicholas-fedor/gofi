// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// reporter is a music server whose play reports fail with the errors it is given, one per
// report, and that records the refs it was told of.
type reporter struct {
	// errs holds the result of each report, in order. A report past the end succeeds.
	errs []error
	// refs holds the refs reported, in order.
	refs []string
}

// errDown is a server's failure to answer.
var errDown = errors.New("server down")

// ReportPlayed records a play.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportPlayed(_ context.Context, play *sources.Play) error {
	return r.next(play)
}

// ReportPlaying records a start.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportPlaying(_ context.Context, play *sources.Play) error {
	return r.next(play)
}

// ReportStopped records a stop.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportStopped(_ context.Context, play *sources.Play) error {
	return r.next(play)
}

// next records a report and returns its result.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) next(play *sources.Play) error {
	r.refs = append(r.refs, play.Ref)

	if len(r.errs) == 0 {
		return nil
	}

	err := r.errs[0]
	r.errs = r.errs[1:]

	return err
}

// TestServerSender covers a batch of plays to a server: a track it does not have is dropped,
// and the first other failure ends the batch, standing for the plays left.
func TestServerSender(t *testing.T) {
	t.Parallel()

	server := &reporter{errs: []error{nil, fmt.Errorf("%w: gone", sources.ErrUnknownTrack), errDown}, refs: nil}
	send := serverSender{server: server}
	plays := make([]row, 4)

	for i := range plays {
		plays[i] = row{at: time.Now(), track: Track{
			Source: "navidrome:3", Ref: strconv.Itoa(i), Artist: "", Title: "T",
			Album: "", Length: 0, Radio: false,
		}, service: "navidrome:3", id: int64(i), attempts: 0}
	}

	outcomes, err := send.submit(t.Context(), plays)
	require.ErrorIs(t, err, errDown)
	assert.Equal(t, []outcome{outcomeSent, outcomeDropped}, outcomes)
	assert.Equal(t, []string{"0", "1", "2"}, server.refs, "the batch ends at the failure")

	ev := event{at: time.Now(), track: plays[0].track, position: time.Minute, kind: eventStopped}
	require.NoError(t, send.playing(t.Context(), &ev))
	require.NoError(t, send.stopped(t.Context(), &ev))
}

// TestSettlePartial covers settling a batch that failed partway: the plays before the failure
// are settled by their outcomes, and those after wait for another try.
func TestSettlePartial(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)

	for i := range 3 {
		play := counted(angel, time.Now().Add(time.Duration(i)*time.Second))
		require.NoError(t, d.queue.add(t.Context(), "navidrome:3", &play, time.Now()))
	}

	plays, err := d.queue.due(t.Context(), "navidrome:3", time.Now())
	require.NoError(t, err)

	assert.False(t, d.settle(t.Context(), "navidrome:3", plays, []outcome{outcomeSent}, errDown))
	assert.Equal(t, []int{1, 1}, attempts(t, r, "navidrome:3"))
	assert.Contains(t, r.log.String(), errDown.Error())
}
