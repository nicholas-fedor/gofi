// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package output

import "context"

// OpenFollowing reports that no output here follows its source's rate, which only PulseAudio and
// PipeWire offer.
//
// Returns:
//   - *Following: nil.
//   - error: always [ErrNoFollowing].
func OpenFollowing(context.Context, Options, FrameSource) (*Following, error) {
	return nil, ErrNoFollowing
}
