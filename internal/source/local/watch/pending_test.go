// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestBatch covers what changed since the last rescan:
//   - each change puts the rescan off by the wait, but no later than the most after the first
//     change.
//   - a full rescan includes each changed path.
//   - the paths of folders the settings do not list are dropped.
//   - taking the batch empties it.
func TestBatch(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
	b := newBatch()

	assert.True(t, b.empty())

	b.add("/a", "/a/x", start, 2*time.Second, 5*time.Second)
	b.add("/a", "/a/y", start.Add(time.Second), 2*time.Second, 5*time.Second)
	b.add("/b", "/b/z", start.Add(time.Second), 2*time.Second, 5*time.Second)
	assert.Equal(t, start.Add(3*time.Second), b.due)

	b.add("/a", "/a/x", start.Add(4*time.Second), 2*time.Second, 5*time.Second)
	assert.Equal(t, start.Add(5*time.Second), b.due, "no later than the most after the first change")

	b.keep([]string{"/a"})

	assert.Equal(t, job{paths: map[string][]string{"/a": {"/a/x", "/a/y"}}, roots: nil, full: false}, b.take([]string{"/a"}))
	assert.True(t, b.empty())
	assert.True(t, b.first.IsZero())

	b.add("/a", "/a/x", start, 0, 0)
	b.addFull(start, time.Second, time.Minute)
	assert.Equal(t, job{paths: nil, roots: []string{"/a"}, full: true}, b.take([]string{"/a"}))

	b.addFull(start, time.Second, time.Minute)
	b.keep(nil)
	assert.True(t, b.empty(), "no music folder is rescanned whole")
}
