// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// handlers returns the handler of every method after hello.
//
// Returns:
//   - map[string]handler: the handlers by method name.
func (s *Server) handlers() map[string]handler {
	methods := map[string]handler{
		methodStatus:         s.status,
		methodToggle:         plain(s.ctrl.Toggle),
		methodPause:          plain(s.ctrl.Pause),
		methodResume:         plain(s.ctrl.Resume),
		methodStop:           plain(s.ctrl.Stop),
		methodNext:           plain(s.ctrl.Next),
		methodPrev:           plain(s.ctrl.Prev),
		methodSeek:           withParams(s.seek),
		methodVolume:         withParams(s.volume),
		methodRepeat:         withParams(s.repeat),
		methodShuffle:        withParams(s.shuffle),
		methodPlay:           withParams(s.play),
		methodPlayLinks:      withParams(s.playLinks),
		methodQueueAdd:       withParams(s.add),
		methodQueueList:      s.queueList,
		methodQueueRemove:    withParams(s.remove),
		methodQueueJump:      withParams(s.jump),
		methodQueueMove:      withParams(s.move),
		methodQueueClear:     plain(s.ctrl.Clear),
		methodQueueReshuffle: plain(s.ctrl.Reshuffle),
		methodRadioPlay:      withParams(s.playStation),
	}

	maps.Copy(methods, s.configHandlers())
	maps.Copy(methods, s.sourceHandlers())
	maps.Copy(methods, s.stationHandlers())

	return methods
}

// add appends the files to the queue.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the paths.
//
// Returns:
//   - error: the resolve or controller failure.
func (s *Server) add(ctx context.Context, params pathsParams) error {
	items, err := s.resolve(ctx, params.Paths)
	if err != nil {
		return err
	}

	return failed("add to queue", s.ctrl.Add(ctx, items))
}

// play replaces the queue with the files and plays the one at params.Start, once it opens, as
// playItems waits for.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the paths and the start index.
//
// Returns:
//   - error: the resolve or controller failure, or why nothing opened.
func (s *Server) play(ctx context.Context, params pathsParams) error {
	if params.Start < 0 || params.Start >= len(params.Paths) {
		return &Error{Message: "start is outside the paths", Code: CodeInvalidParams}
	}

	items, err := s.resolve(ctx, params.Paths)
	if err != nil {
		return err
	}

	return s.playItems(ctx, items, params.Start)
}

// jump plays a queue entry.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID.
//
// Returns:
//   - error: the controller failure.
func (s *Server) jump(ctx context.Context, params idParams) error {
	return failed("jump", s.ctrl.Jump(ctx, params.ID))
}

// move moves a queue entry in play order.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID and the offset.
//
// Returns:
//   - error: the controller failure.
func (s *Server) move(ctx context.Context, params moveParams) error {
	return failed("move in queue", s.ctrl.Move(ctx, params.ID, params.Offset))
}

// playStation replaces the queue with a radio station and plays it, once it opens, as
// playItems waits for.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the station name.
//
// Returns:
//   - error: the lookup or controller failure, or why the station did not open.
func (s *Server) playStation(ctx context.Context, params stationParams) error {
	item, err := s.items.Station(ctx, params.Name)
	if err != nil {
		return fmt.Errorf("find station: %w", err)
	}

	return s.playItems(ctx, []playback.Item{item}, 0)
}

// remove deletes a queue entry.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID.
//
// Returns:
//   - error: the controller failure.
func (s *Server) remove(ctx context.Context, params idParams) error {
	return failed("remove from queue", s.ctrl.Remove(ctx, params.ID))
}

// repeat sets the repeat mode.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the mode name.
//
// Returns:
//   - error: an invalid params error for an unknown mode, or the controller failure.
func (s *Server) repeat(ctx context.Context, params repeatParams) error {
	mode, err := ParseRepeat(params.Mode)
	if err != nil {
		return &Error{Message: err.Error(), Code: CodeInvalidParams}
	}

	return failed("set repeat", s.ctrl.SetRepeat(ctx, mode))
}

// resolve turns paths into queue items.
//
// Parameters:
//   - ctx: cancellation for the lookup.
//   - paths: the file paths, at least one.
//
// Returns:
//   - []playback.Item: the items.
//   - error: an invalid params error for no paths, or the resolve failure.
func (s *Server) resolve(ctx context.Context, paths []string) ([]playback.Item, error) {
	if len(paths) == 0 {
		return nil, &Error{Message: "no paths", Code: CodeInvalidParams}
	}

	items, err := s.items.Items(ctx, paths)
	if err != nil {
		return nil, fmt.Errorf("resolve paths: %w", err)
	}

	return items, nil
}

// seek moves the position.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the target position.
//
// Returns:
//   - error: the controller failure.
func (s *Server) seek(ctx context.Context, params seekParams) error {
	return failed("seek", s.ctrl.Seek(ctx, time.Duration(params.PositionMs)*time.Millisecond))
}

// shuffle turns shuffle on or off.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: whether shuffle is on.
//
// Returns:
//   - error: the controller failure.
func (s *Server) shuffle(ctx context.Context, params shuffleParams) error {
	return failed("set shuffle", s.ctrl.SetShuffle(ctx, params.On))
}

// status returns the playback state.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - _: the params, which status ignores.
//
// Returns:
//   - any: the [Status].
//   - error: the controller failure.
func (s *Server) status(ctx context.Context, _ json.RawMessage) (any, error) {
	st, err := s.ctrl.State(ctx)
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}

	return statusOf(&st), nil
}

// volume sets the volume.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the gain.
//
// Returns:
//   - error: the controller failure.
func (s *Server) volume(ctx context.Context, params volumeParams) error {
	return failed("set volume", s.ctrl.SetVolume(ctx, params.Volume))
}

// failed wraps a controller failure with what was being done.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure, or nil.
//
// Returns:
//   - error: the wrapped failure, or nil.
func failed(action string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}

// plain adapts a call without params or result to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - handler: the handler, which returns no result.
func plain(fn func(ctx context.Context) error) handler {
	return func(ctx context.Context, _ json.RawMessage) (any, error) {
		return nil, fn(ctx)
	}
}

// withParams adapts a call that takes decoded params to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - handler: the handler, which rejects params that do not decode into P.
func withParams[P any](fn func(ctx context.Context, params P) error) handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P

		err := json.Unmarshal(raw, &params)
		if err != nil {
			return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
		}

		return nil, fn(ctx, params)
	}
}
