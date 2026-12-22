// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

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
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestDescribe covers the trouble each failure is.
//
// The failures the user causes or sees, and those a closing controller leaves, are TroubleNone. The
// audio device's failure and a missing ffmpeg's each have their own. Any other failure is
// TroubleOther, with the first entry that would not play when the failure has one.
func TestDescribe(t *testing.T) {
	t.Parallel()

	refused := errors.New("refused")
	first := &queue.PlayError{Err: refused, Op: "open", Title: "Dead Air", ID: 3}

	// tests lists each failure with its trouble and the entry it names.
	tests := []struct {
		// name names the case.
		name string
		// err is the failure.
		err error
		// entry is the entry that would not play, or nil.
		entry *queue.PlayError
		// want is the trouble.
		want Trouble
	}{
		{name: "no failure", err: nil, entry: nil, want: TroubleNone},
		{name: "nothing playing", err: fmt.Errorf("seek: %w", queue.ErrNothingPlaying), entry: nil, want: TroubleNone},
		{name: "not seekable", err: fmt.Errorf("seek: %w", audio.ErrNotSeekable), entry: nil, want: TroubleNone},
		{name: "not current", err: fmt.Errorf("seek: %w", engine.ErrNotCurrent), entry: nil, want: TroubleNone},
		{name: "entry gone", err: fmt.Errorf("remove: %w", ErrNotFound), entry: nil, want: TroubleNone},
		{name: "closed", err: fmt.Errorf("play: %w", ErrClosed), entry: nil, want: TroubleNone},
		{name: "canceled", err: fmt.Errorf("play: %w", context.Canceled), entry: nil, want: TroubleNone},
		{name: "device", err: fmt.Errorf("output: %w: busy", output.ErrDevice), entry: nil, want: TroubleDevice},
		{name: "ffmpeg", err: fmt.Errorf("play: %w", decode.ErrNeedsFFmpeg), entry: nil, want: TroubleFFmpeg},
		{name: "anything else", err: refused, entry: nil, want: TroubleOther},
		{
			name:  "entries that would not play",
			err:   errors.Join(first, &queue.PlayError{Err: refused, Op: "open", Title: "Groove Salad", ID: 4}),
			entry: first, want: TroubleOther,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			trouble, entry := Describe(tt.err)

			assert.Equal(t, tt.want, trouble)
			assert.Same(t, tt.entry, entry)
		})
	}
}
