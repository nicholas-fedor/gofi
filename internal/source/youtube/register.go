// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"net/http"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Connection is a YouTube account and the source built from it, or the reason the source could
// not be built.
type Connection struct {
	// Source is the account's source, which browses, searches and plays it, or nil when Err is
	// set.
	Source *Source
	// Err is why the source could not be built, such as a missing yt-dlp, or nil. It matches
	// [source.ErrSignIn] when signing in again fixes it.
	Err error
	// Acct is the account.
	Acct accounts.Account
}

// RegisterOptions is what [Register] builds the YouTube sources with.
type RegisterOptions struct {
	// Creds is the secrets store a Google account's client and sign-in are read from, or nil
	// when none was opened.
	Creds secrets.Store
	// Find looks for yt-dlp, as [ytdlp.FindRunner] does.
	Find func() (*ytdlp.Runner, error)
	// HTTP is the HTTP client the sources fetch the audio, the thumbnails and a Google account's
	// library over.
	HTTP *http.Client
	// Links takes the first source that plays, which plays the links remote commands name.
	Links *LinkHolder
	// Endpoints are where the sources reach Google and the media, the zero Endpoints for their
	// own.
	Endpoints Endpoints
}

// kit is what one YouTube source is built with.
type kit struct {
	// creds is the secrets store, or nil when none was opened.
	creds secrets.Store
	// runner runs yt-dlp, or is nil when it is not installed.
	runner *ytdlp.Runner
	// missing is why yt-dlp could not be found, or nil.
	missing error
	// http is the HTTP client.
	http *http.Client
	// ends are where the source reaches Google and the media.
	ends Endpoints
}

// Name is what gofi calls a YouTube source named after its kind, and the name a YouTube source
// added gets.
const Name = "YouTube"

// Register registers a YouTube source for every YouTube account, under the account's key, and
// offers each to opts.Links. Each source reaches its account as the account records: as an
// anonymous viewer, through browser cookies, or through a Google account, whose client and
// sign-in come from opts.Creds. A source whose yt-dlp is not installed, or whose sign-in cannot
// be read, comes back with the reason and registers nothing.
//
// Parameters:
//   - ctx: bounds the query and the credential reads.
//   - db: the database with the accounts.
//   - registrar: receives the sources.
//   - opts: the secrets store, how to find yt-dlp, the HTTP client and the holder of the source
//     that plays links.
//   - log: the logger for an account list that cannot be read and a missing yt-dlp.
//
// Returns:
//   - []Connection: the YouTube accounts' connections, in the order of the accounts.
func Register(
	ctx context.Context, db *store.Store, registrar accounts.Registrar, opts *RegisterOptions, log *zerolog.Logger,
) []Connection {
	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("YouTube is off")

		return nil
	}

	all = slices.DeleteFunc(all, func(acct accounts.Account) bool { return acct.Kind != accounts.KindYouTube })
	if len(all) == 0 {
		return nil
	}

	runner, missing := opts.Find()
	if missing != nil {
		log.Warn().Err(missing).Msg("YouTube is off")
	}

	tools := kit{creds: opts.Creds, runner: runner, missing: missing, http: opts.HTTP, ends: opts.Endpoints}
	conns := make([]Connection, 0, len(all))

	for i := range all {
		conns = append(conns, enlist(ctx, &all[i], &tools, registrar, opts.Links))
	}

	return conns
}

// enlist builds the source of a YouTube account as [Connect] does, registers it under the
// account's key when it built, in place of any source there, and offers it to links.
//
// Parameters:
//   - ctx: bounds a Google account's credential reads.
//   - acct: the account.
//   - tools: the secrets store, yt-dlp or why it is missing, and the HTTP client.
//   - registrar: receives the source.
//   - links: takes the source when none plays links yet.
//
// Returns:
//   - Connection: the account's connection, whose Err says why its source could not be built.
func enlist(
	ctx context.Context, acct *accounts.Account, tools *kit, registrar accounts.Registrar, links *LinkHolder,
) Connection {
	if tools.missing != nil {
		return Connection{Source: nil, Err: tools.missing, Acct: *acct}
	}

	src, err := Connect(ctx, tools.creds, acct, tools.runner, tools.http, tools.ends)
	if err != nil {
		return Connection{Source: nil, Err: err, Acct: *acct}
	}

	registrar.Register(acct.Key(), source.Player{Open: src, Seek: src, Warm: src, Report: nil})
	links.Offer(src)

	return Connection{Source: src, Err: nil, Acct: *acct}
}
