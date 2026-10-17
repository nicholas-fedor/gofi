// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// queueEditor reads and changes the live queue, as the playback controller does.
type queueEditor interface {
	// State returns the latest playback snapshot.
	State(ctx context.Context) (playback.State, error)
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
}

// accountAdmin changes the sources of the running gofi in-process. The running gofi holds the
// instance lock, so the source commands cannot change them while it runs. It changes the same
// records they do, and the live queue in place of the saved one, which the running gofi saves
// over.
type accountAdmin struct {
	// registry receives the playback source of each source the add flows add.
	registry accounts.Registrar
	// connector builds the servers the add flows add.
	connector accounts.Connector
	// queue is the playback controller.
	queue queueEditor
	// creds holds the secrets store.
	creds *secretsHolder
	// http sends the add flows' requests to servers.
	http *http.Client
	// db is the open store.
	db *store.Store
	// cfg is the settings.
	cfg *settings.Settings
	// keepFile keeps credentials in the encrypted secrets file once the user picks it, or is nil
	// when the admin cannot.
	keepFile keepFileFunc
	// scrobble names the API roots of ListenBrainz and Last.fm, which the link flows call.
	scrobble scrobble.Endpoints
	// videos finds yt-dlp for the YouTube sources the add flow adds, and checks it.
	videos videoTools
	// plexTV is plex.tv's address, which the Plex sign-ins go through.
	plexTV string
	// soundcloudListen is the loopback address a new SoundCloud sign-in listens on for the
	// browser, [soundcloud.ListenAddress] while gofi runs.
	soundcloudListen string
	// lastfmPoll is how often the Last.fm link asks whether the user allowed gofi.
	lastfmPoll time.Duration
}

// adminDeps is what [newAccountAdmin] builds the admin from.
type adminDeps struct {
	// creds is the secrets store opened at startup, or nil when it was not opened.
	creds secrets.Store
	// registry receives the playback source of each server the add flows add.
	registry accounts.Registrar
	// connector builds the servers the add flows add.
	connector accounts.Connector
	// queue is the playback controller.
	queue queueEditor
	// open opens the secrets store when startup did not, without asking for anything on the
	// terminal the TUI holds, or is nil when it cannot be opened at all.
	open func(ctx context.Context) (secrets.Store, error)
	// http sends the add flows' requests to servers.
	http *http.Client
	// db is the open store.
	db *store.Store
	// cfg is the settings.
	cfg *settings.Settings
	// keepFile keeps credentials in the encrypted secrets file once the user picks it, or is nil.
	keepFile keepFileFunc
	// scrobble names the API roots of ListenBrainz and Last.fm, which the link flows call.
	scrobble scrobble.Endpoints
	// videos finds yt-dlp for the YouTube sources the add flow adds, and checks it.
	videos videoTools
	// plexTV is plex.tv's address, which the Plex sign-ins go through.
	plexTV string
	// soundcloudListen is the loopback address a new SoundCloud sign-in listens on.
	soundcloudListen string
	// lastfmPoll is how often the Last.fm link asks whether the user allowed gofi.
	lastfmPoll time.Duration
}

// Settings the Sources view reads and changes.
const (
	// searchLocalKey keeps the music folders in search.
	searchLocalKey = "search.local"
	// libraryPathsKey lists the music folders.
	libraryPathsKey = "library.paths"
	// secretsBackendKey names where credentials are kept.
	secretsBackendKey = "secrets.backend"
)

// errNoSecrets is returned when the secrets store was not opened at startup and cannot be
// opened while the TUI runs, so no credential can be stored or deleted.
var errNoSecrets = errors.New("the secrets store is not open")

// The admin serves the Sources view, the controller is the live queue it edits, and a
// connected server is what the view tests.
var (
	_ SourceAdmin = (*accountAdmin)(nil)
	_ queueEditor = (*playback.Controller)(nil)
	_ describer   = sources.Server(nil)
)

// newAccountAdmin returns the admin of the running gofi's sources.
//
// Parameters:
//   - deps: the secrets store or how to open it, the registry, the connector, the HTTP client,
//     the playback controller, the store and the settings.
//
// Returns:
//   - *accountAdmin: the admin.
func newAccountAdmin(deps *adminDeps) *accountAdmin {
	return &accountAdmin{
		creds: newSecretsHolder(deps.creds, deps.open), registry: deps.registry, connector: deps.connector,
		http: deps.http, queue: deps.queue,
		db: deps.db, cfg: deps.cfg, keepFile: deps.keepFile, plexTV: deps.plexTV, scrobble: deps.scrobble,
		lastfmPoll: deps.lastfmPoll, videos: deps.videos, soundcloudListen: deps.soundcloudListen,
	}
}

