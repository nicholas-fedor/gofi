// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

// TakeOver asks the running gofi to attach this connection, and once it accepts, runs take on the
// connection until take returns. The connection serves nothing else meanwhile.
//
// Canceling ctx is how a caller ends take. It tells the server that the client is done, and the
// reads of take end once the server closes the connection, or when leave has passed. A server that
// closes it is done with what the client handed it. One that has not may still use it, which TakeOver
// reports as a failure.
//
// Parameters:
//   - ctx: cancellation, which ends the reads of take.
//   - params: the params of the attach.
//   - leave: how long the server has to close the connection once ctx is canceled.
//   - take: runs on the accepted connection. lines reads what the server sends next, and note
//     sends the server a notification of method with params.
//
// Returns:
//   - error: the failure of take as it returns it, the server's refusal as an [*Error], a
//     failure for a connection that is not a Unix socket, or the connection failure. Once ctx is
//     canceled, it is nil, or a failure when the server did not close the connection in time.
func (c *Client) TakeOver(
	ctx context.Context, params any, leave time.Duration,
	take func(conn *net.UnixConn, lines *bufio.Scanner, note func(method string, params any) error) error,
) error {
	unix, ok := unixOf(c.conn)
	if !ok {
		return errNotUnix
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// The deadline is set on the connection that lines reads. On Windows, that one sets the socket's own
	// deadline anew for each read.
	//
	//nolint:errcheck // A connection that fails either has ended already.
	stop := context.AfterFunc(ctx, func() {
		_ = unix.CloseWrite()
		_ = c.conn.SetReadDeadline(time.Now().Add(leave))
	})
	defer stop()

	resp, err := c.roundTrip(methodAttach, params, nil)
	if err != nil {
		return ignoreCanceled(ctx, err)
	}

	if resp.Error != nil {
		return resp.Error
	}

	err = take(unix, c.lines, func(method string, params any) error {
		note, noteErr := newNote(method, params)
		if noteErr != nil {
			return noteErr
		}

		noteErr = c.out.Encode(note)
		if noteErr != nil {
			return sendFailure(method, noteErr)
		}

		return nil
	})

	// Only the deadline set above ends a read this way.
	if errors.Is(c.lines.Err(), os.ErrDeadlineExceeded) {
		return errHeld
	}

	return ignoreCanceled(ctx, err)
}

// answerTakeover answers an attach. A gofi without a takeover knows no such method. An attach on a
// connection that is not a Unix socket is refused, since only a Unix socket can pass the terminal's
// descriptors. Otherwise the takeover accepts the attach or refuses it.
//
// Parameters:
//   - conn: the connection the request came on.
//   - req: the request.
//
// Returns:
//   - *response: the reply.
//   - connState: the state that hands the connection to the takeover next, or the one that keeps
//     answering requests after a refusal.
func (s *Server) answerTakeover(conn net.Conn, req *request) (*response, connState) {
	if s.takeover == nil {
		return failure(req.ID, &Error{Message: "unknown method " + req.Method, Code: codeMethodNotFound}), connOpen
	}

	if _, unix := unixOf(conn); !unix {
		return failure(req.ID, &Error{Message: errNotUnix.Error(), Code: CodeInvalidParams}), connOpen
	}

	refused := s.takeover.Accept(req.Params)
	if refused != nil {
		return failure(req.ID, refused), connOpen
	}

	return success(req.ID, nil), connAttaching
}

// runFeed runs a subscription's feed on a connection and sends each notification it gives, until
// the client hangs up, the feed ends, or ctx is canceled.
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

	// A read returns only when the client hangs up, because the client sends nothing more.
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
//   - params: the data to send with it.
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
