// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package audio

import "context"

// OpenFollowing opens the null output of e2e builds, which follows its source's rate at once.
//
// Parameters:
//   - ctx: the lifetime of the clock goroutine.
//   - opts: output configuration, of which only the sample rate matters.
//   - src: the frame source, called from the clock goroutine.
//
// Returns:
//   - *Output: the null output.
//   - error: always nil, because there is no device to fail.
func OpenFollowing(ctx context.Context, opts Options, src FrameSource) (*Output, error) {
	return Open(ctx, opts, src)
}
