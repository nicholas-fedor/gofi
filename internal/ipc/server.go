// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"

	"github.com/rs/zerolog"
	"golang.org/x/sync/errgroup"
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
	// Takeover takes over the connections that attach a terminal, or is nil when gofi runs its own
	// TUI.
	Takeover Takeover
	// Quit stops gofi serve. It is nil when gofi runs its own TUI, which quits from there.
	Quit func()
	// Log receives connection failures.
	Log *zerolog.Logger
}

// Takeover takes over the connection of a client that attaches its terminal. It has no mock, since
// a mock of it would import this package back.
//
//mockery:generate: false
type Takeover interface {
	// Accept checks the params of an attach request before the server replies.
	//
	// It returns the refusal the server replies with, or nil to accept. The server itself refuses
	// an attach on any connection but a Unix socket, so Accept sees only the attaches on a Unix
	// socket.
	Accept(params json.RawMessage) *Error
	// Take runs on conn once the server has sent the reply that accepts the attach, until the
	// attach ends.
	//
	// Canceling ctx ends it too. lines reads what the client sends next, and note sends the client
	// a notification of method with params, or with none when params is nil. The server closes conn
	// once Take returns.
	Take(
		ctx context.Context, conn *net.UnixConn, params json.RawMessage, lines *bufio.Scanner,
		note func(method string, params any) error,
	)
}

// connState is what happens to a connection after a response.
type connState int

// notifier sends one notification on the connection a call came in on, ahead of its result.
type notifier func(note any) error

// answerer answers one raw message of a connection. It returns the response and what happens to the
// connection next.
type answerer func(ctx context.Context, line []byte, notify notifier) (*response, connState)

// Connection limits.
const (
	// maxConns is the most connections served at once. The TUI, the CLI commands, and the
	// subscribers take a few, so a client that opens more is refused.
	maxConns = 64
	// maxRefusals is the most connections refused with an answer at once. Any more are closed
	// unanswered, so a client that keeps connecting takes a bounded number of goroutines.
	maxRefusals = 8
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

// NewServer returns a server that handles the hello, attach, and quit. The domains register the
// rest of the methods on it.
//
// Parameters:
//   - opts: the takeover, the quit, and the logger.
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
// connection to finish. A connection it accepts after ctx ends is closed unanswered.
//
// It serves 64 connections at once and refuses any more with an error that matches [ErrFull]. It
// refuses 8 at once and closes any more unanswered.
//
// Parameters:
//   - ctx: cancellation for the server and its connections.
//   - ln: the listener to accept on.
//
// Returns:
//   - error: the accept failure, or nil when ctx was canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	// The end of ctx closes ln, which ends a waiting Accept. Serve also closes ln as it returns,
	// since it returns on a connection accepted after ctx ended, before that close may have run. A
	// listener left open would leave its socket in place for clients that nobody answers.
	defer func() { _ = ln.Close() }()

	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()

	var serving, refusing errgroup.Group

	serving.SetLimit(maxConns)
	refusing.SetLimit(maxRefusals)

	defer func() {
		_ = serving.Wait()  //nolint:errcheck // Serving a connection returns no error.
		_ = refusing.Wait() //nolint:errcheck // Refusing a connection returns no error.
	}()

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

		conn = polled(conn)

		served := serving.TryGo(func() error {
			s.serveConn(ctx, conn, s.hello)

			return nil
		})
		if served {
			continue
		}

		s.log.Warn().Msg("refused a connection past the limit")

		// The client is refused after its hello, since the hello can fail to send once the
		// connection is closed.
		answered := refusing.TryGo(func() error {
			s.serveConn(ctx, conn, s.refuse)

			return nil
		})
		if !answered {
			_ = conn.Close()
		}
	}
}

// answer runs one request of a greeted connection.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - conn: the connection, over which an attach hands its terminal.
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

// finish ends a connection the way its last response says. The connection becomes a stream of state
// notifications, goes to the takeover, or closes.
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
		if unix, ok := unixOf(conn); ok {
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
//   - line: the raw first message.
//
// Returns:
//   - *response: the hello reply, or the reason the connection is refused.
//   - connState: the state that keeps answering requests after a good hello, or the one that closes
//     the connection.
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

// refuse checks the opening request of a connection the server has no room for.
//
// Parameters:
//   - ctx: cancellation for the connection.
//   - line: the raw first message.
//   - notify: sends a notification ahead of the response.
//
// Returns:
//   - *response: the refusal of a wrong hello, or the one that matches [ErrFull] for a good hello.
//   - connState: the state that closes the connection.
func (s *Server) refuse(ctx context.Context, line []byte, notify notifier) (*response, connState) {
	resp, next := s.hello(ctx, line, notify)
	if next != connOpen {
		return resp, next
	}

	return failure(resp.ID, &Error{Message: ErrFull.Error(), Code: codeFull}), connClosed
}

// serveConn answers one client until it hangs up or breaks the protocol. Canceling ctx ends it
// too, and it answers no message that arrives after that.
//
// Parameters:
//   - ctx: cancellation for the connection.
//   - conn: the client connection, closed on return.
//   - first: answers the first message, which must be the hello and come within 5 seconds.
func (s *Server) serveConn(ctx context.Context, conn net.Conn, first answerer) {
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

	handle, timeout := first, helloTimeout

	for {
		var line []byte

		line, err = readLine(conn, lines, timeout)
		if err != nil {
			s.log.Debug().Err(err).Msg("ipc connection ended")

			return
		}

		// The context closes the connection a moment after it ends. A server that is stopping
		// answers no request that arrives in that moment.
		if ctx.Err() != nil {
			return
		}

		resp, next := handle(ctx, line, notify)

		// Every message after the first is a request.
		timeout = idleTimeout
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
