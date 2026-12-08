// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// Remote is the running gofi's playback and queue over the socket, as the commands drive them.
// It embeds the client it calls through, which makes the client's own methods, such as Quit, its
// methods too.
type Remote struct {
	*ipc.Client
}

// Remote edits the queue as the controller does.
var _ Editor = Remote{Client: nil}

// Add appends files to the queue. The running gofi turns each folder into the audio files a scan
// of it would read.
//
// Parameters:
//   - ctx: bounds the call.
//   - paths: the absolute paths of files and folders.
//
// Returns:
//   - error: the call failure.
func (r Remote) Add(ctx context.Context, paths []string) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueAdd, pathsParams{Paths: paths})

	return err //nolint:wrapcheck // The call says what failed.
}

// Clear removes every queue entry except the current one.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Clear(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueClear, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Follow calls a function with the playback state now and after every change. It runs until the
// context is canceled or the function fails. It also stops when the instance hangs up. A change
// of position alone arrives at most once a second. The connection serves nothing else afterwards.
//
// Parameters:
//   - ctx: bounds the stream. Canceling it closes the connection.
//   - fn: receives each state.
//
// Returns:
//   - error: nil when the context was canceled, the failure of the function, [ipc.ErrClosed]
//     when the instance hung up, or the transport failure.
func (r Remote) Follow(ctx context.Context, fn func(st *Status) error) error {
	return ipc.Follow(ctx, r.Client, subscribeState, fn) //nolint:wrapcheck // Follow says what failed.
}

// Jump plays the queue entry with id.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//
// Returns:
//   - error: the call failure.
func (r Remote) Jump(ctx context.Context, id uint64) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueJump, idParams{ID: id})

	return err //nolint:wrapcheck // The call says what failed.
}

// Move moves a queue entry by offset places in play order, up when offset is negative.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//   - offset: how many places to move the entry.
//
// Returns:
//   - error: the call failure.
func (r Remote) Move(ctx context.Context, id uint64, offset int) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueMove, moveParams{ID: id, Offset: offset})

	return err //nolint:wrapcheck // The call says what failed.
}

// Next skips to the next entry.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Next(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodNext, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Pause pauses output.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Pause(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodPause, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Play replaces the queue with files and plays them from the first. The running gofi turns each
// folder into the audio files a scan of it would read.
//
// Parameters:
//   - ctx: bounds the call.
//   - paths: the absolute paths of files and folders.
//
// Returns:
//   - error: the call failure.
func (r Remote) Play(ctx context.Context, paths []string) error {
	_, err := ipc.Call(ctx, r.Client, methodPlay, pathsParams{Paths: paths})

	return err //nolint:wrapcheck // The call says what failed.
}

// PlayLinks replaces the queue with what the links name, such as a YouTube video or playlist,
// and plays it. The instance resolves the links.
//
// Parameters:
//   - ctx: bounds the call.
//   - links: the links, in order.
//
// Returns:
//   - error: the call failure.
func (r Remote) PlayLinks(ctx context.Context, links []string) error {
	_, err := ipc.Call(ctx, r.Client, methodPlayLinks, linksParams{Links: links})

	return err //nolint:wrapcheck // The call says what failed.
}

// PlayStation replaces the queue with a radio station and plays it.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station name.
//
// Returns:
//   - error: the call failure.
func (r Remote) PlayStation(ctx context.Context, name string) error {
	_, err := ipc.Call(ctx, r.Client, methodRadioPlay, stationParams{Name: name})

	return err //nolint:wrapcheck // The call says what failed.
}

