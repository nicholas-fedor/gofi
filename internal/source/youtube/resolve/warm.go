// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// warmSlots is how many warms resolve at once. It covers the row under the cursor and the first
// entry of a playlist that opens, so a burst of rows never runs a yt-dlp each.
const warmSlots = 2

// errAbandoned is returned while waiting on a resolve whose own caller stopped waiting, so the
// caller still waiting resolves the video itself.
var errAbandoned = errors.New("the resolve waited on was abandoned")

// Format returns a video's audio format from the cache while its URL is fresh, from the resolve of
// it in flight, or from a resolve of its own.
//
// The cache then keeps it. A resolve in flight that ends because its own caller stopped waiting is
// run again by a caller still waiting.
//
// Parameters:
//   - ctx: bounds the wait and the resolve.
//   - ref: the video ID.
//
// Returns:
//   - *Audio: the format, which no one changes.
//   - bool: whether another resolve may give a working URL when YouTube refuses this one. It may for a
//     format from the cache, and for one that YouTube gave itself.
//   - error: an error for a bad ref, the cause of ctx, or the resolve's failure.
func (r *Resolver) Format(ctx context.Context, ref string) (*Audio, bool, error) {
	for {
		kept, run, leads := r.begin(ref)
		if kept != nil {
			return kept, true, nil
		}

		var (
			file *Audio
			err  error
		)

		if leads {
			file, err = r.resolvePlay(ctx, ref, "")

			r.finish(ref, run, file, err, ctx.Err() != nil)
		} else {
			file, err = await(ctx, ref, run)
		}

		switch {
		case err == nil:
			return file, file.asked, nil
		case !errors.Is(err, errAbandoned):
			return nil, false, err
		default:
			// The caller of that resolve gave up, so this one runs its own.
		}
	}
}

// Warm resolves a video into the cache, so an open of it soon after runs no yt-dlp.
//
// A warm of a video that is fresh in the cache, or already resolving, waits for that one rather
// than running another. At most two warms resolve at once. A video YouTube reports unavailable is
// marked as [Resolver.Unavailable] says, which is all a failed warm keeps. The warm plays nothing.
//
// Parameters:
//   - ctx: bounds the warm, and the resolve it runs.
//   - ref: the video ID.
//
// Returns:
//   - error: an error for a bad ref, [refusal.ErrUnavailable] for a video marked unavailable, the cause
//     of ctx, or the resolve's failure.
func (r *Resolver) Warm(ctx context.Context, ref string) error {
	if r.Unavailable(ref) {
		return fmt.Errorf("warm %s: %w", ref, refusal.ErrUnavailable)
	}

	if ctx.Err() != nil {
		return fmt.Errorf("warm %s: %w", ref, context.Cause(ctx))
	}

	if !r.pending(ref) {
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		case <-ctx.Done():
			return fmt.Errorf("warm %s: %w", ref, context.Cause(ctx))
		}
	}

	_, _, err := r.Format(ctx, ref)

	return err
}

// await waits for a resolve in flight.
//
// Parameters:
//   - ctx: bounds the wait.
//   - ref: the video ID.
//   - run: the resolve.
//
// Returns:
//   - *Audio: the format it resolved.
//   - error: a failure that says the resolve was abandoned, when its own caller stopped waiting
//     while this one still waits, so this caller resolves the video itself. Otherwise, the cause of
//     ctx or the resolve's failure.
func await(ctx context.Context, ref string, run *flight) (*Audio, error) {
	select {
	case <-run.done:
	case <-ctx.Done():
		return nil, fmt.Errorf("resolve %s: %w", ref, context.Cause(ctx))
	}

	switch {
	case run.abandoned && ctx.Err() == nil:
		return nil, errAbandoned
	case run.err != nil:
		return nil, run.err
	default:
		return run.file, nil
	}
}

// gone reports whether a resolve failed because YouTube reports the video unavailable.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it matches [refusal.ErrUnavailable] and not [refusal.ErrSignIn].
func gone(err error) bool {
	return errors.Is(err, refusal.ErrUnavailable) && !errors.Is(err, refusal.ErrSignIn)
}
