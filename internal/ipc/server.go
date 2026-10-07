// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Controller is the part of the playback controller the server drives.
type Controller interface {
	Player
	Queuer
}

// Player is the transport part of the playback controller.
type Player interface {
	Toggle(ctx context.Context) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	Stop(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
}

// Queuer is the queue part of the playback controller.
type Queuer interface {
	State(ctx context.Context) (playback.State, error)
	Play(ctx context.Context, items []playback.Item, start int) error
	Add(ctx context.Context, items []playback.Item) error
	Remove(ctx context.Context, id uint64) error
	Jump(ctx context.Context, id uint64) error
}

// Resolver turns file paths into queue items.
type Resolver interface {
	// Items returns an item for each path, in order.
	Items(ctx context.Context, paths []string) ([]playback.Item, error)
}

// Server answers clients on a listener.
type Server struct {
	// ctrl receives the playback commands.
	ctrl Controller
	// items turns paths into queue items.
	items Resolver
	// log receives connection failures.
	log *zerolog.Logger
	// methods maps each method name to its handler.
	methods map[string]handler
}

// handler runs one method with its raw params.
type handler func(ctx context.Context, params json.RawMessage) (any, error)

// Connection timeouts.
const (
	// idleTimeout closes a connection that sends nothing for this long.
	idleTimeout = time.Minute
	// writeTimeout bounds writing one response.
	writeTimeout = 5 * time.Second
)

// errHangup is returned by readLine when the client closed the connection.
var errHangup = errors.New("client hung up")

// NewServer returns a server that drives ctrl.
//
// Parameters:
//   - ctrl: the controller to drive.
//   - items: turns the paths clients send into queue items.
//   - log: receives connection failures.
//
// Returns:
//   - *Server: the server, not yet serving.
func NewServer(ctrl Controller, items Resolver, log *zerolog.Logger) *Server {
	srv := &Server{ctrl: ctrl, items: items, log: log, methods: nil}

	srv.methods = srv.handlers()

	return srv
}

// Serve accepts connections on ln until ctx is canceled, then closes ln and waits for every
// connection to finish.
//
// Parameters:
//   - ctx: cancellation for the server and its connections.
//   - ln: the listener to accept on.
//
// Returns:
//   - error: the accept failure, or nil when ctx was canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()

	var wg sync.WaitGroup

	defer wg.Wait()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("accept: %w", err)
		}

		wg.Go(func() { s.serveConn(ctx, conn) })
	}
}

// answer runs one request of a greeted connection.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - line: the raw message.
//
// Returns:
//   - *response: the response to send.
//   - bool: whether the connection stays open.
func (s *Server) answer(ctx context.Context, line []byte) (*response, bool) {
	req, refused := decode(line)
	if refused != nil {
		return refused, false
	}

	run, ok := s.methods[req.Method]
	if !ok {
		return failure(req.ID, &Error{Message: "unknown method " + req.Method, Code: CodeMethodNotFound}), true
	}

	result, err := run(ctx, req.Params)
	if err != nil {
		return failure(req.ID, errorOf(err)), true
	}

	return success(req.ID, result), true
}

// hello checks the opening request of a connection.
//
// Parameters:
//   - _: the connection context, which hello does not need.
//   - line: the raw first message.
//
// Returns:
//   - *response: the hello reply, or the reason the connection is refused.
//   - bool: whether the connection stays open.
func (s *Server) hello(_ context.Context, line []byte) (*response, bool) {
	req, refused := decode(line)
	if refused != nil {
		return refused, false
	}

	var params helloParams

	if req.Method != methodHello || json.Unmarshal(req.Params, &params) != nil {
		return failure(req.ID, &Error{Message: "expected hello", Code: CodeProtocol}), false
	}

	if params.Proto != ProtoVersion {
		message := fmt.Sprintf("protocol %d not supported, this gofi speaks %d", params.Proto, ProtoVersion)

		return failure(req.ID, &Error{Message: message, Code: CodeProtocol}), false
	}

	return success(req.ID, helloParams{Proto: ProtoVersion}), true
}

// serveConn answers one client until it hangs up, breaks the protocol or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the connection.
//   - conn: the client connection, closed on return.
func (s *Server) serveConn(ctx context.Context, conn net.Conn) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	defer func() { _ = conn.Close() }()

	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessage)

	out := json.NewEncoder(conn)

	// The first message must be the hello. Every later one is a request.
	handle := s.hello

	for {
		line, err := readLine(conn, lines)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc connection ended")

			return
		}

		resp, open := handle(ctx, line)

		handle = s.answer

		err = writeLine(conn, out, resp)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc client went away")

			return
		}

		if !open {
			return
		}
	}
}

// decode parses one request.
//
// Parameters:
//   - line: the raw message.
//
// Returns:
//   - request: the request.
//   - *response: the parse error response, or nil when the message is valid.
func decode(line []byte) (request, *response) {
	var req request

	err := json.Unmarshal(line, &req)
	if err != nil {
		return request{}, failure(0, &Error{Message: "invalid message", Code: CodeParse})
	}

	return req, nil
}

// readLine waits up to the idle timeout for the next message.
//
// Parameters:
//   - conn: the connection, whose read deadline is set.
//   - lines: the scanner reading conn.
//
// Returns:
//   - []byte: the message, valid until the next read.
//   - error: the deadline or read failure, or [errHangup] when the client closed.
func readLine(conn net.Conn, lines *bufio.Scanner) ([]byte, error) {
	err := conn.SetReadDeadline(time.Now().Add(idleTimeout))
	if err != nil {
		return nil, fmt.Errorf("set read deadline: %w", err)
	}

	if !lines.Scan() {
		err = lines.Err()
		if err == nil {
			return nil, errHangup
		}

		return nil, fmt.Errorf("read message: %w", err)
	}

	return lines.Bytes(), nil
}

// writeLine sends one response within the write timeout.
//
// Parameters:
//   - conn: the connection, whose write deadline is set.
//   - out: the encoder writing to conn.
//   - resp: the response.
//
// Returns:
//   - error: the deadline or write failure.
func writeLine(conn net.Conn, out *json.Encoder, resp *response) error {
	err := conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	err = out.Encode(resp)
	if err != nil {
		return fmt.Errorf("write response: %w", err)
	}

	return nil
}

// success builds a result response.
//
// Parameters:
//   - id: the request ID.
//   - result: the value to return, or nil.
//
// Returns:
//   - *response: the response.
func success(id int64, result any) *response {
	raw, err := json.Marshal(result)
	if err != nil {
		return failure(id, &Error{Message: "encode result", Code: CodeFailed})
	}

	return &response{Error: nil, JSONRPC: jsonrpcVersion, Result: raw, ID: id}
}

// failure builds an error response.
//
// Parameters:
//   - id: the request ID, or 0 when it is unknown.
//   - rpcErr: the error to return.
//
// Returns:
//   - *response: the response.
func failure(id int64, rpcErr *Error) *response {
	return &response{Error: rpcErr, JSONRPC: jsonrpcVersion, Result: nil, ID: id}
}

// errorOf turns a handler failure into its wire form.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - *Error: err itself when it is an [*Error], or a CodeFailed error with its message.
func errorOf(err error) *Error {
	rpcErr, ok := errors.AsType[*Error](err)
	if ok {
		return rpcErr
	}

	return &Error{Message: err.Error(), Code: CodeFailed}
}
