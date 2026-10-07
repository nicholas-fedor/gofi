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

	"github.com/nicholas-fedor/gofi/internal/playback"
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
}

var (
	// ErrNotRunning is returned by [Dial] when no instance is listening.
	ErrNotRunning = errors.New("gofi is not running")
	// ErrClosed is returned when the instance hangs up, such as when it quits.
	ErrClosed = errors.New("connection closed")
	// errMismatch is returned for a response to another request.
	errMismatch = errors.New("response does not match the request")
)

// Dial connects to the instance listening at path and says hello.
//
// Parameters:
//   - ctx: bounds connecting and the hello.
//   - path: the socket path.
//
// Returns:
//   - *Client: the connected client, which the caller closes.
//   - error: [ErrNotRunning] when nothing listens at path, [ErrPathTooLong], or the connect or
//     hello failure.
func Dial(ctx context.Context, path string) (*Client, error) {
	if len(path) > maxSocketPath {
		return nil, fmt.Errorf("%w: %s", ErrPathTooLong, path)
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

	client := &Client{conn: conn, lines: lines, out: json.NewEncoder(conn), mu: sync.Mutex{}, nextID: 0}

	err := client.call(ctx, methodHello, helloParams{Proto: ProtoVersion}, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("hello: %w", err), conn.Close())
	}

	return client, nil
}

// Add appends files to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - paths: absolute file paths.
//
// Returns:
//   - error: the call failure.
func (c *Client) Add(ctx context.Context, paths []string) error {
	return c.call(ctx, methodQueueAdd, pathsParams{Paths: paths, Start: 0}, nil)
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

	resp, err := c.roundTrip(methodSubscribe, nil)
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

// Jump plays the queue entry with id.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//
// Returns:
//   - error: the call failure.
func (c *Client) Jump(ctx context.Context, id uint64) error {
	return c.call(ctx, methodQueueJump, idParams{ID: id}, nil)
}

// Next skips to the next entry.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Next(ctx context.Context) error {
	return c.call(ctx, methodNext, nil, nil)
}

// Pause pauses output.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Pause(ctx context.Context) error {
	return c.call(ctx, methodPause, nil, nil)
}

// Play replaces the queue with files and plays the one at start.
//
// Parameters:
//   - ctx: bounds the call.
//   - paths: absolute file paths.
//   - start: the index of the path to play first.
//
// Returns:
//   - error: the call failure.
func (c *Client) Play(ctx context.Context, paths []string, start int) error {
	return c.call(ctx, methodPlay, pathsParams{Paths: paths, Start: start}, nil)
}

// PlayStation replaces the queue with a radio station and plays it.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station name.
//
// Returns:
//   - error: the call failure.
func (c *Client) PlayStation(ctx context.Context, name string) error {
	return c.call(ctx, methodRadioPlay, stationParams{Name: name}, nil)
}

// Prev restarts the current entry or goes back one.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Prev(ctx context.Context) error {
	return c.call(ctx, methodPrev, nil, nil)
}

// Remove deletes the queue entry with id.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//
// Returns:
//   - error: the call failure.
func (c *Client) Remove(ctx context.Context, id uint64) error {
	return c.call(ctx, methodQueueRemove, idParams{ID: id}, nil)
}

// Resume resumes output, or starts the queue when stopped.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Resume(ctx context.Context) error {
	return c.call(ctx, methodResume, nil, nil)
}

// Seek moves the position of the current entry.
//
// Parameters:
//   - ctx: bounds the call.
//   - pos: the target position.
//
// Returns:
//   - error: the call failure.
func (c *Client) Seek(ctx context.Context, pos time.Duration) error {
	return c.call(ctx, methodSeek, seekParams{PositionMs: pos.Milliseconds()}, nil)
}

// SetRepeat sets the repeat mode.
//
// Parameters:
//   - ctx: bounds the call.
//   - mode: the repeat mode.
//
// Returns:
//   - error: the call failure.
func (c *Client) SetRepeat(ctx context.Context, mode playback.Repeat) error {
	return c.call(ctx, methodRepeat, repeatParams{Mode: mode.String()}, nil)
}

// SetShuffle turns shuffle on or off.
//
// Parameters:
//   - ctx: bounds the call.
//   - on: whether shuffle is on.
//
// Returns:
//   - error: the call failure.
func (c *Client) SetShuffle(ctx context.Context, on bool) error {
	return c.call(ctx, methodShuffle, shuffleParams{On: on}, nil)
}

// SetVolume sets the volume.
//
// Parameters:
//   - ctx: bounds the call.
//   - volume: the gain from 0 to 1.
//
// Returns:
//   - error: the call failure.
func (c *Client) SetVolume(ctx context.Context, volume float64) error {
	return c.call(ctx, methodVolume, volumeParams{Volume: volume}, nil)
}

// Status returns the playback state.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Status: the state.
//   - error: the call failure.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var st Status

	err := c.call(ctx, methodStatus, nil, &st)
	if err != nil {
		return Status{}, err
	}

	return st, nil
}

// Stop stops output and keeps the queue.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Stop(ctx context.Context) error {
	return c.call(ctx, methodStop, nil, nil)
}

// Toggle pauses or resumes.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Toggle(ctx context.Context) error {
	return c.call(ctx, methodToggle, nil, nil)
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

	resp, err := c.roundTrip(method, params)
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

// roundTrip writes one request and reads its response.
//
// Parameters:
//   - method: the method name.
//   - params: the arguments, or nil.
//
// Returns:
//   - *response: the response.
//   - error: the transport failure.
func (c *Client) roundTrip(method string, params any) (*response, error) {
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

	if !c.lines.Scan() {
		err = c.lines.Err()
		if err == nil {
			err = io.ErrUnexpectedEOF
		}

		return nil, fmt.Errorf("read %s: %w: %w", method, ErrClosed, err)
	}

	var resp response

	err = json.Unmarshal(c.lines.Bytes(), &resp)
	if err != nil {
		return nil, fmt.Errorf("decode %s response: %w", method, err)
	}

	if resp.ID != req.ID && resp.Error == nil {
		return nil, fmt.Errorf("read %s: %w", method, errMismatch)
	}

	return &resp, nil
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
