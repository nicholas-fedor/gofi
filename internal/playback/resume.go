// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// aheadOffset returns where the entry to follow the decoding track starts, which is where its
// item resumes. An entry that plays the item being heard again, as repeat plays it, starts from
// its start instead, since that item was heard to its end.
//
// Parameters:
//   - entry: the entry to follow the decoding track.
//
// Returns:
//   - [time.Duration]: 0, or -1 for where its item resumes.
func (c *Controller) aheadOffset(entry *queue.Entry) time.Duration {
	id := c.state.Current

	if cur, _ := c.engine.Tracks(); cur != nil {
		id = c.tracks.ID(cur)
	}

	heard, ok := c.queue.Entry(id)
	if ok && heard.Item.StreamKey() == entry.Item.StreamKey() {
		return 0
	}

	return open.AtResume
}
