// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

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
