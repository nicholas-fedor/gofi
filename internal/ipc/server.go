// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tty"
)

// Server answers clients on a listener.
type Server struct {
	// ctrl receives the playback commands.
	ctrl Controller
	// items turns paths into queue items.
	items Resolver
	// cfg holds the settings the config methods read and change.
	cfg Configurer
	// keeper changes the sources in search, the stations and the index.
	keeper Keeper
	// log receives connection failures.
	log *zerolog.Logger
	// methods maps each method name to its handler.
	methods map[string]handler
	// attacher runs the TUI on the terminals that attach, or is nil.
	attacher tty.Attacher
	// quit stops gofi serve, or is nil when gofi runs its own TUI.
	quit func()
	// streams maps each method that sends notifications before its result to its handler.
	streams map[string]streamer
}

// connState is what happens to a connection after a response.
type connState int

// handler runs one method with its raw params.
type handler func(ctx context.Context, params json.RawMessage) (any, error)

// notifier sends one notification on the connection a call came in on, ahead of its result.
type notifier func(note any) error

// streamer runs one method with its raw params, sending notifications through notify before it
// returns its result.
type streamer func(ctx context.Context, params json.RawMessage, notify notifier) (any, error)

// Connection timeouts.
const (
	// idleTimeout closes a connection that sends nothing for this long.
	idleTimeout = time.Minute
	// writeTimeout bounds writing one response.
	writeTimeout = 5 * time.Second
	// maxConns is the most connections served at once. The TUI, the CLI commands and the
	// subscribers take a few, so a client that opens more is refused.
	maxConns = 64
)

// Connection states.
const (
	// connOpen keeps answering requests.
	connOpen connState = iota + 1
	// connClosed closes the connection.
	connClosed
	// connStreaming turns the connection into a stream of state notifications.
	connStreaming
	// connAttaching takes the client's terminal and runs the TUI on it.
	connAttaching
	// connQuitting stops gofi serve once the response is sent.
	connQuitting
)

// errHangup is returned by readLine when the client closed the connection.
var errHangup = errors.New("client hung up")

// NewServer returns a server that drives the controller, changes the settings, changes the
// sources in search, the stations and the index through the keeper, and offers the methods of
// the podcasts, the playlists, the favorites and the history the options hold.
//
// Parameters:
//   - opts: the controller, the resolvers, the settings, the keepers and the logger.
//
// Returns:
//   - *Server: the server, not yet serving.
func NewServer(opts *ServerOptions) *Server {
	srv := &Server{
		ctrl: opts.Ctrl, items: opts.Items, cfg: opts.Settings, keeper: opts.Keeper, log: opts.Log, methods: nil,
		attacher: opts.Attacher, quit: opts.Quit, streams: nil,
	}

	srv.methods = srv.handlers()
	srv.streams = map[string]streamer{methodLibraryScan: srv.scanLibrary}

	if opts.Podcasts != nil {
		maps.Copy(srv.methods, srv.podcastHandlers(opts.Podcasts))
	}

	if opts.Playlists != nil {
		maps.Copy(srv.methods, srv.playlistHandlers(opts.Playlists))
	}

	if opts.Favorites != nil {
		maps.Copy(srv.methods, srv.favoriteHandlers(opts.Favorites))
	}

	if opts.History != nil {
		maps.Copy(srv.methods, historyHandlers(opts.History))
	}

	return srv
}

// Serve accepts connections on ln until ctx is canceled, then closes ln and waits for every
// connection to finish. A connection past [maxConns] at once is closed as it comes.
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

	// Each connection holds a slot while it is served.
	slots := make(chan struct{}, maxConns)

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("accept: %w", err)
		}

		select {
		case slots <- struct{}{}:
		default:
			s.log.Warn().Msg("refused a connection past the limit")

			_ = conn.Close()

			continue
		}

		wg.Go(func() {
			defer func() { <-slots }()

			s.serveConn(ctx, conn)
		})
	}
}

