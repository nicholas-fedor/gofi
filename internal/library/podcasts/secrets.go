// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// StartOptions is what [Start] readies the podcasts with.
type StartOptions struct {
	// Creds is the secrets store startup opened, or nil when none was opened.
	Creds secrets.Store
	// OpenNow opens the secrets store the settings name before the TUI takes the terminal. It
	// asks for the secrets file's passphrase on the terminal.
	OpenNow func(ctx context.Context) (secrets.Store, error)
	// OpenLater opens the secrets store the settings name without asking for anything, once the TUI
	// has taken the terminal.
	OpenLater func(ctx context.Context) (secrets.Store, error)
	// HTTP is the HTTP client the podcasts fetch their feeds over.
	HTTP *http.Client
}

// AddPrivate subscribes to a private podcast, whose feed's token can be anywhere in its address,
// such as in its path.
//
// It opens the secrets store, fetches the feed, and records the podcast with its episodes. It keeps
// the full address in the store as one item and only what [private.Shown] shows of it in the
// database. The database also keeps no address of the episodes' audio or the cover art.
//
// An episode whose GUID is an address keeps a hash of it instead.
//
// AddPrivate fetches nothing when the store does not open.
//
// Parameters:
//   - ctx: bounds opening the store, the fetch, and the write.
//   - rawURL: the feed's full address.
//
// Returns:
//   - Podcast: the podcast added.
//   - error: [feed.ErrBadURL], [private.ErrTooLong], [private.ErrNoSecrets], [ErrExists], [feed.ErrFeedRefused],
//     [feed.ErrNotFeed], or the fetch, store, or write failure, all without the token.
func (l *Library) AddPrivate(ctx context.Context, rawURL string) (Podcast, error) {
	rawURL = strings.TrimSpace(rawURL)

	err := private.Check(rawURL)
	if err != nil {
		return Podcast{}, err
	}

	creds, err := l.secretsStore(ctx)
	if err != nil {
		return Podcast{}, err
	}

	kept := private.Kept(rawURL)

	err = l.checkNew(ctx, kept)
	if err != nil {
		return Podcast{}, err
	}

	shown := private.Shown(kept)

	got, err := feed.Fetch(ctx, l.private, rawURL, feed.Validators{ETag: "", LastModified: ""}, hiding(shown))
	if err != nil {
		return Podcast{}, err //nolint:wrapcheck // The feed package says what failed.
	}

	stored, found := strip(got.Feed)

	id, err := l.insertPrivate(ctx, creds, kept, rawURL, func(tx *sql.Tx, id int64) error {
		_, saveErr := l.save(ctx, tx, id, stored, got.Validators, shown)

		return saveErr
	})
	if err != nil {
		return Podcast{}, err
	}

	l.places.remember(id, found)

	return Get(ctx, l.db, id)
}

// Seal moves the feed address of each podcast whose row still has one with credentials into the
// secrets store, and leaves in the row what [private.Seal] says.
//
// The secrets store opens only when there is something to move. When it does not open, the rows
// are left as they are and keep working, and the next Seal tries again.
//
// Parameters:
//   - ctx: bounds opening the store, its calls, the write, and the rebuild.
//
// Returns:
//   - private.Sealed: how many addresses moved, and how many are left.
//   - error: [private.ErrNoSecrets], [private.ErrTooLong], or the store, write, or rebuild failure,
//     all without the address.
func (l *Library) Seal(ctx context.Context) (private.Sealed, error) {
	all, err := List(ctx, l.db)
	if err != nil {
		return private.Sealed{Moved: 0, Left: 0}, err
	}

	open := make([]private.Feed, 0, len(all))

	for i := range all {
		if !all[i].Private && private.Is(all[i].FeedURL) {
			open = append(open, private.Feed{Title: all[i].Title, FeedURL: all[i].FeedURL, ID: all[i].ID})
		}
	}

	if len(open) == 0 {
		return private.Sealed{Moved: 0, Left: 0}, nil
	}

	creds, err := l.secretsStore(ctx)
	if err != nil {
		return private.Sealed{Moved: 0, Left: len(open)}, err
	}

	return private.Seal(ctx, l.db, creds, open)
}

// UseSecrets names how the library opens the secrets store, where it keeps the addresses of the
// private feeds.
//
// The library opens it once a private feed needs it and never for a public one, and keeps the store
// once it opens. A library that is given no way to open it refuses every private feed with
// [private.ErrNoSecrets].
//
// Parameters:
//   - open: opens the store the user chose, failing when it is not available.
func (l *Library) UseSecrets(open func(ctx context.Context) (secrets.Store, error)) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.open = open
}

// countPrivate counts the private podcasts. They are those whose address is in the secrets
// store, and those whose row still has an address with credentials until [Library.Seal] moves
// it.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - int: how many there are.
//   - error: the query failure.
func countPrivate(ctx context.Context, db *store.Store) (int, error) {
	all, err := List(ctx, db)
	if err != nil {
		return 0, err
	}

	count := 0

	for i := range all {
		if all[i].Private || private.Is(all[i].FeedURL) {
			count++
		}
	}

	return count, nil
}

