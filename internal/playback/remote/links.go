// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// playLinks replaces the queue with what the links name and plays it from the track the first
// link names to start at. It waits for the track to open, as [Deps.Play] does.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the links.
//
// Returns:
//   - ipc.None: no result.
//   - error: an invalid params error for no links or links that name nothing to play, the
//     resolve or controller failure, or why nothing opened.
func (d Deps) playLinks(ctx context.Context, params linksParams) (ipc.None, error) {
	if len(params.Links) == 0 {
		return ipc.None{}, &ipc.Error{Message: "no links", Code: ipc.CodeInvalidParams}
	}

	tracks, start, err := d.Links.Links(ctx, params.Links)
	if err != nil {
		return ipc.None{}, fmt.Errorf("read links: %w", err)
	}

	items := make([]playback.Item, 0, len(tracks))
	for i := range tracks {
		items = append(items, playback.ItemOf(tracks[i]))
	}

	if len(items) == 0 {
		return ipc.None{}, &ipc.Error{Message: "the links name nothing to play", Code: ipc.CodeInvalidParams}
	}

	_, err = d.Play(ctx, items, min(max(start, 0), len(items)-1))

	return ipc.None{}, err
}
