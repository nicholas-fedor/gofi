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
	"io/fs"
	"net"
	"sync"
)

// Client is a connection to the running instance. Its methods are safe for concurrent use and
// run one call at a time.
type Client struct {
	// conn is the socket.
	conn net.Conn
	// lines reads the responses.
	lines *bufio.Scanner
	// out writes the requests.
	out *json.Encoder
	// mu serializes calls.
	mu sync.Mutex
	// nextID numbers the requests.
	nextID int64
	// hostsTerminals reports whether the server said it runs a TUI on the terminals that attach.
	hostsTerminals bool
}

// incoming is one message from the server, as the client reads it. It is the response to a request,
// or a notification the server sends ahead of the response.
type incoming struct {
	// Error is set when the call failed.
	Error *Error `json:"error"`
	// Method names a notification, and is empty in a response.
	Method string `json:"method"`
	// Result is the return value of a response.
	Result json.RawMessage `json:"result"`
	// Params is the data sent with a notification.
	Params json.RawMessage `json:"params"`
	// ID is the ID of the request a response answers.
	ID int64 `json:"id"`
}

// ownTUIMessage is the error of a quit sent to a gofi that runs its own TUI.
const ownTUIMessage = "gofi runs its own TUI, so quit it there"

var (
	// ErrNotRunning is returned by [Dial] when no instance is listening.
	ErrNotRunning = errors.New("gofi is not running")
	// ErrClosed is returned when the instance hangs up, such as when it quits.
	ErrClosed = errors.New("connection closed")
	// ErrFull is returned by [Dial] when the instance has too many connections to serve another.
	ErrFull = errors.New("gofi has too many connections")
	// errMismatch is returned for a response to another request.
	errMismatch = errors.New("response does not match the request")
	// errNotUnix is returned when an attach is tried over a connection that is not a Unix socket.
	errNotUnix = errors.New("attach needs a unix socket")
	// errHeld is returned when the server may still use the terminal of an attach the client ended.
	errHeld = errors.New("the running gofi has not let go of the terminal")
)

// Dial connects to the instance listening at path and says hello.
//
// The instance must run as the same user. The socket's directory can be in the temporary directory,
// which every user shares.
//
// Parameters:
//   - ctx: bounds connecting and the hello.
//   - path: the socket path.
//
// Returns:
//   - *Client: the connected client, which the caller closes.
//   - error: [ErrNotRunning] when nothing listens at path, which includes a path too long to bind.
//     [ErrClosed] when the instance hung up during the hello, which it can do while it plays.
//     [ErrFull] when it has too many connections. Otherwise the refusal of an instance of another
//     user, an [*Error] for a hello the instance refused, or the connect or hello failure.
func Dial(ctx context.Context, path string) (*Client, error) {
	if len(path) > maxSocketPath {
		// Nothing can listen at a path too long to bind.
		return nil, fmt.Errorf("%w: %w: %s", ErrNotRunning, errPathTooLong, path)
	}

	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "unix", path)

	switch {
	case errors.Is(err, fs.ErrNotExist), refused(err):
		return nil, ErrNotRunning
	case err != nil:
		return nil, fmt.Errorf("connect: %w", err)
	default:
		// Connected.
	}

	err = checkPeer(conn)
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}

	return greet(ctx, polled(conn))
}

// greet says hello on conn and returns a client for it.
//
// Parameters:
//   - ctx: bounds the hello.
//   - conn: the connection, closed when the hello fails.
//
// Returns:
//   - *Client: the client.
//   - error: the hello failure.
func greet(ctx context.Context, conn net.Conn) (*Client, error) {
	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessage)

	client := &Client{
		conn: conn, lines: lines, out: json.NewEncoder(conn), mu: sync.Mutex{}, nextID: 0, hostsTerminals: false,
	}

	var hello helloResult

	err := client.call(ctx, methodHello, helloParams{Proto: protoVersion}, &hello, nil)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("hello: %w", err)
	}

	client.hostsTerminals = hello.HostsTerminals

	return client, nil
}

// Close closes the connection.
//
// Returns:
//   - error: the close failure.
func (c *Client) Close() error {
	err := c.conn.Close()
	if err != nil {
		return fmt.Errorf("close connection: %w", err)
	}

	return nil
}

// HostsTerminals reports whether the server runs a TUI on the terminals that attach, for
// [Client.TakeOver] to hand it one.
//
// Returns:
//   - bool: whether the server hosts terminals.
func (c *Client) HostsTerminals() bool {
	return c.hostsTerminals
}

// Quit stops gofi serve, which answers before it stops.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: an [*Error] when gofi runs its own TUI, or the call's failure.
func (c *Client) Quit(ctx context.Context) error {
	err := c.call(ctx, methodQuit, nil, nil, nil)
	if err != nil {
		return fmt.Errorf("quit: %w", err)
	}

	return nil
}

