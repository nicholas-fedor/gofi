// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addParams are the params of the test method that adds two numbers.
type addParams struct {
	// A is one number.
	A int `json:"a"`
	// B is the other.
	B int `json:"b"`
}

// sumResult is the result of the test method that adds two numbers.
type sumResult struct {
	// Sum is the two numbers added.
	Sum int `json:"sum"`
}

// tick is the notification of the test subscription.
type tick struct {
	// N counts the notifications.
	N int `json:"n"`
}

// refusal is a failure that is the caller's mistake.
type refusal string

// The test methods and subscription.
var (
	// addMethod adds two numbers.
	addMethod = Method[addParams, sumResult]{Name: "add"}
	// refuseMethod fails as the caller's mistake.
	refuseMethod = Method[None, None]{Name: "refuse"}
	// failMethod fails in the server.
	failMethod = Method[None, None]{Name: "fail"}
	// ticks sends three ticks. Then it waits for the client to hang up, or ends at once.
	ticks = Subscription[tick]{Name: "ticks", Note: "tick"}
	// countMethod sends a tick for each number up to A and then returns A, refusing a negative A.
	countMethod = StreamMethod[addParams, tick, sumResult]{Name: "count", Note: "tick"}
)

// Error returns the refusal's text.
//
// Returns:
//   - string: the text.
func (r refusal) Error() string {
	return string(r)
}

// Refusal marks the failure as the caller's mistake.
func (refusal) Refusal() {}

// serveMethods runs a server with the test methods for one in-memory connection until the test
// ends, and returns the client end.
//
// Parameters:
//   - t: the test.
//   - feed: the feed of the ticks subscription.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveMethods(t *testing.T, feed func(ctx context.Context, send func(note *tick) error) error) net.Conn {
	t.Helper()

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Log: &log,
	})

	Register(srv, pingMethod, func(context.Context, None) (None, error) { return None{}, nil })
	Register(srv, addMethod, func(_ context.Context, params addParams) (sumResult, error) {
		return sumResult{Sum: params.A + params.B}, nil
	})
	Register(srv, refuseMethod, func(context.Context, None) (None, error) { return None{}, refusal("no such thing") })
	Register(srv, failMethod, func(context.Context, None) (None, error) { return None{}, errRefused })
	RegisterFeed(srv, ticks, feed)
	RegisterStream(srv, countMethod,
		func(_ context.Context, params addParams, notify func(note tick) error) (sumResult, error) {
			if params.A < 0 {
				return sumResult{}, refusal("no negative counts")
			}

			for n := 1; n <= params.A; n++ {
				err := notify(tick{N: n})
				if err != nil {
					return sumResult{}, err
				}
			}

			return sumResult{Sum: params.A}, nil
		})

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		wg.Wait()
	})

	return client
}

// threeTicks sends three ticks. Then it ends once ctx does when wait is set, or at once.
//
// Parameters:
//   - wait: whether the feed waits for ctx after the ticks.
//
// Returns:
//   - func(context.Context, func(*tick) error) error: the feed.
func threeTicks(wait bool) func(ctx context.Context, send func(note *tick) error) error {
	return func(ctx context.Context, send func(note *tick) error) error {
		for n := 1; n <= 3; n++ {
			err := send(&tick{N: n})
			if err != nil {
				return err
			}
		}

		if wait {
			<-ctx.Done()
		}

		return nil
	}
}

