// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// stateFilter picks the states a stream sends.
type stateFilter struct {
	// sentAt is when the last state was sent.
	sentAt time.Time
	// last is the last state sent.
	last Status
	// sent reports whether any state was sent.
	sent bool
}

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

	var filter stateFilter

	for st := range states {
		next, send := filter.next(&st, time.Now())
		if !send {
			continue
		}

		err = writeNotification(conn, out, &next)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc stream ended")

			return
		}
	}
}

// next returns the wire form of st and whether to send it, which a change of position alone
// within positionInterval of the last state sent is not. A state next returns as sent is the
// one the following calls compare with.
//
// Parameters:
//   - st: the snapshot.
//   - now: the time it arrived.
//
// Returns:
//   - Status: the wire form, when it is sent.
//   - bool: whether to send it.
func (f *stateFilter) next(st *playback.State, now time.Time) (Status, bool) {
	next := statusOf(st)

	if f.sent && samePosition(&f.last, &next) && now.Sub(f.sentAt) < positionInterval {
		return Status{}, false
	}

	f.last, f.sentAt, f.sent = next, now, true

	return next, true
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
		a.StreamTitle == b.StreamTitle && a.Current == b.Current && a.QueueVersion == b.QueueVersion &&
		a.DurationMs == b.DurationMs && a.Volume == b.Volume && a.Shuffle == b.Shuffle && a.Loading == b.Loading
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
