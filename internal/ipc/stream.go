// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"
	"time"
)

// positionInterval is how often a stream reports a change of position alone.
const positionInterval = time.Second

// stream sends a state notification for every change until the client hangs up or ctx is
// canceled. A change of position alone is sent at most once per positionInterval.
//
// Parameters:
//   - ctx: cancellation for the stream.
//   - conn: the client connection, closed on return.
//   - out: the encoder writing to conn.
func (s *Server) stream(ctx context.Context, conn net.Conn, out *json.Encoder) {
	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	// Closing conn ends the hangup watcher, so close before waiting for it.
	defer wg.Wait()
	defer func() { _ = conn.Close() }()
	defer cancel()

	err := conn.SetReadDeadline(time.Time{})
	if err != nil {
		s.log.Debug().Err(err).Msg("ipc stream ended")

		return
	}

	// The client sends nothing more, so a read returns only when it hangs up.
	wg.Go(func() {
		_, copyErr := io.Copy(io.Discard, conn)
		s.log.Debug().Err(copyErr).Msg("ipc stream client hung up")

		cancel()
	})

	states, err := s.ctrl.Subscribe(ctx)
	if err != nil {
		s.log.Debug().Err(err).Msg("ipc stream ended")

		return
	}

	var (
		last   Status
		sentAt time.Time
		sent   bool
	)

	for st := range states {
		next := statusOf(&st)
		now := time.Now()

		if sent && samePosition(&last, &next) && now.Sub(sentAt) < positionInterval {
			continue
		}

		err = writeNotification(conn, out, &next)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc stream ended")

			return
		}

		last, sentAt, sent = next, now, true
	}
}

// samePosition reports whether two states differ in nothing but the position and version.
//
// Parameters:
//   - a: one state.
//   - b: the other state.
//
// Returns:
//   - bool: whether only the position or version changed, if anything.
func samePosition(a, b *Status) bool {
	return a.Status == b.Status && a.Repeat == b.Repeat && a.Error == b.Error &&
		a.Current == b.Current && a.DurationMs == b.DurationMs && a.Volume == b.Volume &&
		a.Shuffle == b.Shuffle && a.Loading == b.Loading && slices.Equal(a.Queue, b.Queue)
}

// writeNotification sends one state notification within the write timeout.
//
// Parameters:
//   - conn: the connection, whose write deadline is set.
//   - out: the encoder writing to conn.
//   - st: the state.
//
// Returns:
//   - error: the deadline or write failure.
func writeNotification(conn net.Conn, out *json.Encoder, st *Status) error {
	err := conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	err = out.Encode(&notification{JSONRPC: jsonrpcVersion, Method: methodState, Params: st})
	if err != nil {
		return fmt.Errorf("write notification: %w", err)
	}

	return nil
}
