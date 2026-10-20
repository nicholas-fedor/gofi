// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// queueTries is how many times [Client.Queue] starts over when the queue changes while it
// reads it.
const queueTries = 5

// ErrQueueChanging is returned by [Client.Queue] when the queue kept changing while it was read.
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
func (c *Client) Queue(ctx context.Context) (QueuePage, error) {
	for range queueTries {
		var whole QueuePage

		for {
			var page QueuePage

			err := c.call(ctx, methodQueueList, pageParams{Offset: len(whole.Entries), Limit: maxQueuePage}, &page)
			if err != nil {
				return QueuePage{}, err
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
//   - raw: the [pageParams].
//
// Returns:
//   - any: the [QueuePage].
//   - error: params out of range, or the controller failure.
func (s *Server) queueList(ctx context.Context, raw json.RawMessage) (any, error) {
	var params pageParams

	err := json.Unmarshal(raw, &params)
	if err != nil || params.Offset < 0 || params.Limit < 1 || params.Limit > maxQueuePage {
		return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
	}

	st, err := s.ctrl.State(ctx)
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}

	start := min(params.Offset, len(st.Queue))
	end := min(start+params.Limit, len(st.Queue))

	return QueuePage{
		Entries: queueOf(st.Queue[start:end]), Version: st.QueueVersion, Current: st.Current, Total: len(st.Queue),
	}, nil
}
