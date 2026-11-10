// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// botPause is how long every resolve of a source runs with its browser cookies once YouTube's
// bot check refused one without them.
const botPause = 10 * time.Minute

// resolvePlay resolves a video's format for playback. A source that reads browser cookies
// resolves without them first, since yt-dlp then reads no cookies and asks YouTube less. It
// resolves again with them only when YouTube refuses in a way the account fixes. Those refusals
// are an age-restricted, members-only or private video, any other sign-in YouTube asks for, and
// a check that the viewer is not a bot. A video the cookies resolved after such a refusal
// resolves with them from then on, for the session. After the bot check, every video does for
// ten minutes. A video YouTube reports removed, private or blocked is marked unavailable. One
// that asks to sign in, or whose run was cut short, is not.
//
// Parameters:
//   - ctx: bounds the runs.
//   - ref: the video ID.
//   - selector: the format selector.
//
// Returns:
//   - *resolvedAudio: the format.
//   - error: [links.ErrBadRef], [ErrBadOutput], the cookies' failure, or the run's failure.
func (s *Source) resolvePlay(ctx context.Context, ref, selector string) (*resolvedAudio, error) {
	file, err := s.resolveWay(ctx, ref, selector)
	if err == nil {
		return file, nil
	}

	if gone(err) && ctx.Err() == nil {
		s.cache.markGone(ref)
	}

	return nil, err
}

// resolveWay resolves a video's format without the browser cookies, then with them when that
// fails in a way they fix. Those failures are an age-restricted, members-only or private video,
// any other sign-in YouTube asks for, and a check that the viewer is not a bot.
//
// Parameters:
//   - ctx: bounds the runs.
//   - ref: the video ID.
//   - selector: the format selector.
//
// Returns:
//   - *resolvedAudio: the format.
//   - error: the last run's failure, or the cookies' failure.
func (s *Source) resolveWay(ctx context.Context, ref, selector string) (*resolvedAudio, error) {
	anonymous := runArgs{cookies: nil}
	if s.login.Cookies == nil {
		return s.resolve(ctx, ref, selector, anonymous)
	}

	needed := false

	if !s.cache.wantsCookies(ref) {
		file, err := s.resolve(ctx, ref, selector, anonymous)
		if err == nil {
			return file, nil
		}

		if !cookiesFix(err) || ctx.Err() != nil {
			return nil, err
		}

		// The bot check pauses resolves without cookies at once, and a video's own need for them
		// is kept once they resolve it.
		if errors.Is(err, ytdlp.ErrBotCheck) {
			s.cache.botChecked()
		} else {
			needed = true
		}
	}

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	file, err := s.resolve(ctx, ref, selector, args)
	if err != nil {
		return nil, err
	}

	if needed {
		s.cache.needCookies(ref)
	}

	return file, nil
}

// botChecked records that YouTube's bot check refused a resolve without cookies, so every video
// resolves with them for ten minutes.
func (c *resolveCache) botChecked() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.botUntil = c.now().Add(botPause)
}

// needCookies records that a video needed the browser cookies, for the session.
//
// Parameters:
//   - ref: the video ID.
func (c *resolveCache) needCookies(ref string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cookied[ref] = true
}

// wantsCookies reports whether a video resolves with the browser cookies first: one that
// needed them before, or any while the bot check's pause lasts.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether to skip the resolve without cookies.
func (c *resolveCache) wantsCookies(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cookied[ref] || c.now().Before(c.botUntil)
}

// cookiesFix reports whether a resolve without cookies failed in a way the account's cookies
// fix: YouTube asked to sign in, or the video is private.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it matches [ytdlp.ErrSignIn] or [ytdlp.ErrPrivate].
func cookiesFix(err error) bool {
	return errors.Is(err, ytdlp.ErrSignIn) || errors.Is(err, ytdlp.ErrPrivate)
}