// insertPrivate records a private podcast's row and what save writes.
//
// Then it keeps the full address in the secrets store. The store is called after the write commits,
// since a keyring call can wait on the user to unlock it and would hold up every other write. A
// failure to keep the address takes the row out again, even when ctx ends meanwhile.
//
// Parameters:
//   - ctx: bounds the write and the store's call.
//   - creds: the secrets store.
//   - kept: what the row keeps of the address.
//   - rawURL: the full address.
//   - save: writes the podcast's details and episodes once its row has an ID.
//
// Returns:
//   - int64: the podcast's ID.
//   - error: [ErrExists], or the write or store failure.
func (l *Library) insertPrivate(
	ctx context.Context, creds secrets.Store, kept, rawURL string, save func(tx *sql.Tx, id int64) error,
) (int64, error) {
	var id int64

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		insertErr := tx.QueryRowContext(ctx, `INSERT INTO podcasts (feed_url, title, added, private)
			VALUES (?, '', ?, 1) ON CONFLICT (feed_url) DO NOTHING RETURNING id`, kept, l.now().Unix()).Scan(&id)
		if errors.Is(insertErr, sql.ErrNoRows) {
			return ErrExists
		}

		if insertErr != nil {
			return fmt.Errorf("insert: %w", insertErr)
		}

		return save(tx, id)
	})
	if err != nil {
		return 0, fmt.Errorf("add podcast: %w", err)
	}

	err = creds.Set(ctx, map[string]secrets.Secret{private.FeedItem(id): secrets.New(rawURL)})
	if err != nil {
		return 0, errors.Join(
			fmt.Errorf("add podcast: keep the feed's address: %w", err),
			remove(context.WithoutCancel(ctx), l.db, id),
		)
	}

	return id, nil
}

// secretsStore returns the secrets store, opening it the first time.
//
// Parameters:
//   - ctx: bounds opening it.
//
// Returns:
//   - secrets.Store: the store.
//   - error: [private.ErrNoSecrets], with why the store did not open.
//
//nolint:ireturn // The store is the backend the user chose.
func (l *Library) secretsStore(ctx context.Context) (secrets.Store, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.creds != nil {
		return l.creds, nil
	}

	if l.open == nil {
		return nil, private.ErrNoSecrets
	}

	creds, err := l.open(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", private.ErrNoSecrets, err)
	}

	l.creds = creds

	return creds, nil
}

// hiding returns how a failure to fetch a private feed hides its address, with shown in its place.
//
// Parameters:
//   - shown: what the failure shows.
//
// Returns:
//   - func(error) error: replaces the address in a [*url.Error].
func hiding(shown string) func(err error) error {
	return func(err error) error { return private.Hide(err, shown) }
}

// Start readies the podcasts in db at startup and returns them. The source that plays their
// episodes, the refresher, and the socket's commands use them.
//
// The private feeds' addresses live in the secrets store startup opened. When startup opened none
// and there are private podcasts, Start opens it before the TUI takes the terminal, so it can ask
// for the secrets file's passphrase. Without private podcasts, or when that open fails, the store
// opens on first need without asking, and a secrets file then fails closed.
//
// The rows that still have a private feed's address move to the store before anything fetches a
// feed.
//
// Parameters:
//   - ctx: bounds the count, the open, and the move.
//   - db: the database with the podcasts.
//   - opts: the secrets store startup opened, how to open it now and later, and the HTTP client.
//   - log: receives the move and its failure, and the failure to open the store.
//
// Returns:
//   - *Library: the podcasts.
//   - secrets.Store: the secrets store startup opened, now or before, or nil.
//
//nolint:ireturn // The store is the backend the user chose.
func Start(ctx context.Context, db *store.Store, opts *StartOptions, log *zerolog.Logger) (*Library, secrets.Store) {
	pods := NewLibrary(db, opts.HTTP)
	creds := useSecrets(ctx, db, pods, opts, log)

	sealed, err := pods.Seal(ctx)

	switch {
	case err != nil && sealed.Left > 0:
		log.Warn().Err(err).Int("podcasts", sealed.Left).Msg("private podcast feeds stay in the database")
	case err != nil && sealed.Moved > 0:
		log.Warn().Err(err).Msg("moved the private podcast feeds, but could not rewrite the database")
	case err != nil:
		log.Warn().Err(err).Msg("could not check for private podcast feeds in the database")
	case sealed.Moved > 0:
		log.Info().Int("podcasts", sealed.Moved).Msg("moved the private podcast feeds to the secrets store")
	default:
	}

	return pods, creds
}

// useSecrets gives the podcasts the secrets store their private feeds' addresses live in, as
// [Start] describes.
//
// Parameters:
//   - ctx: bounds the count and the open.
//   - db: the database with the podcasts.
//   - pods: the podcasts.
//   - opts: the secrets store startup opened, and how to open it now and later.
//   - log: receives the failure to open the store.
//
// Returns:
//   - secrets.Store: the store opened, now or before, or nil.
//
//nolint:ireturn // The store is the backend the user chose.
func useSecrets(
	ctx context.Context, db *store.Store, pods *Library, opts *StartOptions, log *zerolog.Logger,
) secrets.Store {
	creds := opts.Creds

	if creds == nil {
		count, err := countPrivate(ctx, db)
		if err == nil && count > 0 {
			creds, err = opts.OpenNow(ctx)
		}

		if err != nil {
			creds = nil

			log.Warn().Err(err).Int("podcasts", count).Msg("private podcasts are off")
		}
	}

	if creds == nil {
		pods.UseSecrets(opts.OpenLater)

		return nil
	}

	opened := creds

	pods.UseSecrets(func(context.Context) (secrets.Store, error) { return opened, nil })

	return creds
}