// TestRegister covers the wire form of registered methods. Each of these cases leaves the
// connection open:
//   - an unknown method.
//   - params that do not decode.
//   - a typed result.
//   - a method of no params and no result.
//   - a refusal that is the caller's mistake.
//   - a failure in the server.
func TestRegister(t *testing.T) {
	t.Parallel()

	got := exchange(t, serveMethods(t, threeTicks(true)),
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":17}}`,
		`{"jsonrpc":"2.0","id":2,"method":"dance"}`,
		`{"jsonrpc":"2.0","id":3,"method":"add","params":{"a":"one"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"add","params":{"a":1,"b":2}}`,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":6,"method":"refuse"}`,
		`{"jsonrpc":"2.0","id":7,"method":"fail"}`,
	)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":17,"hostsTerminals":false},"id":1}`,
		`{"error":{"message":"unknown method dance","code":-32601},"jsonrpc":"2.0","id":2}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":3}`,
		`{"jsonrpc":"2.0","result":{"sum":3},"id":4}`,
		`{"jsonrpc":"2.0","result":null,"id":5}`,
		`{"error":{"message":"no such thing","code":-32602},"jsonrpc":"2.0","id":6}`,
		`{"error":{"message":"refused","code":1},"jsonrpc":"2.0","id":7}`,
	}, got)
}

// TestCall covers these calls:
//   - a call decoding its typed result.
//   - a call of no params and no result.
//   - the server's failures arriving as an [*Error] with their codes.
func TestCall(t *testing.T) {
	t.Parallel()

	client, err := greet(t.Context(), serveMethods(t, threeTicks(true)))
	require.NoError(t, err)

	sum, err := Call(t.Context(), client, addMethod, addParams{A: 2, B: 3})
	require.NoError(t, err)
	assert.Equal(t, sumResult{Sum: 5}, sum)

	_, err = Call(t.Context(), client, pingMethod, None{})
	require.NoError(t, err)

	_, err = Call(t.Context(), client, refuseMethod, None{})
	assert.Equal(t, &Error{Message: "no such thing", Code: CodeInvalidParams}, err)

	_, err = Call(t.Context(), client, failMethod, None{})
	assert.Equal(t, &Error{Message: "refused", Code: codeFailed}, err)
}

// TestRegisterStream covers the wire form of a method that sends notifications before its
// result. Each note is named as the method's notes are and goes ahead of the result. Params that
// do not decode are refused without a note.
func TestRegisterStream(t *testing.T) {
	t.Parallel()

	conn := serveMethods(t, threeTicks(true))
	reader := bufio.NewScanner(conn)

	read := func(line string, n int) []string {
		_, err := conn.Write([]byte(line + "\n"))
		require.NoError(t, err)

		got := make([]string, 0, n)
		for range n {
			require.True(t, reader.Scan())

			got = append(got, reader.Text())
		}

		return got
	}

	read(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":17}}`, 1)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","method":"tick","params":{"n":1}}`,
		`{"jsonrpc":"2.0","method":"tick","params":{"n":2}}`,
		`{"jsonrpc":"2.0","result":{"sum":2},"id":2}`,
	}, read(`{"jsonrpc":"2.0","id":2,"method":"count","params":{"a":2,"b":0}}`, 3))
	assert.Equal(t, []string{`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":3}`},
		read(`{"jsonrpc":"2.0","id":3,"method":"count","params":{"a":"two"}}`, 1))
}

