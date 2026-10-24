// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux && !e2e

package audio

import "context"

// OpenFollowing reports that no output here follows its source's rate, which only PulseAudio and
// PipeWire offer.
//
// Returns:
//   - *FollowingOutput: nil.
//   - error: always [ErrNoFollowing].
func OpenFollowing(context.Context, Options, FrameSource) (*FollowingOutput, error) {
	return nil, ErrNoFollowing
}
