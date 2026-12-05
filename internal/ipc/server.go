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
)

// Server answers clients on a listener.
type Server struct {
	// log receives connection failures.
	log *zerolog.Logger
	// methods maps each method name to its handler.
	methods map[string]rawHandler
	// takeover takes over the connections that attach a terminal, or is nil.
	takeover Takeover
	// quit stops gofi serve, or is nil when gofi runs its own TUI.
	quit func()
	// streams maps each method that sends notifications before its result to its streamer.
	streams map[string]rawStreamer
	// feeds maps each subscription's method name to its feed.
	feeds map[string]subscription
}

// ServerOptions is what [NewServer] builds a server with.
type ServerOptions struct {
	// Takeover takes over the connections that attach a terminal, or is nil when gofi runs its
	// own TUI.
	Takeover Takeover
	// Quit stops gofi serve. It is nil when gofi runs its own TUI, which quits from there.
	Quit func()
	// Log receives connection failures.
	Log *zerolog.Logger
}

// Takeover takes over the connection of a client that attaches its terminal, as gofi serve does
// to run the TUI on it. It has no mock, since a mock of it would import this package back.
//
//mockery:generate: false
type Takeover interface {
	// Accept checks the params of an attach request before the server replies. It returns the
	// refusal the server replies with, or nil to accept. The server itself refuses an attach on
	// any connection but a Unix socket, so Accept sees only the attaches on a Unix socket.
	Accept(params json.RawMessage) *Error
	// Take runs on conn once the server has sent the reply that accepts the attach, until the
	// attach ends. Canceling ctx ends it too. lines reads what the client sends next, and note
	// sends the client a notification of method with params, or with none when params is nil.
	// The server closes conn once Take returns.
	Take(
		ctx context.Context, conn *net.UnixConn, params json.RawMessage, lines *bufio.Scanner,
		note func(method string, params any) error,
	)
}

// connState is what happens to a connection after a response.
type connState int

// notifier sends one notification on the connection a call came in on, ahead of its result.
type notifier func(note any) error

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
	// connAttaching hands the connection to the takeover.
	connAttaching
	// connQuitting stops gofi serve once the response is sent.
	connQuitting
)

// errHangup is returned when the client closes the connection while its next message is awaited.
var errHangup = errors.New("client hung up")

// NewServer returns a server that answers the hello, attach and quit. The domains register the
// rest of the methods on it.
//
// Parameters:
//   - opts: the takeover, the quit and the logger.
//
// Returns:
//   - *Server: the server, not yet serving.
func NewServer(opts *ServerOptions) *Server {
	return &Server{
		log: opts.Log, methods: map[string]rawHandler{}, takeover: opts.Takeover, quit: opts.Quit,
		streams: map[string]rawStreamer{}, feeds: map[string]subscription{},
	}
}

// Serve accepts connections on ln until ctx is canceled. Then it closes ln and waits for every
// connection to finish. A connection it accepts after ctx ends is closed unanswered, and so is a
// connection past 64 at once.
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

		// The listener closes a moment after ctx ends, so a stopping server can still accept.
		if ctx.Err() != nil {
			_ = conn.Close()

			return nil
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

	if _, ok := s.feeds[req.Method]; ok {
		return success(req.ID, nil), connStreaming
	}

	switch req.Method {
	case methodAttach:
		return s.answerTakeover(conn, &req)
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
		return failure(req.ID, &Error{Message: "unknown method " + req.Method, Code: codeMethodNotFound}), connOpen
	}

	if err != nil {
		return failure(req.ID, errorOf(err)), connOpen
	}

	return success(req.ID, result), connOpen
}

// finish ends a connection the way its last response says. The connection becomes a stream of
// state notifications or goes to the takeover. Otherwise it closes.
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
		// answer turns a connection into a stream only for a request it decoded.
		req, _ := decode(line)
		s.runFeed(ctx, conn, out, s.feeds[req.Method])
	case connAttaching:
		// answerTakeover accepts an attach on no connection but a Unix socket, and only for a
		// request answer decoded.
		if unix, ok := conn.(*net.UnixConn); ok {
			req, _ := decode(line)
			s.takeover.Take(ctx, unix, req.Params, lines, func(method string, params any) error {
				note, err := newNote(method, params)
				if err != nil {
					return err
				}

				return writeLine(conn, out, note)
			})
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
//   - connState: the state that keeps answering requests after a good hello, or the one that
//     closes the connection.
func (s *Server) hello(_ context.Context, line []byte, _ notifier) (*response, connState) {
	req, refused := decode(line)
	if refused != nil {
		return refused, connClosed
	}

	var params helloParams

	if req.Method != methodHello || json.Unmarshal(req.Params, &params) != nil {
		return failure(req.ID, &Error{Message: "expected hello", Code: codeProtocol}), connClosed
	}

	if params.Proto != protoVersion {
		message := fmt.Sprintf("protocol %d not supported, this gofi speaks %d", params.Proto, protoVersion)

		return failure(req.ID, &Error{Message: message, Code: codeProtocol}), connClosed
	}

	return success(req.ID, helloResult{Proto: protoVersion, HostsTerminals: s.takeover != nil}), connOpen
}

// serveConn answers one client until it hangs up or breaks the protocol. Canceling ctx ends it
// too, and it answers no message that arrives after that.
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

		// ctx closes the connection a moment after it ends, so a stopping server answers no more.
		if ctx.Err() != nil {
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

// readLine waits up to a minute for the next message.
//
// Parameters:
//   - conn: the connection, whose read deadline is set.
//   - lines: the scanner reading conn.
//
// Returns:
//   - []byte: the message, valid until the next read.
//   - error: the deadline or read failure, or a hang-up failure when the client closed.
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

// writeLine sends one response or notification within 5 seconds.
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
