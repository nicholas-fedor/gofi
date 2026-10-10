// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

var (
	// ErrBadShuffle is returned for a shuffle argument other than on or off.
	ErrBadShuffle = errors.New("shuffle must be on or off")
	// ErrMixedArgs is returned by [Play] for files and links together.
	ErrMixedArgs = errors.New("play takes files or links, not both")
)

// Add appends files to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - args: files and directories.
//
// Returns:
//   - error: the path or call failure.
func Add(ctx context.Context, remote Remote, args []string) error {
	paths, err := Expand(args)
	if err != nil {
		return err
	}

	return wrap("add to queue", remote.Add(ctx, paths))
}

// Jump plays the queue entry an argument names.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - arg: the entry ID.
//
// Returns:
//   - error: the ID or call failure.
func Jump(ctx context.Context, remote Remote, arg string) error {
	id, err := ParseID(arg)
	if err != nil {
		return err
	}

	return wrap("jump", remote.Jump(ctx, id))
}

// Move moves the queue entry an argument names by an offset in play order.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - idArg: the entry ID.
//   - offsetArg: how many places to move the entry, negative to move it up.
//
// Returns:
//   - error: the ID, offset or call failure.
func Move(ctx context.Context, remote Remote, idArg, offsetArg string) error {
	id, err := ParseID(idArg)
	if err != nil {
		return err
	}

	offset, err := ParseOffset(offsetArg)
	if err != nil {
		return err
	}

	return wrap("move in queue", remote.Move(ctx, id, offset))
}

// Play replaces the queue with files and plays them, or with what links name, such as YouTube
// videos and playlists, which the running gofi reads. With no arguments it resumes.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - args: files and directories, links, or none.
//
// Returns:
//   - error: [ErrMixedArgs] for files and links together, or the path or call failure.
func Play(ctx context.Context, remote Remote, args []string) error {
	if len(args) == 0 {
		return wrap("resume", remote.Resume(ctx))
	}

	links := 0

	for _, arg := range args {
		if youtube.IsLink(arg) {
			links++
		}
	}

	switch {
	case links == len(args):
		return wrap("play", remote.PlayLinks(ctx, args))
	case links > 0:
		return ErrMixedArgs
	default:
		// Every argument is a file or a folder.
	}

	paths, err := Expand(args)
	if err != nil {
		return err
	}

	return wrap("play", remote.Play(ctx, paths, 0))
}

// PlayStation replaces the queue with a radio station and plays it.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - name: the station name.
//
// Returns:
//   - error: the call failure, such as no station with that name.
func PlayStation(ctx context.Context, remote Remote, name string) error {
	return wrap("play station", remote.PlayStation(ctx, name))
}

// Remove deletes the queue entry an argument names.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - arg: the entry ID.
//
// Returns:
//   - error: the ID or call failure.
func Remove(ctx context.Context, remote Remote, arg string) error {
	id, err := ParseID(arg)
	if err != nil {
		return err
	}

	return wrap("remove from queue", remote.Remove(ctx, id))
}

// Repeat sets the repeat mode.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - arg: off, all or one.
//
// Returns:
//   - error: the mode or call failure.
func Repeat(ctx context.Context, remote Remote, arg string) error {
	mode, err := ipc.ParseRepeat(arg)
	if err != nil {
		return fmt.Errorf("repeat: %w", err)
	}

	return wrap("repeat", remote.SetRepeat(ctx, mode))
}

// Seek moves the position.
//
// Parameters:
//   - ctx: bounds the calls.
//   - remote: the running instance.
//   - arg: the position, absolute or relative.
//
// Returns:
//   - error: the position or call failure.
func Seek(ctx context.Context, remote Remote, arg string) error {
	st, err := remote.Status(ctx)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	target, err := ParseSeek(arg, msDuration(st.PositionMs))
	if err != nil {
		return err
	}

	return wrap("seek", remote.Seek(ctx, target))
}

// Shuffle turns shuffle on or off, or flips it with no argument.
//
// Parameters:
//   - ctx: bounds the calls.
//   - remote: the running instance.
//   - args: on, off or nothing.
//
// Returns:
//   - error: the argument or call failure.
func Shuffle(ctx context.Context, remote Remote, args []string) error {
	var on bool

	switch {
	case len(args) == 0:
		st, err := remote.Status(ctx)
		if err != nil {
			return fmt.Errorf("shuffle: %w", err)
		}

		on = !st.Shuffle
	case args[0] == "on":
		on = true
	case args[0] == "off":
		on = false
	default:
		return fmt.Errorf("%w: %q", ErrBadShuffle, args[0])
	}

	return wrap("shuffle", remote.SetShuffle(ctx, on))
}

// Volume sets the volume.
//
// Parameters:
//   - ctx: bounds the calls.
//   - remote: the running instance.
//   - arg: the percentage, absolute or relative.
//
// Returns:
//   - error: the volume or call failure.
func Volume(ctx context.Context, remote Remote, arg string) error {
	st, err := remote.Status(ctx)
	if err != nil {
		return fmt.Errorf("volume: %w", err)
	}

	target, err := ParseVolume(arg, st.Volume)
	if err != nil {
		return err
	}

	return wrap("volume", remote.SetVolume(ctx, target))
}

// Queue writes the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - out: where the list goes.
//
// Returns:
//   - error: the call or write failure.
func Queue(ctx context.Context, remote Remote, out io.Writer) error {
	st, err := remote.Status(ctx)
	if err != nil {
		return wrap("queue", err)
	}

	return WriteQueue(out, &st)
}

// Status writes what is playing.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - out: where the text goes.
//
// Returns:
//   - error: the call or write failure.
func Status(ctx context.Context, remote Remote, out io.Writer) error {
	st, err := remote.Status(ctx)
	if err != nil {
		return wrap("status", err)
	}

	return WriteStatus(out, &st)
}

// StatusJSON writes the playback state as JSON.
//
// Parameters:
//   - ctx: bounds the call.
//   - remote: the running instance.
//   - out: where the JSON goes.
//
// Returns:
//   - error: the call or write failure.
func StatusJSON(ctx context.Context, remote Remote, out io.Writer) error {
	st, err := remote.Status(ctx)
	if err != nil {
		return wrap("status", err)
	}

	return WriteStatusJSON(out, &st)
}

// wrap adds what was being done to a call failure. A failure the server reports already says
// what failed, so it is returned as it is.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure, or nil.
//
// Returns:
//   - error: the failure, or nil.
func wrap(action string, err error) error {
	var rpcErr *ipc.Error

	if err == nil || errors.As(err, &rpcErr) {
		return err
	}

	return fmt.Errorf("%s: %w", action, err)
}
