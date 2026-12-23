// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Resolver resolves the videos of one source to the audio formats gofi plays, through yt-dlp.
//
// It keeps the formats while their URLs are fresh, the resolves in flight, and the videos YouTube
// reports unavailable. It reads the source's browser cookies only when YouTube asks for them. It is
// safe for concurrent use.
type Resolver struct {
	// resolveCache keeps the resolved formats while their URLs are fresh, and the videos YouTube
	// reports unavailable, and its Drop and MarkGone are the resolver's.
	*resolveCache

	// runner runs yt-dlp.
	runner *ytdlp.Runner
	// slots holds a token for each warm that resolves, two at most.
	slots chan struct{}
	// cookies returns the arguments of a run with the source's browser cookies, or is nil for a
	// source that reads YouTube as an anonymous viewer.
	cookies func() (ytdlp.Args, error)
	// trusts reports whether gofi fetches media from an address itself.
	trusts func(target *url.URL) bool
	// lookup returns a host's addresses in DNS.
	lookup func(ctx context.Context, host string) ([]string, error)
	// proxied reports whether gofi fetches media at an address through a proxy.
	proxied func(target *url.URL) bool
}

// botPause is how long every resolve of a source runs with its browser cookies once YouTube's
// bot check refused one without them.
const botPause = 10 * time.Minute

// New returns a resolver with an empty cache.
//
// Parameters:
//   - runner: runs yt-dlp.
//   - cookies: returns the arguments of a run with the source's browser cookies, resolving the
//     browser and profile for each run, or nil for a source without cookies.
//   - trusts: reports whether gofi fetches media from an address itself.
//   - lookup: returns the addresses in DNS of a host whose name ends with a dot, such as
//     [net.Resolver.LookupHost]. It fails with a [net.DNSError] when the host has none.
//   - proxied: reports whether gofi fetches media at an address through a proxy.
//
// Returns:
//   - *Resolver: the resolver.
func New(
	runner *ytdlp.Runner, cookies func() (ytdlp.Args, error), trusts func(target *url.URL) bool,
	lookup func(ctx context.Context, host string) ([]string, error), proxied func(target *url.URL) bool,
) *Resolver {
	return &Resolver{
		runner: runner, resolveCache: newResolveCache(time.Now), cookies: cookies, trusts: trusts, lookup: lookup,
		proxied: proxied,
		// The buffer is the cap on the warms that resolve at once.
		slots: make(chan struct{}, warmSlots),
	}
}

// Renew replaces a format whose URL YouTube refused with a fresh one of the same format. That is
// the one the cache keeps when another open renewed it already. Otherwise it is a new resolve,
// which the cache keeps in place of the refused one.
//
// Parameters:
//   - ctx: bounds the resolve.
//   - ref: the video ID.
//   - file: the refused format.
//   - size: the size of the file the stream was reading, or -1 when unknown.
//
// Returns:
//   - *Audio: the fresh format.
//   - error: [ErrFormatChanged] when the format now serves another file, or the run's failure.
func (r *Resolver) Renew(ctx context.Context, ref string, file *Audio, size int64) (*Audio, error) {
	r.Drop(ref, file)

	fresh, ok := r.fresh(ref)
	if !ok || fresh.FormatID != file.FormatID {
		var err error

		fresh, err = r.resolvePlay(ctx, ref, file.FormatID)
		if err != nil {
			return nil, fmt.Errorf("renew audio link: %w", err)
		}

		r.keep(ref, fresh)
	}

	if !fresh.Fetchable() || (size >= 0 && fresh.Size >= 0 && fresh.Size != size) {
		return nil, fmt.Errorf("renew audio link: %w", ErrFormatChanged)
	}

	return fresh, nil
}

// resolvePlay resolves a video's format for playback.
//
// A source that reads browser cookies resolves without them first, since yt-dlp then reads no
// cookies and asks YouTube less. It resolves again with them only when YouTube refuses in a way the
// account fixes. Those refusals are an age-restricted, members-only, or private video, any other
// sign-in YouTube asks for, and a check that the viewer is not a bot.
//
// A video the cookies resolved after such a refusal resolves with them from then on, for the
// session. After the bot check, every video does for ten minutes.
//
// A video YouTube reports removed, private, or blocked is marked unavailable. One that asks to sign
// in, or whose run was cut short, is not.
//
// Parameters:
//   - ctx: bounds the runs.
//   - ref: the video ID.
//   - selector: the format selector.
//
// Returns:
//   - *Audio: the format.
//   - error: an error for a bad ref, [ytdlp.ErrBadOutput], the cookies' failure, or the run's failure.
func (r *Resolver) resolvePlay(ctx context.Context, ref, selector string) (*Audio, error) {
	file, err := r.resolveWay(ctx, ref, selector)
	if err == nil {
		return file, nil
	}

	if gone(err) && ctx.Err() == nil {
		r.MarkGone(ref)
	}

	return nil, err
}

// resolveWay resolves a video's format without the browser cookies and then with them when that
// fails in a way they fix.
//
// Those failures are an age-restricted, members-only, or private video, any other sign-in YouTube
// asks for, and a check that the viewer is not a bot.
//
// Parameters:
//   - ctx: bounds the runs.
//   - ref: the video ID.
//   - selector: the format selector.
//
// Returns:
//   - *Audio: the format.
//   - error: the last run's failure, or the cookies' failure.
func (r *Resolver) resolveWay(ctx context.Context, ref, selector string) (*Audio, error) {
	anonymous := ytdlp.Args{}
	if r.cookies == nil {
		return r.resolve(ctx, ref, selector, anonymous)
	}

	needed := false

	if !r.wantsCookies(ref) {
		file, err := r.resolve(ctx, ref, selector, anonymous)
		if err == nil {
			return file, nil
		}

		if !cookiesFix(err) || ctx.Err() != nil {
			return nil, err
		}

		// A bot check at once pauses every resolve that runs without cookies. A video's own need
		// for them is kept once they resolve it.
		if errors.Is(err, ytdlp.ErrBotCheck) {
			r.botChecked()
		} else {
			needed = true
		}
	}

	args, err := r.cookies()
	if err != nil {
		return nil, err
	}

	file, err := r.resolve(ctx, ref, selector, args)
	if err != nil {
		return nil, err
	}

	if needed {
		r.needCookies(ref)
	}

	return file, nil
}

// cookiesFix reports whether a resolve without cookies failed in a way the account's cookies fix,
// because YouTube asked to sign in or the video is private.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it matches [ytdlp.ErrSignIn] or [ytdlp.ErrPrivate].
func cookiesFix(err error) bool {
	return errors.Is(err, ytdlp.ErrSignIn) || errors.Is(err, ytdlp.ErrPrivate)
}
