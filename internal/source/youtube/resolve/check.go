// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Checked is how a check of both ways to resolve a video ended.
type Checked struct {
	// Asked is why YouTube itself gave no audio, or nil when it did.
	Asked error
	// Run is why yt-dlp resolved no audio, or nil when it did.
	Run error
}

// checkVideo is the video a check resolves. It is the first one posted on YouTube and 19 seconds long.
const checkVideo = "jNQXAC9IVRw"

// Check resolves one video through YouTube itself and through yt-dlp, both at once, and drops both
// results. yt-dlp takes several seconds. It reads the source's browser cookies when the source has them.
//
// A way that finds the video gone works too, since YouTube answered it.
//
// Parameters:
//   - ctx: bounds the requests and the run.
//
// Returns:
//   - Checked: how each way ended.
func (r *Resolver) Check(ctx context.Context) Checked {
	var (
		found Checked
		wg    sync.WaitGroup
	)

	wg.Go(func() {
		_, err := r.ask(ctx, checkVideo, "")
		if !gone(err) {
			found.Asked = err
		}
	})
	wg.Go(func() { found.Run = r.checkRun(ctx) })

	wg.Wait()

	return found
}

// Answers checks that one of the two ways finds a video's audio. It asks YouTube itself, without
// fetching any of the audio, and runs yt-dlp only when that fails.
//
// Parameters:
//   - ctx: bounds the requests and the run.
//
// Returns:
//   - error: as [ytdlp.Fallback] returns, or nil once one way worked.
func (r *Resolver) Answers(ctx context.Context) error {
	ask := func(ctx context.Context) (struct{}, error) {
		_, err := r.tube.Audio(ctx, checkVideo)
		if gone(err) {
			err = nil
		}

		return struct{}{}, err
	}

	_, err := ytdlp.Fallback(ctx, ask, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, r.checkRun(ctx)
	})

	return err //nolint:wrapcheck // Both failures name the video.
}

// checkRun resolves the video of a check through yt-dlp, and records in the runner that yt-dlp works.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - error: the cookies' failure, or the run's failure.
func (r *Resolver) checkRun(ctx context.Context) error {
	var args ytdlp.Args

	if r.cookies != nil {
		var err error

		args, err = r.cookies()
		if err != nil {
			return err
		}
	}

	_, err := r.resolve(ctx, checkVideo, "", args)
	if err != nil && !gone(err) {
		return err
	}

	r.runner.Proved()

	return nil
}
