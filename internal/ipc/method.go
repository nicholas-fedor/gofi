// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Method names a method of the protocol whose params are P and whose result is R. A domain
// declares each of its methods once, and both the handler it registers and its callers name it.
type Method[P, R any] struct {
	// Name is the method's name on the wire, such as queue.add.
	Name string
}

// Subscription names a method that turns its connection into a stream of notifications, each
// named Note and carrying an N.
type Subscription[N any] struct {
	// Name is the method a client calls to subscribe, such as subscribe.
	Name string
	// Note is the name of each notification, such as state.
	Note string
}

// StreamMethod names a method that sends notifications before its result R. Each notification is
// named Note and carries an N. A scan of the music folders sends its progress this way.
type StreamMethod[P, N, R any] struct {
	// Name is the method's name on the wire, such as local.scan.
	Name string
	// Note is the name of each notification, such as local.progress.
	Note string
}

// subscription is the feed of a subscription and the name of its notifications.
type subscription struct {
	// feed sends the notifications.
	feed Feed
	// note names each notification.
	note string
}

// None is the params or the result of a method that takes or gives nothing. A call sends no
// params for it, and a handler answers it with no result.
type None struct{}

// Handler runs a method with its decoded params.
type Handler[P, R any] func(ctx context.Context, params P) (R, error)

// RawHandler runs a method with its params as they arrived.
type RawHandler func(ctx context.Context, params json.RawMessage) (any, error)

// RawStreamer runs a method with its params as they arrived, sending each whole notification
// through notify before it returns its result.
type RawStreamer func(ctx context.Context, params json.RawMessage, notify func(note any) error) (any, error)

// Feed runs on a connection that subscribed and sends each notification through send. It runs
// until ctx ends or a send fails.
type Feed func(ctx context.Context, send func(params any) error) error

// Registrar takes the handler of each method and the feed of each subscription, as [*Server]
// does. It has no mock, since a mock of it would import this package back.
//
//mockery:generate: false
type Registrar interface {
	// Handle takes the handler of the method name.
	Handle(name string, run RawHandler)
	// Subscribe takes the feed of the subscription name, whose notifications are named note.
	Subscribe(name, note string, feed Feed)
	// Stream takes the streamer of the method name, which sends notifications before its result.
	Stream(name string, run RawStreamer)
}

// Refusal is a failure that is the caller's mistake, such as a name nothing has. The server
// answers it with [CodeInvalidParams] and its own message, where any other failure is
// [CodeFailed]. Domain errors implement it, so it has no mock.
//
//mockery:generate: false
type Refusal interface {
	error
	// Refusal marks the failure as the caller's mistake.
	Refusal()
}

// The server takes the handlers and feeds of the methods.
var _ Registrar = (*Server)(nil)

// Handle takes the handler of a method, as [Register] gives it.
//
// Parameters:
//   - name: the method's name.
//   - run: the handler.
func (s *Server) Handle(name string, run RawHandler) {
	s.methods[name] = run
}

// Subscribe takes the feed of a subscription. A client that calls name gets a response. Then it
// gets the notifications named note the feed sends, until it hangs up.
//
// Parameters:
//   - name: the subscription's method name.
//   - note: the name of each notification.
//   - feed: sends the notifications.
func (s *Server) Subscribe(name, note string, feed Feed) {
	s.feeds[name] = subscription{feed: feed, note: note}
}

// Stream takes the streamer of a method, as [RegisterStream] gives it.
//
// Parameters:
//   - name: the method's name.
//   - run: the streamer.
func (s *Server) Stream(name string, run RawStreamer) {
	s.streams[name] = run
}

// Register gives reg the handler of a method. Params that do not decode into P are refused with
// [CodeInvalidParams].
//
// Parameters:
//   - reg: the registrar, usually the server.
//   - m: the method.
//   - run: the handler.
func Register[P, R any](reg Registrar, m Method[P, R], run Handler[P, R]) {
	reg.Handle(m.Name, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P

		if _, none := any(params).(None); !none {
			err := json.Unmarshal(raw, &params)
			if err != nil {
				return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
			}
		}

		result, err := run(ctx, params)
		if err != nil {
			return nil, err
		}

		if _, none := any(result).(None); none {
			return nil, nil //nolint:nilnil // A method of no result answers null, which a nil result encodes.
		}

		return result, nil
	})
}

// RegisterStream gives reg the streamer of a method that sends notifications before its result.
// Params that do not decode into Params are refused with [CodeInvalidParams]. Each notification run
// hands notify goes out named as the method's notes are.
//
// Parameters:
//   - reg: the registrar, usually the server.
//   - method: the method.
//   - run: the streamer. It hands each notification to notify, whose failure means the client
//     cannot hear it.
func RegisterStream[Params, Note, Result any](
	reg Registrar, method StreamMethod[Params, Note, Result],
	run func(ctx context.Context, params Params, notify func(note Note) error) (Result, error),
) {
	reg.Stream(method.Name, func(ctx context.Context, raw json.RawMessage, notify func(note any) error) (any, error) {
		var params Params

		if _, none := any(params).(None); !none {
			err := json.Unmarshal(raw, &params)
			if err != nil {
				return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
			}
		}

		result, err := run(ctx, params, func(note Note) error {
			encoded, encodeErr := json.Marshal(note)
			if encodeErr != nil {
				return fmt.Errorf("encode %s: %w", method.Note, encodeErr)
			}

			return notify(streamNote{JSONRPC: jsonrpcVersion, Method: method.Note, Params: encoded})
		})
		if err != nil {
			return nil, err
		}

		if _, none := any(result).(None); none {
			return nil, nil //nolint:nilnil // A method of no result answers null, which a nil result encodes.
		}

		return result, nil
	})
}