// TestCallStream covers these calls:
//   - a call handing each notification to its callback before decoding the result.
//   - a refusal arriving as an [*Error] with its code.
//   - the callback's failure failing the call.
func TestCallStream(t *testing.T) {
	t.Parallel()

	client, err := greet(t.Context(), serveMethods(t, threeTicks(true)))
	require.NoError(t, err)

	var got []int

	sum, err := CallStream(t.Context(), client, countMethod, addParams{A: 3, B: 0}, func(note tick) error {
		got = append(got, note.N)

		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, sumResult{Sum: 3}, sum)
	assert.Equal(t, []int{1, 2, 3}, got)

	_, err = CallStream(t.Context(), client, countMethod, addParams{A: -1, B: 0}, func(tick) error { return nil })
	assert.Equal(t, &Error{Message: "no negative counts", Code: CodeInvalidParams}, err)

	other, err := greet(t.Context(), serveMethods(t, threeTicks(true)))
	require.NoError(t, err)

	_, err = CallStream(t.Context(), other, countMethod, addParams{A: 1, B: 0}, func(tick) error { return errRefused })
	require.ErrorIs(t, err, errRefused)
}

// TestCallNotes covers a call that receives a notification it did not ask for and a streaming call
// that receives one of another name, both of which fail as a mismatch. It also covers a
// notification that does not decode.
func TestCallNotes(t *testing.T) {
	t.Parallel()

	// tests lists each call with the line the server writes ahead of any response.
	tests := []struct {
		// call makes the call.
		call func(ctx context.Context, client *Client) error
		// name names the case.
		name string
		// note is the raw notification.
		note string
		// want is the error the call wraps, or nil for any error.
		want error
	}{
		{
			name: "plain call", note: `{"jsonrpc":"2.0","method":"tick","params":{"n":1}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := Call(ctx, client, pingMethod, None{})

				return err
			},
			want: errMismatch,
		},
		{
			name: "other note", note: `{"jsonrpc":"2.0","method":"state","params":{}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := CallStream(ctx, client, countMethod, addParams{A: 1, B: 0}, func(tick) error { return nil })

				return err
			},
			want: errMismatch,
		},
		{
			name: "bad note", note: `{"jsonrpc":"2.0","method":"tick","params":{"n":"x"}}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := CallStream(ctx, client, countMethod, addParams{A: 1, B: 0}, func(tick) error { return nil })

				return err
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, conn := net.Pipe()

			go greetOnly(server, tt.note)

			client, err := greet(t.Context(), conn)
			require.NoError(t, err)

			err = tt.call(t.Context(), client)
			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)

				return
			}

			require.Error(t, err)
			assert.Contains(t, err.Error(), "decode tick")
		})
	}
}

// TestFail covers a handler's failure as the server answers it. A refusal, wrapped or not, stays as
// it is. Any other failure is wrapped with what the call was doing.
func TestFail(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf("%w: FIP", refusal("no such station"))
	assert.Equal(t, wrapped, Fail("remove station", wrapped))

	err := Fail("remove station", errRefused)
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, "remove station: refused", err.Error())
}

// TestFollow covers a subscription delivering each notification of its feed, and ending as the
// instance hanging up once the feed ends.
func TestFollow(t *testing.T) {
	t.Parallel()

	client, err := greet(t.Context(), serveMethods(t, threeTicks(false)))
	require.NoError(t, err)

	var got []int

	err = Follow(t.Context(), client, ticks, func(note *tick) error {
		got = append(got, note.N)

		return nil
	})
	require.ErrorIs(t, err, ErrClosed)
	assert.Equal(t, []int{1, 2, 3}, got)
}

// TestFollowEnds covers Follow returning the callback's failure, and nothing when its context is
// canceled.
func TestFollowEnds(t *testing.T) {
	t.Parallel()

	errStop := errors.New("stop following")

	for _, cancelIt := range []bool{false, true} {
		client, err := greet(t.Context(), serveMethods(t, threeTicks(true)))
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())

		err = Follow(ctx, client, ticks, func(*tick) error {
			if cancelIt {
				cancel()

				return nil
			}

			return errStop
		})

		cancel()

		if cancelIt {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, errStop)
		}
	}
}

// TestFollowMismatch covers a stream whose message is no notification of the subscription.
func TestFollowMismatch(t *testing.T) {
	t.Parallel()

	for _, note := range []string{
		`{"jsonrpc":"2.0","method":"other","params":{"n":1}}`,
		`{"jsonrpc":"2.0","method":"tick","params":null}`,
		`{"jsonrpc":"2.0","method":"tick","params":{"n":"one"}}`,
	} {
		server, conn := net.Pipe()

		go greetOnly(server, `{"jsonrpc":"2.0","result":null,"id":2}`, note)

		client, err := greet(t.Context(), conn)
		require.NoError(t, err)

		err = Follow(t.Context(), client, ticks, func(*tick) error { return nil })
		require.ErrorIs(t, err, errMismatch, note)
	}
}
