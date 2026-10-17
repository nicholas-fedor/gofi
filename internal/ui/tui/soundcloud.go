// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// soundcloudHost is what the sidebar names a SoundCloud source's host.
const soundcloudHost = "soundcloud.com"

// registerSoundCloud registers a SoundCloud source for every SoundCloud account, under the
// account's key, and returns the sources the TUI lists for them, as registerYouTube does for
// YouTube. Each source is built once, so one session spends the account's refresh tokens. A
// source whose sign-in cannot be read, such as while no secrets store is open, is listed with the
// reason and registers nothing.
//
// Parameters:
//   - ctx: bounds the query and the credential reads.
//   - db: the database with the accounts.
//   - registry: receives the sources.
//   - creds: the secrets store startup opened, or nil.
//   - client: the HTTP client.
//   - log: the logger for an account list that cannot be read.
//
// Returns:
//   - []Source: the SoundCloud sources, in the order of the accounts.
func registerSoundCloud(
	ctx context.Context, db *store.Store, registry *sources.Registry, creds secrets.Store, client *http.Client,
	log *zerolog.Logger,
) []Source {
	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("SoundCloud is off")

		return nil
	}

	all = slices.DeleteFunc(all, func(acct accounts.Account) bool { return acct.Kind != accounts.KindSoundCloud })

	list := make([]Source, 0, len(all))

	for i := range all {
		src := Source{
			Browser: nil, Lists: nil, Searcher: nil, Art: nil, Err: nil, Sorts: []sources.AlbumSort{sources.SortAdded},
			Key: remote.Key(&all[i]), Name: soundcloudName(all[i].Name), Kind: all[i].Kind, Host: soundcloudHost,
			Status: StatusUnchecked, InSearch: all[i].InSearch, PlaylistsOnly: true,
		}

		sc, connectErr := soundcloud.Connect(ctx, creds, &all[i], client)
		if connectErr != nil {
			down := unavailable{err: connectErr}

			src.Err, src.Status = connectErr, statusOf(connectErr)
			src.Browser, src.Lists, src.Searcher = down, down, down
		} else {
			registry.Register(src.Key, sc)

			src.Browser, src.Lists, src.Searcher, src.Art = sc, sc, sc, sc
		}

		list = append(list, src)
	}

	return list
}

// soundcloudName returns what the TUI calls a SoundCloud source: SoundCloud for a source named
// after its kind in any case, as gofi source add soundcloud names it, and a name the user chose
// as it is.
//
// Parameters:
//   - name: the account's name.
//
// Returns:
//   - string: the display name.
func soundcloudName(name string) string {
	if strings.EqualFold(name, accounts.KindSoundCloud) {
		return soundcloud.Name
	}

	return name
}
