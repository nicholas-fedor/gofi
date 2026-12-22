// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWriteQueue covers the writes of one setting going one at a time.
//
// The first goes at once, and a change made while it is in flight waits in place of the one that
// waited before it. The change that waited goes once the first is done, and the setting is free
// once the last is done. Another setting's writes go at once beside it.
func TestWriteQueue(t *testing.T) {
	t.Parallel()

	queue := NewWriteQueue()
	assert.False(t, queue.Busy(ReplayGainPreampKey))

	assert.True(t, queue.Start(ReplayGainPreampKey, []string{"0.5"}), "the first write goes at once")
	assert.True(t, queue.Busy(ReplayGainPreampKey))

	args := []string{"1"}
	assert.False(t, queue.Start(ReplayGainPreampKey, args), "the second change waits")
	assert.False(t, queue.Start(ReplayGainPreampKey, []string{"1.5"}), "and the third takes its place")
	assert.True(t, queue.Start(ReplayGainKey, []string{"track"}), "another setting goes at once")

	waiting := []string{"album"}
	assert.False(t, queue.Start(ReplayGainKey, waiting))

	waiting[0] = "off"

	next, waited := queue.Done(ReplayGainPreampKey)
	assert.True(t, waited)
	assert.Equal(t, []string{"1.5"}, next, "the last change goes next")
	assert.True(t, queue.Busy(ReplayGainPreampKey), "the change that waited is in flight")

	next, waited = queue.Done(ReplayGainPreampKey)
	assert.False(t, waited)
	assert.Nil(t, next)
	assert.False(t, queue.Busy(ReplayGainPreampKey))

	next, waited = queue.Done(ReplayGainKey)
	assert.True(t, waited)
	assert.Equal(t, []string{"album"}, next, "the queue keeps its own copy of a waiting change")
}
