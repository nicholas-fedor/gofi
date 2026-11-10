// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// atResume is the offset of a start that begins an entry where its item resumes, as the
// controller's [queue.Resumer] says, or from its start when the item does not resume. Every other
// offset, 0 included, is where the entry starts, as a restart or a restored position asks.
const atResume time.Duration = -1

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
	if ok && streamKey(heard.Item.Source, heard.Item.Ref) == streamKey(entry.Item.Source, entry.Item.Ref) {
		return 0
	}

	return atResume
}

// resumeOffset returns where the job's entry starts. That is where its item resumes, when the
// job starts it there and the controller's [queue.Resumer] says it resumes. Otherwise it is the job's
// offset. It runs on the open's goroutine.
//
// Parameters:
//   - ctx: bounds the lookup.
//
// Returns:
//   - [time.Duration]: where to start.
func (j *openJob) resumeOffset(ctx context.Context) time.Duration {
	if j.resumer == nil {
		return j.offset
	}

	at, ok := j.resumer.ResumeAt(ctx, &j.entry.Item)
	if !ok || at <= 0 {
		return 0
	}

	return at
}
