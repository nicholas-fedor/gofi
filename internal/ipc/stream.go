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
)

// runFeed runs a subscription's feed on a connection and sends each notification it gives. It
// runs until the client hangs up or the feed ends. Canceling ctx ends it too.
//
// Parameters:
//   - ctx: cancellation for the stream.
//   - conn: the client connection, closed on return.
//   - out: the encoder writing to conn.
//   - sub: the subscription.
func (s *Server) runFeed(ctx context.Context, conn net.Conn, out *json.Encoder, sub subscription) {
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

	err = sub.feed(ctx, func(params any) error { return writeNotification(conn, out, sub.note, params) })
	s.log.Debug().Err(err).Msg("ipc stream ended")
}

// writeNotification sends one notification within 5 seconds.
//
// Parameters:
//   - conn: the connection, whose write deadline is set.
//   - out: the encoder writing to conn.
//   - method: the notification's name.
//   - params: what it carries.
//
// Returns:
//   - error: the deadline or write failure.
func writeNotification(conn net.Conn, out *json.Encoder, method string, params any) error {
	err := conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	err = out.Encode(&notification{JSONRPC: jsonrpcVersion, Method: method, Params: params})
	if err != nil {
		return fmt.Errorf("write notification: %w", err)
	}

	return nil
}