// Prev restarts the current entry or goes back one.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Prev(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodPrev, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Queue returns the whole queue in play order. It reads the queue a page at a time and starts
// over when the queue changes between pages. The entries it returns all come from one version of
// the queue.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - QueuePage: the whole queue.
//   - error: the call failure, or the failure of a queue that kept changing.
func (r Remote) Queue(ctx context.Context) (QueuePage, error) {
	for range queueTries {
		var whole QueuePage

		for {
			page, err := ipc.Call(ctx, r.Client, methodQueueList,
				pageParams{Offset: len(whole.Entries), Limit: maxQueuePage})
			if err != nil {
				return QueuePage{}, err //nolint:wrapcheck // The call says what failed.
			}

			if len(whole.Entries) > 0 && page.Version != whole.Version {
				break
			}

			whole.Entries = append(whole.Entries, page.Entries...)
			whole.Version, whole.Current, whole.Total = page.Version, page.Current, page.Total

			if len(page.Entries) == 0 || len(whole.Entries) >= page.Total {
				return whole, nil
			}
		}
	}

	return QueuePage{}, errQueueChanging
}

// Remove deletes the queue entry with id.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//
// Returns:
//   - error: the call failure.
func (r Remote) Remove(ctx context.Context, id uint64) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueRemove, idParams{ID: id})

	return err //nolint:wrapcheck // The call says what failed.
}

// Reshuffle shuffles the queue entries up next once and leaves the shuffle mode as it is.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Reshuffle(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodQueueReshuffle, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Resume resumes output, or starts the queue when stopped.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Resume(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodResume, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Seek moves the position of the current entry.
//
// Parameters:
//   - ctx: bounds the call.
//   - pos: the target position.
//
// Returns:
//   - error: the call failure.
func (r Remote) Seek(ctx context.Context, pos time.Duration) error {
	_, err := ipc.Call(ctx, r.Client, methodSeek, seekParams{PositionMs: pos.Milliseconds()})

	return err //nolint:wrapcheck // The call says what failed.
}

// SetRepeat sets the repeat mode.
//
// Parameters:
//   - ctx: bounds the call.
//   - mode: the repeat mode.
//
// Returns:
//   - error: the call failure.
func (r Remote) SetRepeat(ctx context.Context, mode queue.Repeat) error {
	_, err := ipc.Call(ctx, r.Client, methodRepeat, repeatParams{Mode: mode.String()})

	return err //nolint:wrapcheck // The call says what failed.
}

// SetShuffle turns shuffle on or off.
//
// Parameters:
//   - ctx: bounds the call.
//   - on: whether shuffle is on.
//
// Returns:
//   - error: the call failure.
func (r Remote) SetShuffle(ctx context.Context, on bool) error {
	_, err := ipc.Call(ctx, r.Client, methodShuffle, shuffleParams{On: on})

	return err //nolint:wrapcheck // The call says what failed.
}

// SetSleep sets the sleep timer, or turns it off with the zero timer.
//
// Parameters:
//   - ctx: bounds the call.
//   - timer: the timer.
//
// Returns:
//   - error: the call failure.
func (r Remote) SetSleep(ctx context.Context, timer sleep.Timer) error {
	_, err := ipc.Call(ctx, r.Client, methodSleep, sleepOf(timer))

	return err //nolint:wrapcheck // The call says what failed.
}

// SetVolume sets the volume.
//
// Parameters:
//   - ctx: bounds the call.
//   - volume: the gain from 0 to 1.
//
// Returns:
//   - error: the call failure.
func (r Remote) SetVolume(ctx context.Context, volume float64) error {
	_, err := ipc.Call(ctx, r.Client, methodVolume, volumeParams{Volume: volume})

	return err //nolint:wrapcheck // The call says what failed.
}

// Status returns the playback state.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Status: the state.
//   - error: the call failure.
func (r Remote) Status(ctx context.Context) (Status, error) {
	return ipc.Call(ctx, r.Client, methodStatus, ipc.None{}) //nolint:wrapcheck // The call says what failed.
}

// Stop stops playback and keeps the queue.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Stop(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodStop, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}

// Toggle pauses or resumes output.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (r Remote) Toggle(ctx context.Context) error {
	_, err := ipc.Call(ctx, r.Client, methodToggle, ipc.None{})

	return err //nolint:wrapcheck // The call says what failed.
}