// Accounts lists the servers the user added.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []accounts.Account: the servers, by name.
//   - error: the query failure.
func (a *accountAdmin) Accounts(ctx context.Context) ([]accounts.Account, error) {
	return accounts.List(ctx, a.db) //nolint:wrapcheck // accounts errors already say what failed.
}

// Backend reads where credentials are kept.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - string: the secrets.backend setting, keyring or file.
//   - error: the settings failure.
func (a *accountAdmin) Backend(ctx context.Context) (string, error) {
	backend, err := a.cfg.Get(ctx, secretsBackendKey)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", secretsBackendKey, err)
	}

	return backend.Text, nil
}

// Folders reads the music folders.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - []string: the folders.
//   - error: the settings failure.
func (a *accountAdmin) Folders(ctx context.Context) ([]string, error) {
	folders, err := a.cfg.Paths(ctx, libraryPathsKey)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", libraryPathsKey, err)
	}

	return folders, nil
}

// Remove deletes a server's credentials and its record, then its songs from the live queue,
// which the running gofi saves. A server whose credentials cannot be deleted stays, and so do
// its songs.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//
// Returns:
//   - error: errNoSecrets or the failure to open the secrets store, [accounts.ErrNoAccount],
//     or the secrets, database or controller failure.
func (a *accountAdmin) Remove(ctx context.Context, key string) error {
	acct, err := a.find(ctx, key)
	if err != nil {
		return err
	}

	// A source with no credentials, such as YouTube with no account or with browser cookies, is
	// removed without the secrets store.
	var creds secrets.Store

	if len(acct.Fields) > 0 {
		creds, err = a.creds.get(ctx)
		if err != nil {
			return fmt.Errorf("remove %s: %w", key, err)
		}
	}

	err = accounts.Remove(ctx, a.db, creds, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return a.forget(ctx, key)
}

// SetInSearch records whether a search of every source asks the music folders or a server.
// Nothing reaches a server or the secrets store.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: [sources.LocalKey] for the music folders, or the server's key.
//   - on: whether the source is in search.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the database failure.
func (a *accountAdmin) SetInSearch(ctx context.Context, key string, on bool) error {
	if key == sources.LocalKey {
		_, err := a.cfg.Set(ctx, searchLocalKey, []string{strconv.FormatBool(on)})
		if err != nil {
			return fmt.Errorf("set %s in search: %w", key, err)
		}

		return nil
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return err
	}

	return accounts.SetInSearch(ctx, a.db, acct.ID, on) //nolint:wrapcheck // accounts errors already say what failed.
}

// find returns the account of the server with key.
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the server's key.
//
// Returns:
//   - accounts.Account: the account.
//   - error: [accounts.ErrNoAccount], or the query failure.
func (a *accountAdmin) find(ctx context.Context, key string) (accounts.Account, error) {
	all, err := accounts.List(ctx, a.db)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	for i := range all {
		if all[i].Key() == key {
			return all[i], nil
		}
	}

	return accounts.Account{}, fmt.Errorf("%w: %s", accounts.ErrNoAccount, key)
}

// forget removes a server's songs from the live queue. The current song goes last, so playback
// moves on to a song of another source rather than to the next of the removed server's. A song
// already gone from the queue is skipped.
//
// Parameters:
//   - ctx: bounds the controller calls.
//   - key: the server's key.
//
// Returns:
//   - error: the controller failure.
func (a *accountAdmin) forget(ctx context.Context, key string) error {
	st, err := a.queue.State(ctx)
	if err != nil {
		return fmt.Errorf("remove %s songs from the queue: %w", key, err)
	}

	ids := make([]uint64, 0, len(st.Queue))
	current := false

	for i := range st.Queue {
		entry := &st.Queue[i]

		switch {
		case entry.Item.Source != key:
			continue
		case entry.ID == st.Current:
			current = true
		default:
			ids = append(ids, entry.ID)
		}
	}

	if current {
		ids = append(ids, st.Current)
	}

	for _, id := range ids {
		err = a.queue.Remove(ctx, id)
		if err != nil && !errors.Is(err, playback.ErrNotFound) {
			return fmt.Errorf("remove %s songs from the queue: %w", key, err)
		}
	}

	return nil
}