// call sends one request and decodes the response into result.
//
// It hands each notification the server sends ahead of the response to note.
//
// Parameters:
//   - ctx: bounds the call, and closes the connection when it ends.
//   - method: the method name.
//   - params: the arguments, or nil.
//   - result: where the result is decoded, or nil to ignore it.
//   - note: receives each notification's method and params, or is nil for a method that sends none,
//     for which one fails the call.
//
// Returns:
//   - error: the cause of ctx's end, an [*Error] from the server, the failure of note, or the
//     transport failure.
func (c *Client) call(
	ctx context.Context, method string, params, result any, note func(method string, params json.RawMessage) error,
) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// The end of ctx closes the connection, because the reply could still arrive later.
	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	defer stop()

	resp, err := c.roundTrip(method, params, note)

	switch {
	case err != nil && ctx.Err() != nil:
		// The connection failed because ctx closed it, which is no hang-up of the server.
		return fmt.Errorf("call %s: %w", method, context.Cause(ctx))
	case err != nil:
		return err
	default:
		// Answered.
	}

	if resp.Error != nil {
		return resp.Error
	}

	if result == nil {
		return nil
	}

	err = json.Unmarshal(resp.Result, result)
	if err != nil {
		return fmt.Errorf("decode %s result: %w", method, err)
	}

	return nil
}

// readMessage reads the next message from the server.
//
// Parameters:
//   - method: the method of the call waiting, which names it in a failure.
//
// Returns:
//   - incoming: the message.
//   - error: [ErrClosed] when the server hung up, or the decode failure.
func (c *Client) readMessage(method string) (incoming, error) {
	if !c.lines.Scan() {
		err := c.lines.Err()
		if err == nil {
			err = io.ErrUnexpectedEOF
		}

		return incoming{}, fmt.Errorf("read %s: %w: %w", method, ErrClosed, err)
	}

	var in incoming

	err := json.Unmarshal(c.lines.Bytes(), &in)
	if err != nil {
		return incoming{}, fmt.Errorf("decode %s response: %w", method, err)
	}

	return in, nil
}

// roundTrip writes one request and reads its response, handing the notifications the server sends
// ahead of it to note.
//
// Parameters:
//   - method: the method name.
//   - params: the arguments, or nil.
//   - note: receives each notification's method and params, or is nil when none may come.
//
// Returns:
//   - *response: the response.
//   - error: the failure of note, or the transport failure.
func (c *Client) roundTrip(
	method string, params any, note func(method string, params json.RawMessage) error,
) (*response, error) {
	c.nextID++

	req := request{JSONRPC: jsonrpcVersion, Method: method, Params: nil, ID: c.nextID}

	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("encode %s params: %w", method, err)
		}

		req.Params = raw
	}

	err := c.out.Encode(&req)
	if err != nil {
		return nil, sendFailure(method, err)
	}

	for {
		in, readErr := c.readMessage(method)
		if readErr != nil {
			return nil, readErr
		}

		if in.Method == "" {
			return replyTo(&req, &in)
		}

		if note == nil {
			return nil, fmt.Errorf("read %s: %w", method, errMismatch)
		}

		err = note(in.Method, in.Params)
		if err != nil {
			return nil, err
		}
	}
}

// answerQuit answers a quit. gofi serve stops once the response is sent, and a gofi that runs its
// own TUI refuses, since its TUI quits it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *response: the response.
//   - connState: the state that stops gofi serve once the response is sent, or the one that keeps
//     answering requests when gofi runs its own TUI.
func (s *Server) answerQuit(req *request) (*response, connState) {
	if s.quit == nil {
		return failure(req.ID, &Error{Message: ownTUIMessage, Code: codeFailed}), connOpen
	}

	return success(req.ID, nil), connQuitting
}

// sendFailure returns the failure to send a message of method.
//
// A send that failed because the instance hung up matches [ErrClosed].
//
// Parameters:
//   - method: the method of the message.
//   - err: the write failure.
//
// Returns:
//   - error: the wrapped failure.
func sendFailure(method string, err error) error {
	if hungUp(err) {
		return fmt.Errorf("send %s: %w: %w", method, ErrClosed, err)
	}

	return fmt.Errorf("send %s: %w", method, err)
}

// replyTo returns the response a message from the server gives a request.
//
// Parameters:
//   - req: the request.
//   - in: the message, which is a response.
//
// Returns:
//   - *response: the response. It is the request's own or the server's failure to parse the
//     request.
//   - error: a mismatch for a response to another request.
func replyTo(req *request, in *incoming) (*response, error) {
	if in.ID != req.ID && (in.ID != unparsedID || in.Error == nil) {
		return nil, fmt.Errorf("read %s: %w", req.Method, errMismatch)
	}

	return &response{Error: in.Error, JSONRPC: jsonrpcVersion, Result: in.Result, ID: in.ID}, nil
}

// ignoreCanceled drops a failure caused by canceling ctx.
//
// Parameters:
//   - ctx: the context of the call.
//   - err: the failure.
//
// Returns:
//   - error: nil when ctx was canceled, or err.
func ignoreCanceled(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil //nolint:nilerr // Canceling ctx is how a caller ends the call, so its failure is expected.
	}

	return err
}
