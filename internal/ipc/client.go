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
	"syscall"
	"time"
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

// incoming is one message from the server, as the client reads it: the response to a request, or
// a notification the server sends ahead of the response.
type incoming struct {
	// Error is set when the call failed.
	Error *Error `json:"error"`
	// Method names a notification, and is empty in a response.
	Method string `json:"method"`
	// Result holds the return value of a response.
	Result json.RawMessage `json:"result"`
	// Params holds what a notification carries.
	Params json.RawMessage `json:"params"`
	// ID is the ID of the request a response answers.
	ID int64 `json:"id"`
}

var (
	// ErrNotRunning is returned by [Dial] when no instance is listening.
	ErrNotRunning = errors.New("gofi is not running")
	// ErrClosed is returned when the instance hangs up, such as when it quits.
	ErrClosed = errors.New("connection closed")
	// errMismatch is returned for a response to another request.
	errMismatch = errors.New("response does not match the request")
)

// Dial connects to the instance listening at path and says hello. The instance must run as the
// same user, because the socket's directory can be in the temporary directory, which every user
// shares.
//
// Parameters:
//   - ctx: bounds connecting and the hello.
//   - path: the socket path.
//
// Returns:
//   - *Client: the connected client, which the caller closes.
//   - error: [ErrNotRunning] when nothing listens at path, which also matches [ErrPathTooLong]
//     for a path too long to bind, [ErrForeignPeer] for an instance of another user, or the
//     connect or hello failure.
func Dial(ctx context.Context, path string) (*Client, error) {
	if len(path) > maxSocketPath {
		// Nothing can listen at a path too long to bind.
		return nil, fmt.Errorf("%w: %w: %s", ErrNotRunning, ErrPathTooLong, path)
	}

	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "unix", path)

	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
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

	return greet(ctx, conn)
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

	err := client.call(ctx, methodHello, helloParams{Proto: ProtoVersion}, &hello)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("hello: %w", err), conn.Close())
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

// Follow calls fn with the playback state now and after every change, until ctx is canceled,
// fn fails or the instance hangs up. A change of position alone arrives at most once a second.
// The connection serves nothing else afterwards.
//
// Parameters:
//   - ctx: bounds the stream. Canceling it closes the connection.
//   - fn: receives each state.
//
// Returns:
//   - error: nil when ctx was canceled, the failure of fn, [ErrClosed] when the instance hung
//     up, or the transport failure.
func (c *Client) Follow(ctx context.Context, fn func(st *Status) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	defer stop()

	err := c.conn.SetDeadline(time.Time{})
	if err != nil {
		return errors.Join(fmt.Errorf("set deadline: %w", err), context.Cause(ctx))
	}

	resp, err := c.roundTrip(methodSubscribe, nil, nil)
	if err != nil {
		return ignoreCanceled(ctx, err)
	}

	if resp.Error != nil {
		return resp.Error
	}

	for c.lines.Scan() {
		var note notification

		err = json.Unmarshal(c.lines.Bytes(), &note)
		if err != nil || note.Method != methodState || note.Params == nil {
			return fmt.Errorf("follow: %w", errMismatch)
		}

		err = fn(note.Params)
		if err != nil {
			return err
		}
	}

	scanErr := c.lines.Err()
	if scanErr == nil {
		return ignoreCanceled(ctx, fmt.Errorf("follow: %w", ErrClosed))
	}

	return ignoreCanceled(ctx, fmt.Errorf("follow: %w: %w", ErrClosed, scanErr))
}

// HostsTerminals reports whether the server runs a TUI on the terminals that attach, as gofi serve
// does, so [Client.Attach] can hand it one.
//
// Returns:
//   - bool: whether the server hosts terminals.
func (c *Client) HostsTerminals() bool {
	return c.hostsTerminals
}

// call sends one request and decodes its response into result.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection.
//   - method: the method name.
//   - params: the arguments, or nil.
//   - result: where the result is decoded, or nil to ignore it.
//
// Returns:
//   - error: an [*Error] from the server, or the transport failure.
func (c *Client) call(ctx context.Context, method string, params, result any) error {
	return c.callNoted(ctx, method, params, result, nil)
}

// callNoted sends one request, hands each notification the server sends ahead of the response
// to note, and decodes the response into result.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection.
//   - method: the method name.
//   - params: the arguments, or nil.
//   - result: where the result is decoded, or nil to ignore it.
//   - note: receives each notification's method and params, or is nil for a method that sends
//     none, which then fails the call.
//
// Returns:
//   - error: an [*Error] from the server, the failure of note, or the transport failure.
func (c *Client) callNoted(
	ctx context.Context, method string, params, result any, note func(method string, params json.RawMessage) error,
) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Canceling a call closes the connection, because its reply could still arrive later.
	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	defer stop()

	// A call without a deadline must not inherit the deadline of an earlier call.
	deadline, _ := ctx.Deadline()

	err := c.conn.SetDeadline(deadline)
	if err != nil {
		return errors.Join(fmt.Errorf("set deadline: %w", err), context.Cause(ctx))
	}

	resp, err := c.roundTrip(method, params, note)
	if err != nil {
		return errors.Join(err, context.Cause(ctx))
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

// roundTrip writes one request and reads its response, handing the notifications the server
// sends ahead of it to note.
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
		return nil, fmt.Errorf("send %s: %w", method, err)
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

// replyTo returns the response a message from the server gives a request.
//
// Parameters:
//   - req: the request.
//   - in: the message, a response.
//
// Returns:
//   - *response: the response.
//   - error: [errMismatch] for a response to another request.
func replyTo(req *request, in *incoming) (*response, error) {
	if in.ID != req.ID && in.Error == nil {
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
