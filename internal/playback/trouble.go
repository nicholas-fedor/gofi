// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Trouble is what kind of failure a playback call or an entry met, so a frontend can word it.
type Trouble int

// The kinds of trouble.
const (
	// TroubleNone is a failure that needs no word, because the user caused it or sees it without
	// one:
	//   - seeking with nothing playing or in a track that cannot seek.
	//   - a seek the next track overtook.
	//   - an entry that left the queue before the call ran.
	//   - a closing controller.
	//   - a canceled request.
	//   - no failure at all.
	TroubleNone Trouble = iota
	// TroubleDevice is the audio device failing.
	TroubleDevice
	// TroubleFFmpeg is a track or a stream that needs ffmpeg when it is not installed.
	TroubleFFmpeg
	// TroubleOther is any other failure, such as an entry that would not play.
	TroubleOther
)

// Describe returns what kind of trouble a failure is, and which entry would not play when the
// failure has one.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - Trouble: what kind of failure it is.
//   - *queue.PlayError: the first entry that would not play, for [TroubleOther], or nil when err
//     names none.
func Describe(err error) (Trouble, *queue.PlayError) {
	switch {
	case err == nil, errors.Is(err, queue.ErrNothingPlaying), errors.Is(err, audio.ErrNotSeekable),
		errors.Is(err, engine.ErrNotCurrent), errors.Is(err, ErrNotFound), errors.Is(err, ErrClosed),
		errors.Is(err, context.Canceled):
		return TroubleNone, nil
	case errors.Is(err, output.ErrDevice):
		return TroubleDevice, nil
	case errors.Is(err, decode.ErrNeedsFFmpeg):
		return TroubleFFmpeg, nil
	default:
		failed, _ := errors.AsType[*queue.PlayError](err)

		return TroubleOther, failed
	}
}
