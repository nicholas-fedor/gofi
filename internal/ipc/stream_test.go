// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTakeover plays a server's takeover.
//
// It refuses each attach with refuse, or accepts it when refuse is nil. Once it takes a connection,
// it sends the client two notifications, one with params and one without, and records the params of
// the attach and the first line the client sends.
type fakeTakeover struct {
	// refuse is the refusal of each attach, or nil to accept.
	refuse *Error
	// params receives the params of the attach it took.
	params chan string
	// sent receives the first line the client sent once taken over.
	sent chan string
}

// Accept returns the refusal.
//
// Returns:
//   - *Error: the refusal, or nil to accept.
func (f *fakeTakeover) Accept(json.RawMessage) *Error {
	return f.refuse
}

// Take records params, sends the two notifications, and records the client's next line.
//
// Parameters:
//   - params: the request's parameters.
//   - lines: reads the client's lines.
//   - note: sends a notification.
func (f *fakeTakeover) Take(
	_ context.Context, _ *net.UnixConn, params json.RawMessage, lines *bufio.Scanner,
	note func(method string, params any) error,
) {
	f.params <- string(params)

	_ = note("replaced", nil)
	_ = note("sized", map[string]int{"width": 1})

	if lines.Scan() {
		f.sent <- lines.Text()
	}
}

// serveTakeover runs a server with takeover on a Unix socket in a temporary folder until the test
// ends, and returns a greeted client of it.
//
// Parameters:
//   - t: the test.
//   - takeover: the takeover.
//
// Returns:
//   - *Client: the client.
func serveTakeover(t *testing.T, takeover Takeover) *Client {
	t.Helper()

	path := socketPath(t)
	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{Takeover: takeover, Quit: nil, Log: &log})

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestTakeOver covers an attach the server's takeover accepts.
//
// The takeover gets the params of the attach once the reply is sent. Each side's notifications
// cross as jsonrpc, method, and params in that order, with no params for a notification that has
// none. TakeOver returns once the server closes the connection. It also covers the attaches
// refused:
//   - by the takeover, whose refusal the client gets.
//   - over a connection that is not a Unix socket, which the client sends nothing on.
func TestTakeOver(t *testing.T) {
	t.Parallel()

	takeover := &fakeTakeover{refuse: nil, params: make(chan string, 1), sent: make(chan string, 1)}
	client := serveTakeover(t, takeover)
	require.True(t, client.HostsTerminals())

	var notes []string

	err := client.TakeOver(t.Context(), map[string]int{"width": 80}, time.Minute, func(
		_ *net.UnixConn, lines *bufio.Scanner, note func(method string, params any) error,
	) error {
		require.NoError(t, note("resize", map[string]int{"width": 100}))

		for lines.Scan() {
			notes = append(notes, lines.Text())
		}

		return nil
	})
	require.NoError(t, err)

	assert.JSONEq(t, `{"width":80}`, <-takeover.params)
	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","method":"replaced"}`, `{"jsonrpc":"2.0","method":"sized","params":{"width":1}}`,
	}, notes)
	assert.Equal(t, []string{`{"jsonrpc":"2.0","method":"resize","params":{"width":100}}`}, []string{<-takeover.sent},
		"the client's notification crosses as jsonrpc, method and params in that order")

	refusing := &fakeTakeover{refuse: &Error{Message: "no", Code: CodeInvalidParams}, params: nil, sent: nil}
	err = serveTakeover(t, refusing).TakeOver(t.Context(), nil, time.Minute, nil)

	var refused *Error

	require.ErrorAs(t, err, &refused)
	assert.Equal(t, Error{Message: "no", Code: CodeInvalidParams}, *refused)

	pipeClient, err := greet(t.Context(), serveOnPipe(t))
	require.NoError(t, err)
	require.ErrorIs(t, pipeClient.TakeOver(t.Context(), nil, time.Minute, nil), errNotUnix)
}

// TestTakeOverCanceled covers a client that is done with a connection. The server hears that nothing
// more comes and can still send. TakeOver returns without an error once the server closes the
// connection.
func TestTakeOverCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	takeover := &fakeTakeover{refuse: nil, params: make(chan string, 1), sent: make(chan string, 1)}

	left := false

	err := serveTakeover(t, takeover).TakeOver(ctx, nil, time.Minute, func(
		_ *net.UnixConn, lines *bufio.Scanner, _ func(method string, params any) error,
	) error {
		cancel()

		// The server closes the connection once its takeover returns, which its next read makes it do.
		for lines.Scan() {
			left = true
		}

		return errMismatch
	})
	require.NoError(t, err)
	assert.True(t, left, "what the server sends still arrives")
	assert.Empty(t, takeover.sent)
}

// TestTakeOverHeld covers a client that is done with a connection while it reads it, and a server that does
// not close it. The read ends once the server has had its time, and TakeOver says that the server may still
// use the terminal.
func TestTakeOverHeld(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	takeover := &fakeTakeover{refuse: nil, params: make(chan string), sent: make(chan string, 1)}

	// The takeover goes on, and so ends, once its params are read.
	defer func() { <-takeover.params }()

	err := serveTakeover(t, takeover).TakeOver(ctx, nil, 10*time.Millisecond, func(
		_ *net.UnixConn, lines *bufio.Scanner, _ func(method string, params any) error,
	) error {
		timer := time.AfterFunc(10*time.Millisecond, cancel)
		defer timer.Stop()

		assert.False(t, lines.Scan())

		return nil
	})
	require.ErrorIs(t, err, errHeld)
}

// TestAttachNotUnix covers a server with a takeover refusing an attach on a connection that is not
// a Unix socket, which cannot pass the terminal's descriptors. The takeover is not asked, and the
// connection keeps answering requests.
func TestAttachNotUnix(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()
	log := zerolog.Nop()
	takeover := &fakeTakeover{refuse: nil, params: make(chan string, 1), sent: make(chan string, 1)}
	srv := NewServer(&ServerOptions{Takeover: takeover, Quit: nil, Log: &log})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		wg.Wait()
	})

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":true},"id":1}`,
		`{"error":{"message":"attach needs a unix socket","code":-32602},"jsonrpc":"2.0","id":2}`,
		`{"error":{"message":"unknown method nothing","code":-32601},"jsonrpc":"2.0","id":3}`,
	}, exchange(t, client,
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":17}}`,
		`{"jsonrpc":"2.0","id":2,"method":"attach","params":{"size":{"width":80,"height":24}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"nothing"}`,
	))
	assert.Empty(t, takeover.params, "the takeover never took the connection")
}