// Call calls a method and decodes its result.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection.
//   - client: the client.
//   - method: the method.
//   - params: the arguments, which a method of [None] params sends none of.
//
// Returns:
//   - Result: the result.
//   - error: an [*Error] from the server, or the transport failure.
//
//nolint:ireturn // Result is the concrete type the method names, not an interface.
func Call[Params, Result any](
	ctx context.Context, client *Client, method Method[Params, Result], params Params,
) (Result, error) {
	var (
		result Result
		send   any = params
		into   any = &result
	)

	if _, none := send.(None); none {
		send = nil
	}

	if _, none := any(result).(None); none {
		into = nil
	}

	err := client.call(ctx, method.Name, send, into)
	if err != nil {
		var zero Result

		return zero, err
	}

	return result, nil
}

// CallStream calls a method that sends notifications before its result and decodes the result.
// It hands each notification to note.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection, which stops the method.
//   - client: the client.
//   - method: the method.
//   - params: the arguments, which a method of [None] params sends none of.
//   - note: receives each notification, and fails the call when it fails.
//
// Returns:
//   - Result: the result.
//   - error: an [*Error] from the server, errMismatch for a notification of another name, the
//     failure of note or of a notification that does not decode, or the transport failure.
//
//nolint:ireturn // Result is the concrete type the method names, not an interface.
func CallStream[Params, Note, Result any](
	ctx context.Context, client *Client, method StreamMethod[Params, Note, Result], params Params,
	note func(note Note) error,
) (Result, error) {
	var (
		result Result
		send   any = params
		into   any = &result
	)

	if _, none := send.(None); none {
		send = nil
	}

	if _, none := any(result).(None); none {
		into = nil
	}

	err := client.callNoted(ctx, method.Name, send, into, func(name string, raw json.RawMessage) error {
		if name != method.Note {
			return fmt.Errorf("read %s: %w", method.Name, errMismatch)
		}

		var at Note

		decodeErr := json.Unmarshal(raw, &at)
		if decodeErr != nil {
			return fmt.Errorf("decode %s: %w", method.Note, decodeErr)
		}

		return note(at)
	})
	if err != nil {
		var zero Result

		return zero, err
	}

	return result, nil
}

// Fail returns a handler's failure as the server answers it best. A [Refusal] stays as it is, so
// the caller reads its own message as its mistake. Any other failure is wrapped with what the
// call was doing.
//
// Parameters:
//   - action: what the call was doing, such as add station.
//   - err: the failure.
//
// Returns:
//   - error: err itself for a refusal, or err wrapped with action.
func Fail(action string, err error) error {
	if _, refused := errors.AsType[Refusal](err); refused {
		return err
	}

	return fmt.Errorf("%s: %w", action, err)
}

// Follow subscribes and calls fn with each notification. It ends when ctx is canceled or fn
// fails. It also ends when the instance hangs up. The connection serves nothing else afterwards.
//
// Parameters:
//   - ctx: bounds the stream. Canceling it closes the connection.
//   - client: the client.
//   - sub: the subscription.
//   - fn: receives each notification's params.
//
// Returns:
//   - error: nil when ctx was canceled, the failure of fn, [ErrClosed] when the instance hung
//     up, or the transport failure.
func Follow[Note any](ctx context.Context, client *Client, sub Subscription[Note], fn func(note *Note) error) error {
	client.mu.Lock()
	defer client.mu.Unlock()

	stop := context.AfterFunc(ctx, func() { _ = client.conn.Close() })
	defer stop()

	err := client.conn.SetDeadline(time.Time{})
	if err != nil {
		return errors.Join(fmt.Errorf("set deadline: %w", err), context.Cause(ctx))
	}

	resp, err := client.roundTrip(sub.Name, nil, nil)
	if err != nil {
		return ignoreCanceled(ctx, err)
	}

	if resp.Error != nil {
		return resp.Error
	}

	for client.lines.Scan() {
		note, decodeErr := decodeNote[Note](client.lines.Bytes(), sub.Note)
		if decodeErr != nil {
			return decodeErr
		}

		err = fn(&note)
		if err != nil {
			return err
		}
	}

	scanErr := client.lines.Err()
	if scanErr == nil {
		return ignoreCanceled(ctx, fmt.Errorf("follow: %w", ErrClosed))
	}

	return ignoreCanceled(ctx, fmt.Errorf("follow: %w: %w", ErrClosed, scanErr))
}

// decodeNote reads one notification of a subscription.
//
// Parameters:
//   - line: the raw message.
//   - name: the name the subscription's notifications carry.
//
// Returns:
//   - Note: what the notification carries.
//   - error: errMismatch for a message that is no notification of the subscription.
//
//nolint:ireturn // Note is the concrete type the subscription names, not an interface.
func decodeNote[Note any](line []byte, name string) (Note, error) {
	var (
		in   incoming
		note Note
	)

	err := json.Unmarshal(line, &in)
	if err != nil || in.Method != name || len(in.Params) == 0 || string(in.Params) == "null" {
		return note, fmt.Errorf("follow: %w", errMismatch)
	}

	err = json.Unmarshal(in.Params, &note)
	if err != nil {
		return note, fmt.Errorf("follow: %w", errMismatch)
	}

	return note, nil
}
