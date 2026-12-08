// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// queueTries is how many times [Remote.Queue] starts over when the queue changes while it reads
// it.
const queueTries = 5

// errQueueChanging is returned by [Remote.Queue] when the queue kept changing while it was read.
var errQueueChanging = errors.New("the queue kept changing while it was read")

// Serve registers the playback and queue methods and the state subscription with a server. They
// drive and read the controller that Serve is passed.
//
// Parameters:
//   - srv: the server.
//   - deps: the controller and the resolvers.
func Serve(srv *ipc.Server, deps Deps) {
	ipc.Register(srv, methodStatus, deps.status)
	ipc.Register(srv, methodToggle, plain(deps.Ctrl.Toggle))
	ipc.Register(srv, methodPause, plain(deps.Ctrl.Pause))
	ipc.Register(srv, methodResume, plain(deps.Ctrl.Resume))
	ipc.Register(srv, methodStop, plain(deps.Ctrl.Stop))
	ipc.Register(srv, methodNext, plain(deps.Ctrl.Next))
	ipc.Register(srv, methodPrev, plain(deps.Ctrl.Prev))
	ipc.Register(srv, methodSeek, deps.seek)
	ipc.Register(srv, methodVolume, deps.volume)
	ipc.Register(srv, methodRepeat, deps.repeat)
	ipc.Register(srv, methodShuffle, deps.shuffle)
	ipc.Register(srv, methodSleep, deps.sleep)
	ipc.Register(srv, methodPlay, deps.playPaths)
	ipc.Register(srv, methodPlayLinks, deps.playLinks)
	ipc.Register(srv, methodRadioPlay, deps.playStation)
	ipc.Register(srv, methodQueueAdd, deps.add)
	ipc.Register(srv, methodQueueList, deps.queueList)
	ipc.Register(srv, methodQueueRemove, deps.remove)
	ipc.Register(srv, methodQueueJump, deps.jump)
	ipc.Register(srv, methodQueueMove, deps.move)
	ipc.Register(srv, methodQueueClear, plain(deps.Ctrl.Clear))
	ipc.Register(srv, methodQueueReshuffle, plain(deps.Ctrl.Reshuffle))
	ipc.RegisterFeed(srv, subscribeState, deps.feed)
}

// add appends the files to the queue.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the paths.
//
// Returns:
//   - ipc.None: no result.
//   - error: the resolve or controller failure.
func (d Deps) add(ctx context.Context, params pathsParams) (ipc.None, error) {
	items, err := d.resolve(ctx, params.Paths)
	if err != nil {
		return ipc.None{}, err
	}

	return ipc.None{}, failed("add to queue", d.Ctrl.Add(ctx, items))
}

// jump plays a queue entry.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) jump(ctx context.Context, params idParams) (ipc.None, error) {
	return ipc.None{}, failed("jump", d.Ctrl.Jump(ctx, params.ID))
}

// move moves a queue entry in play order.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID and the offset.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) move(ctx context.Context, params moveParams) (ipc.None, error) {
	return ipc.None{}, failed("move in queue", d.Ctrl.Move(ctx, params.ID, params.Offset))
}

// playPaths replaces the queue with the files and folders and plays from the first file. It
// waits for the file to open, as [Deps.Play] does.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the paths.
//
// Returns:
//   - ipc.None: no result.
//   - error: the resolve or controller failure, or why nothing opened.
func (d Deps) playPaths(ctx context.Context, params pathsParams) (ipc.None, error) {
	items, err := d.resolve(ctx, params.Paths)
	if err != nil {
		return ipc.None{}, err
	}

	_, err = d.Play(ctx, items, 0)

	return ipc.None{}, err
}

// playStation replaces the queue with a radio station and plays it. It waits for the station to
// open, as [Deps.Play] does.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the station name.
//
// Returns:
//   - ipc.None: no result.
//   - error: the lookup or controller failure, or why the station did not open.
func (d Deps) playStation(ctx context.Context, params stationParams) (ipc.None, error) {
	item, err := d.Stations.Station(ctx, params.Name)
	if err != nil {
		return ipc.None{}, fmt.Errorf("find station: %w", err)
	}

	_, err = d.Play(ctx, []queue.Item{item}, 0)

	return ipc.None{}, err
}