// answer runs one request of a greeted connection.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - conn: the connection, which an attach hands its terminal over.
//   - line: the raw message.
//   - notify: sends a notification ahead of the response, for the methods that send them.
//
// Returns:
//   - *response: the response to send.
//   - connState: what happens to the connection next.
func (s *Server) answer(ctx context.Context, conn net.Conn, line []byte, notify notifier) (*response, connState) {
	req, refused := decode(line)
	if refused != nil {
		return refused, connClosed
	}

	switch req.Method {
	case methodSubscribe:
		return success(req.ID, nil), connStreaming
	case methodAttach:
		return s.answerAttach(conn, &req)
	case methodQuit:
		return s.answerQuit(&req)
	default:
	}

	var (
		result any
		err    error
	)

	switch run, stream := s.methods[req.Method], s.streams[req.Method]; {
	case stream != nil:
		result, err = stream(ctx, req.Params, notify)
	case run != nil:
		result, err = run(ctx, req.Params)
	default:
		return failure(req.ID, &Error{Message: "unknown method " + req.Method, Code: CodeMethodNotFound}), connOpen
	}

	if err != nil {
		return failure(req.ID, errorOf(err)), connOpen
	}

	return success(req.ID, result), connOpen
}

// finish ends a connection the way its last response says: it becomes a stream of state
// notifications, hands its terminal over, or closes.
//
// Parameters:
//   - ctx: cancellation for the connection.
//   - conn: the connection.
//   - lines: the scanner reading conn.
//   - out: the encoder writing to conn.
//   - line: the last request.
//   - next: what happens to the connection after the last response.
func (s *Server) finish(
	ctx context.Context, conn net.Conn, lines *bufio.Scanner, out *json.Encoder, line []byte, next connState,
) {
	switch next {
	case connStreaming:
		s.stream(ctx, conn, out)
	case connAttaching:
		// answerAttach accepts an attach only over a Unix socket.
		if unix, ok := conn.(*net.UnixConn); ok {
			s.attach(ctx, unix, lines, out, line)
		}
	case connQuitting:
		s.quit()
	case connOpen, connClosed:
		// Nothing more happens on the connection.
	default:
	}
}

// hello checks the opening request of a connection.
//
// Parameters:
//   - _: the connection context, which hello does not need.
//   - line: the raw first message.
//   - _: the notifications, which hello sends none of.
//
// Returns:
//   - *response: the hello reply, or the reason the connection is refused.
//   - connState: connOpen after a good hello, or connClosed.
func (s *Server) hello(_ context.Context, line []byte, _ notifier) (*response, connState) {
	req, refused := decode(line)
	if refused != nil {
		return refused, connClosed
	}

	var params helloParams

	if req.Method != methodHello || json.Unmarshal(req.Params, &params) != nil {
		return failure(req.ID, &Error{Message: "expected hello", Code: CodeProtocol}), connClosed
	}

	if params.Proto != ProtoVersion {
		message := fmt.Sprintf("protocol %d not supported, this gofi speaks %d", params.Proto, ProtoVersion)

		return failure(req.ID, &Error{Message: message, Code: CodeProtocol}), connClosed
	}

	return success(req.ID, helloResult{Proto: ProtoVersion, HostsTerminals: s.attacher != nil}), connOpen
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

	err := checkPeer(conn)
	if err != nil {
		s.log.Warn().Err(err).Msg("refused an ipc connection")

		return
	}

	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessage)

	out := json.NewEncoder(conn)
	notify := func(note any) error { return writeLine(conn, out, note) }

	// The first message must be the hello. Every later one is a request.
	handle := s.hello

	for {
		var line []byte

		line, err = readLine(conn, lines)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc connection ended")

			return
		}

		resp, next := handle(ctx, line, notify)

		handle = func(ctx context.Context, line []byte, notify notifier) (*response, connState) {
			return s.answer(ctx, conn, line, notify)
		}

		err = writeLine(conn, out, resp)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc client went away")

			return
		}

		if next != connOpen {
			s.finish(ctx, conn, lines, out, line, next)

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

// writeLine sends one response or notification within the write timeout.
//
// Parameters:
//   - conn: the connection, whose write deadline is set.
//   - out: the encoder writing to conn.
//   - msg: the response or notification.
//
// Returns:
//   - error: the deadline or write failure.
func writeLine(conn net.Conn, out *json.Encoder, msg any) error {
	err := conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	err = out.Encode(msg)
	if err != nil {
		return fmt.Errorf("write message: %w", err)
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
