// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
)

// TestSettlePartial covers settling a batch that failed partway, in which the plays before the
// failure are settled by their outcomes and those after wait for another try.
func TestSettlePartial(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)

	for i := range 3 {
		play := counted(angel, time.Now().Add(time.Duration(i)*time.Second))
		mustAdd(t, d.queue, "subsonic:3", &play, time.Now())
	}

	plays, err := d.queue.Due(t.Context(), "subsonic:3", time.Now(), serverBatch)
	require.NoError(t, err)

	assert.False(t, d.settle(t.Context(), "subsonic:3", plays, []scrobble.Outcome{scrobble.OutcomeSent}, errDown))
	assert.Equal(t, []int{1, 1}, attempts(t, r, "subsonic:3"))
	assert.Contains(t, r.log.String(), errDown.Error())
}
