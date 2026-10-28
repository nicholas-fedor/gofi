// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// queueTries is how many times [Remote.Queue] starts over when the queue changes while it reads
// it.
const queueTries = 5

// ErrQueueChanging is returned by [Remote.Queue] when the queue kept changing while it was read.
var ErrQueueChanging = errors.New("the queue kept changing while it was read")

// Queue returns the whole queue in play order. It reads the queue a page at a time and starts
// over when the queue changes between pages, so the entries all come from one version of it.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - QueuePage: the whole queue.
//   - error: the call failure, or [ErrQueueChanging].
func (r Remote) Queue(ctx context.Context) (QueuePage, error) {
	for range queueTries {
		var whole QueuePage

		for {
			page, err := ipc.Call(ctx, r.Client, methodQueueList,
				pageParams{Offset: len(whole.Entries), Limit: maxQueuePage})
			if err != nil {
				return QueuePage{}, err //nolint:wrapcheck // The call says what failed.
			}

			if len(whole.Entries) > 0 && page.Version != whole.Version {
				break
			}

			whole.Entries = append(whole.Entries, page.Entries...)
			whole.Version, whole.Current, whole.Total = page.Version, page.Current, page.Total

			if len(page.Entries) == 0 || len(whole.Entries) >= page.Total {
				return whole, nil
			}
		}
	}

	return QueuePage{}, ErrQueueChanging
}

// queueList returns the page of the queue the params ask for.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the page.
//
// Returns:
//   - QueuePage: the page.
//   - error: params out of range, or the controller failure.
func (d Deps) queueList(ctx context.Context, params pageParams) (QueuePage, error) {
	if params.Offset < 0 || params.Limit < 1 || params.Limit > maxQueuePage {
		return QueuePage{}, &ipc.Error{Message: "invalid params", Code: ipc.CodeInvalidParams}
	}

	st, err := d.Ctrl.State(ctx)
	if err != nil {
		return QueuePage{}, fmt.Errorf("read state: %w", err)
	}

	start := min(params.Offset, len(st.Queue))
	end := min(start+params.Limit, len(st.Queue))

	return QueuePage{
		Entries: queueOf(st.Queue[start:end]), Version: st.QueueVersion, Current: st.Current, Total: len(st.Queue),
	}, nil
}
