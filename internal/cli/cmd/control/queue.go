// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Queue list text.
const (
	// currentMarker marks the entry being heard in the queue list.
	currentMarker = "▶"
	// liveLength takes a live entry's length's place in the queue list, since a radio station has
	// no length.
	liveLength = "live"
)

var (
	// errBadID is returned for a queue entry ID that does not parse.
	errBadID = errors.New("queue entry ID must be a positive number")
	// errBadOffset is returned for a move offset that does not parse.
	errBadOffset = errors.New("offset must be a whole number such as 2 or -1")
)

// listQueue writes the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - out: where the list goes.
//
// Returns:
//   - error: the call or write failure.
func listQueue(ctx context.Context, player Player, out io.Writer) error {
	queue, err := player.Queue(ctx)
	if err != nil {
		return wrap("queue", err)
	}

	return writeQueue(out, &queue)
}

// addToQueue appends files to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - args: files and directories.
//
// Returns:
//   - error: the path or call failure.
func addToQueue(ctx context.Context, player Player, args []string) error {
	paths, err := absolutePaths(args)
	if err != nil {
		return err
	}

	return wrap("add to queue", player.Add(ctx, paths))
}

// removeEntry deletes the queue entry an argument names.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - arg: the entry ID.
//
// Returns:
//   - error: the ID or call failure.
func removeEntry(ctx context.Context, player Player, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return err
	}

	return wrap("remove from queue", player.Remove(ctx, id))
}

// jumpToEntry plays the queue entry an argument names.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - arg: the entry ID.
//
// Returns:
//   - error: the ID or call failure.
func jumpToEntry(ctx context.Context, player Player, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return err
	}

	return wrap("jump", player.Jump(ctx, id))
}

// moveEntry moves the queue entry an argument names by an offset in play order.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - idArg: the entry ID.
//   - offsetArg: how many places to move the entry, negative to move it up.
//
// Returns:
//   - error: the ID, offset, or call failure.
func moveEntry(ctx context.Context, player Player, idArg, offsetArg string) error {
	id, err := parseID(idArg)
	if err != nil {
		return err
	}

	offset, err := parseOffset(offsetArg)
	if err != nil {
		return err
	}

	return wrap("move in queue", player.Move(ctx, id, offset))
}

// writeQueue writes one line per queue entry. A line has a marker on the current entry and then the
// entry's ID, what it is, and its length. A radio station shows live in place of a length.
//
// Parameters:
//   - out: where the text goes.
//   - queue: the queue.
//
// Returns:
//   - error: the write failure.
func writeQueue(out io.Writer, queue *remote.QueuePage) error {
	if len(queue.Entries) == 0 {
		return output.Line(out, "the queue is empty\n")
	}

	width := len(strconv.FormatUint(slices.MaxFunc(queue.Entries, byID).ID, 10))

	for i := range queue.Entries {
		entry := &queue.Entries[i]

		marker := " "
		if entry.ID == queue.Current {
			marker = currentMarker
		}

		length := format.Clock(msDuration(entry.DurationMs))
		if entry.Source == source.RadioKey {
			length = liveLength
		}

		err := output.Line(out, "%s %*d  %s  %s\n", marker, width, entry.ID, describe(entry), length)
		if err != nil {
			return err
		}
	}

	return nil
}

// byID orders queue entries by ID.
//
// Parameters:
//   - a: one entry.
//   - b: the other entry.
//
// Returns:
//   - int: negative when a comes first, positive when b does, or 0 for the same ID.
func byID(a, b remote.Entry) int {
	return cmp.Compare(a.ID, b.ID)
}

// parseID returns the queue entry ID an argument names.
//
// Parameters:
//   - arg: the ID as listed by gofi queue.
//
// Returns:
//   - uint64: the ID.
//   - error: a failure when the argument is not a positive number.
func parseID(arg string) (uint64, error) {
	id, err := strconv.ParseUint(arg, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("%w: %q", errBadID, arg)
	}

	return id, nil
}

// parseOffset returns how many places a move argument moves an entry.
//
// Parameters:
//   - arg: a whole number such as 2, +2, or -1, where a negative one moves up.
//
// Returns:
//   - int: the offset.
//   - error: a failure showing the accepted forms when the argument is not a whole number.
func parseOffset(arg string) (int, error) {
	offset, err := strconv.Atoi(arg)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", errBadOffset, arg)
	}

	return offset, nil
}
