// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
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
	// Sum is the sum.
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
	// ticks sends three ticks, then waits for the client to hang up, or ends at once.
	ticks = Subscription[tick]{Name: "ticks", Note: "tick"}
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

// serveMethods runs a server with the test methods for one in-memory connection and returns the
// client end. The server stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - feed: the feed of the ticks subscription.
//
// Returns:
//   - net.Conn: the client end of the connection.
func serveMethods(t *testing.T, feed Feed) net.Conn {
	t.Helper()

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Player: nil, Settings: mocks.NewMockConfigurer(t),
		Keeper: mocks.NewMockKeeper(t), Podcasts: nil, Log: &log,
	})

	Register(srv, pingMethod, func(context.Context, None) (None, error) { return None{}, nil })
	Register(srv, addMethod, func(_ context.Context, params addParams) (sumResult, error) {
		return sumResult{Sum: params.A + params.B}, nil
	})
	Register(srv, refuseMethod, func(context.Context, None) (None, error) { return None{}, refusal("no such thing") })
	Register(srv, failMethod, func(context.Context, None) (None, error) { return None{}, errRefused })
	srv.Subscribe(ticks.Name, ticks.Note, feed)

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

// threeTicks sends three ticks, then ends once ctx does when wait is set, or at once.
//
// Parameters:
//   - wait: whether the feed waits for ctx after the ticks.
//
// Returns:
//   - Feed: the feed.
func threeTicks(wait bool) Feed {
	return func(ctx context.Context, send func(params any) error) error {
		for n := 1; n <= 3; n++ {
			err := send(tick{N: n})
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

// TestRegister covers the wire form of registered methods: an unknown method, params that do not
// decode, a typed result, a method of no params and no result, a refusal, which is the caller's
// mistake, and a failure in the server, none of which closes the connection.
func TestRegister(t *testing.T) {
	t.Parallel()

	got := exchange(t, serveMethods(t, threeTicks(true)),
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":13}}`,
		`{"jsonrpc":"2.0","id":2,"method":"dance"}`,
		`{"jsonrpc":"2.0","id":3,"method":"add","params":{"a":"one"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"add","params":{"a":1,"b":2}}`,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":6,"method":"refuse"}`,
		`{"jsonrpc":"2.0","id":7,"method":"fail"}`,
	)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":13,"hostsTerminals":false},"id":1}`,
		`{"error":{"message":"unknown method dance","code":-32601},"jsonrpc":"2.0","id":2}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":3}`,
		`{"jsonrpc":"2.0","result":{"sum":3},"id":4}`,
		`{"jsonrpc":"2.0","result":null,"id":5}`,
		`{"error":{"message":"no such thing","code":-32602},"jsonrpc":"2.0","id":6}`,
		`{"error":{"message":"refused","code":1},"jsonrpc":"2.0","id":7}`,
	}, got)
}

// TestCall covers a call decoding its typed result, a call of no params and no result, and the
// server's failures arriving as an [*Error] with their codes.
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
	assert.Equal(t, &Error{Message: "refused", Code: CodeFailed}, err)
}

// TestFail covers a handler's failure as the server answers it: a refusal, wrapped or not, as it
// is, and any other failure under what the call was doing.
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