// queueList returns the requested page of the queue.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the page.
//
// Returns:
//   - QueuePage: the page.
//   - error: params out of range, or the controller failure.
func (d Deps) queueList(ctx context.Context, params pageParams) (QueuePage, error) {
	if params.Offset < 0 || params.Limit < 1 || params.Limit > maxQueuePage {
		return QueuePage{}, &ipc.Error{Message: "invalid params", Code: ipc.CodeInvalidParams}
	}

	st, err := d.Ctrl.State(ctx)
	if err != nil {
		return QueuePage{}, fmt.Errorf("read state: %w", err)
	}

	start := min(params.Offset, len(st.Queue))
	end := min(start+params.Limit, len(st.Queue))

	return QueuePage{
		Entries: queueOf(st.Queue[start:end]), Version: st.QueueVersion, Current: st.Current, Total: len(st.Queue),
	}, nil
}

// remove deletes a queue entry.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the entry ID.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) remove(ctx context.Context, params idParams) (ipc.None, error) {
	return ipc.None{}, failed("remove from queue", d.Ctrl.Remove(ctx, params.ID))
}

// repeat sets the repeat mode.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the mode name.
//
// Returns:
//   - ipc.None: no result.
//   - error: an invalid params error for an unknown mode, or the controller failure.
func (d Deps) repeat(ctx context.Context, params repeatParams) (ipc.None, error) {
	mode, err := ParseRepeat(params.Mode)
	if err != nil {
		return ipc.None{}, &ipc.Error{Message: err.Error(), Code: ipc.CodeInvalidParams}
	}

	return ipc.None{}, failed("set repeat", d.Ctrl.SetRepeat(ctx, mode))
}

// resolve turns the files and folders a client named into queue items, each folder into the
// audio files a scan of it would read.
//
// Parameters:
//   - ctx: cancellation for the walks and the lookup.
//   - paths: the absolute paths of files and folders, at least one.
//
// Returns:
//   - []queue.Item: the items.
//   - error: an invalid params error for no paths, or the expand or resolve failure.
func (d Deps) resolve(ctx context.Context, paths []string) ([]queue.Item, error) {
	if len(paths) == 0 {
		return nil, &ipc.Error{Message: "no paths", Code: ipc.CodeInvalidParams}
	}

	files, err := d.Folders.Expand(ctx, paths)
	if err != nil {
		return nil, fmt.Errorf("expand paths: %w", err)
	}

	tracks, err := d.Paths.FileTracks(ctx, files)
	if err != nil {
		return nil, fmt.Errorf("resolve paths: %w", err)
	}

	return queue.OfList(tracks, catalog.Origin{Source: "", Ref: ""}), nil
}

// seek moves the position. A target past the longest Duration, about 292 years, is that
// Duration, and a negative one is 0, so no client's number wraps.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the target position.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) seek(ctx context.Context, params seekParams) (ipc.None, error) {
	target, _ := audio.FrameTime(params.PositionMs, int(time.Second/time.Millisecond))

	return ipc.None{}, failed("seek", d.Ctrl.Seek(ctx, target))
}

// shuffle turns shuffle on or off.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: whether shuffle is on.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) shuffle(ctx context.Context, params shuffleParams) (ipc.None, error) {
	return ipc.None{}, failed("set shuffle", d.Ctrl.SetShuffle(ctx, params.On))
}

// status returns the playback state.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - _: no params.
//
// Returns:
//   - Status: the state.
//   - error: the controller failure.
func (d Deps) status(ctx context.Context, _ ipc.None) (Status, error) {
	st, err := d.Ctrl.State(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("read state: %w", err)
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
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) volume(ctx context.Context, params volumeParams) (ipc.None, error) {
	return ipc.None{}, failed("set volume", d.Ctrl.SetVolume(ctx, params.Volume))
}

// sleep sets the sleep timer.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the timer, or the zero timer to turn it off.
//
// Returns:
//   - ipc.None: no result.
//   - error: the controller failure.
func (d Deps) sleep(ctx context.Context, params Sleep) (ipc.None, error) {
	return ipc.None{}, failed("set the sleep timer", d.Ctrl.SetSleep(ctx, params.Timer()))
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

// plain adapts a controller call without params or result to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - ipc.Handler[ipc.None, ipc.None]: the handler.
func plain(fn func(ctx context.Context) error) ipc.Handler[ipc.None, ipc.None] {
	return func(ctx context.Context, _ ipc.None) (ipc.None, error) {
		return ipc.None{}, fn(ctx)
	}
}
