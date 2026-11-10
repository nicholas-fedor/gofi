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

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// feedSource is where a podcast's feed is fetched from, and how a failure shows the address.
type feedSource struct {
	// client sends the request: a [httpx.Private] client for a private feed.
	client *http.Client
	// redact hides the address in a failure. For a public feed it hides the query string and
	// user info. For a private one it hides everything but the address a private podcast's row
	// shows.
	redact func(err error) error
	// address is the feed's full address.
	address string
}

// AddPrivate subscribes to a private podcast, whose feed's token can be anywhere in its address,
// such as in its path. It opens the secrets store and fetches the feed. Then it records the
// podcast with its episodes. It keeps the full address in the store as one item and only what
// [private.Shown] shows of it in the database. The database keeps no other address from the feed, neither
// of the episodes' audio nor of the cover art. An episode whose GUID is an address keeps a hash
// of it instead. Nothing is fetched when the store does not open.
//
// Parameters:
//   - ctx: bounds opening the store, the fetch and the write.
//   - rawURL: the feed's full address.
//
// Returns:
//   - Podcast: the podcast added.
//   - error: [feed.ErrBadURL], [private.ErrTooLong], [private.ErrNoSecrets], [ErrExists], [feed.ErrFeedRefused],
//     [feed.ErrNotFeed], or the fetch, store or write failure, none of which shows the token.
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

// UseSecrets names how the library opens the secrets store, where it keeps the addresses of the
// private feeds. The library opens it once a private feed needs it, never for a public one. It
// keeps the store once it opens. A library that is given no way to open it refuses every private
// feed with [private.ErrNoSecrets].
//
// Parameters:
//   - open: opens the store the user chose, failing when it is not available.
func (l *Library) UseSecrets(open func(ctx context.Context) (secrets.Store, error)) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.open = open
}

// Seal moves the feed address of each podcast whose row still holds one with credentials, as
// [private.Is] tells, into the secrets store. [private.Seal] says what each row keeps then.
//
// The secrets store opens only when there is something to move. When it does not open, the rows
// are left as they are and keep working, and the next Seal tries again.
//
// Parameters:
//   - ctx: bounds opening the store, its calls, the write and the rebuild.
//
// Returns:
//   - private.Sealed: how many addresses moved, and how many are left.
//   - error: [private.ErrNoSecrets], [private.ErrTooLong], or the store, write or rebuild
//     failure, none of which shows an address.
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

// CountPrivate counts the private podcasts. They are those whose address is in the secrets
// store, and those whose row still holds an address with credentials until [Library.Seal] moves
// it.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - int: how many there are.
//   - error: the query failure.
func CountPrivate(ctx context.Context, db *store.Store) (int, error) {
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

// insertPrivate records a private podcast's row and what save writes. Then it keeps the full
// address in the secrets store. The store is called after the write commits, since a keyring call
// can wait on the user to unlock it. Called then, it holds up no other write. A failure to keep
// the address takes the row out again, even when ctx ends meanwhile.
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

// sourceOf returns where a podcast's feed is fetched from. For a public feed it is the address
// its row keeps. For a private feed it is the full one from the secrets store, fetched by a
// client that passes it to no other server.
//
// Parameters:
//   - ctx: bounds opening the store and reading the address.
//   - podcast: the podcast.
//
// Returns:
//   - feedSource: the address, the client and how a failure hides the address.
//   - error: [private.ErrNoSecrets], or the store's failure.
func (l *Library) sourceOf(ctx context.Context, podcast *Podcast) (feedSource, error) {
	if !podcast.Private {
		return feedSource{client: l.client, redact: httpx.Redact, address: podcast.FeedURL}, nil
	}

	creds, err := l.secretsStore(ctx)
	if err != nil {
		return feedSource{}, err
	}

	full, err := creds.Get(ctx, private.FeedItem(podcast.ID))
	if err != nil {
		return feedSource{}, fmt.Errorf("read the feed's address: %w", err)
	}

	return feedSource{client: l.private, redact: hiding(private.Shown(podcast.FeedURL)), address: full.Reveal()}, nil
}

// hiding returns how a failure to fetch a private feed hides its address. The failure shows
// shown in its place.
//
// Parameters:
//   - shown: what the failure shows.
//
// Returns:
//   - func(error) error: replaces the address in a [*url.Error].
func hiding(shown string) func(err error) error {
	return func(err error) error { return private.Hide(err, shown) }
}
