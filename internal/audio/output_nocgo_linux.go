// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux && !cgo

package audio

import "context"

// Open reports [ErrNoBackend]. On Linux the audio backend needs cgo and ALSA, so a binary built
// with CGO_ENABLED=0 cannot play sound.
func Open(_ context.Context, _ Options, _ FrameSource) (Sink, error) {
	return nil, ErrNoBackend
}
