// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// The library tells the playback controller where episodes resume.
var _ queue.Resumer = (*Library)(nil)

// ResumeAt returns where an episode resumes: where the user stopped it, as the progress follower
// recorded it. These start from their start:
//   - a finished episode.
//   - an episode never started.
//   - every item that is no episode.
//   - an episode whose progress cannot be read.
//
// The controller asks on the goroutine that opens the item. The episode then resumes there
// however it starts: from a command, from the queue, or by playing on into it.
//
// Parameters:
//   - ctx: bounds the query.
//   - item: the queue item.
//
// Returns:
//   - [time.Duration]: where the episode resumes.
//   - bool: whether it resumes partway through.
func (l *Library) ResumeAt(ctx context.Context, item *queue.Item) (time.Duration, bool) {
	if item.Source != source.PodcastKey {
		return 0, false
	}

	id, err := ParseRef(item.Ref)
	if err != nil {
		return 0, false
	}

	episode, err := EpisodeByID(ctx, l.db, id)
	if err != nil || episode.Finished || episode.Position <= 0 {
		return 0, false
	}

	return episode.Position, true
}
