// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// errRefused stands in for a failure no toast names, such as a refused controller call.
var errRefused = errors.New("refused")

// TestFailure covers the toast each failure shows:
//   - fixed copy for the audio device and a missing ffmpeg.
//   - the caller's title over a pointer to the log for the rest.
//   - none for the failures the user causes or that a closing TUI leaves.
func TestFailure(t *testing.T) {
	t.Parallel()

	// tests lists each failure with the toast it shows.
	tests := []struct {
		// name names the case.
		name string
		// err is the failure.
		err error
		// title is the toast's title, or "" for no toast.
		title string
		// body is the toast's body.
		body string
	}{
		{name: "no failure", err: nil},
		{name: "nothing playing", err: fmt.Errorf("seek: %w", queue.ErrNothingPlaying)},
		{name: "not seekable", err: fmt.Errorf("seek: %w", audio.ErrNotSeekable)},
		{name: "not current", err: fmt.Errorf("seek: %w", engine.ErrNotCurrent)},
		{name: "entry gone", err: fmt.Errorf("remove: %w", playback.ErrNotFound)},
		{name: "closed", err: fmt.Errorf("play: %w", playback.ErrClosed)},
		{name: "canceled", err: fmt.Errorf("play: %w", context.Canceled)},
		{
			name: "device", err: fmt.Errorf("audio output: %w: busy", output.ErrDevice),
			title: deviceTitle, body: deviceBody,
		},
		{
			name: "ffmpeg", err: fmt.Errorf("play %q: %w", "Song", decode.ErrNeedsFFmpeg),
			title: ffmpegTitle, body: ffmpegBody,
		},
		{name: "anything else", err: errRefused, title: PlayTitle, body: LogBody},
		{
			name: "an entry that would not play",
			err: errors.Join(
				&queue.PlayError{Err: errRefused, Op: "open", Title: "Dead Air", ID: 3},
				&queue.PlayError{Err: errRefused, Op: "open", Title: "Groove Salad", ID: 4},
			),
			title: PlayTitle + " Dead Air", body: LogBody,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			title, body, ok := Failure(tt.err, PlayTitle)

			assert.Equal(t, tt.title != "", ok)
			assert.Equal(t, tt.title, title)
			assert.Equal(t, tt.body, body)
		})
	}
}
