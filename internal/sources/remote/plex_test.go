// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"io"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// plexFixture adds a Plex source for the fake, as gofi source add plex would after sign-in.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Plex.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func plexFixture(t *testing.T, fake *plextest.Fake) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Kind: KindPlex, Name: "den", URL: fake.URL(), Server: KindPlex,
		Extra: map[string]string{ExtraPlexClient: "client-1", ExtraPlexMachine: plextest.Machine, ExtraPlexTV: fake.URL()},
	}

	added, err := accounts.Add(t.Context(), db, creds, &acct, map[string]secrets.Secret{
		FieldPlexToken: secrets.New(fake.ServerToken()), FieldPlexAccount: secrets.New("account-token-1"),
	})
	require.NoError(t, err)

	return db, creds, added
}

// plexCalls returns one of each call that browses or searches a Plex server, so token tests can
// show that every kind renews the token the same way. The library the calls expect holds at
// least one album in its first music library.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server.
//
// Returns:
//   - map[string]func() error: the calls by name.
func plexCalls(ctx context.Context, server Server) map[string]func() error {
	return map[string]func() error{
		"albums": func() error {
			_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2})

			return err
		},
		"artist's albums": func() error {
			_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "310", Offset: 0, Limit: 2})

			return err
		},
		"album tracks": func() error {
			_, err := server.AlbumTracks(ctx, "320")

			return err
		},
		"search": func() error {
			_, err := server.Search(ctx, "3-0", 5)

			return err
		},
	}
}

// TestPlexSync covers a sync spanning two music libraries with pages that cross from one to the
// next, and the tracks playing from their part keys.
func TestPlexSync(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{plexPageSize + 2, 3})
	db, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	report, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.Equal(t, plexPageSize+5, report.Result.Added)
	assert.Equal(t, 1, fake.StoredUses(), "only the trade uses the stored token, the rest a transient one")
	assert.Equal(t, 2, fake.Counts(), "each library is counted once, however many pages run at once")

	track, err := library.TrackAt(ctx, db, library.RemotePath(acct.ID, "/library/parts/4-0/1/file.flac"))
	require.NoError(t, err)
	assert.Equal(t, "/library/parts/4-0/1/file.flac", track.Ref)
	assert.Equal(t, "Album 4", track.Album)

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	stream, err := server.Source().Open(ctx, track.Ref)
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))
}

// TestPlexTransientEndsWithRestart covers a server restart ending the transient token, which
// trades the stored token again without renewing through plex.tv.
func TestPlexTransientEndsWithRestart(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	_, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	_, err = server.Describe(ctx)
	require.NoError(t, err)

	fake.Restart()

	page, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)
	assert.Zero(t, fake.Lookups(), "a new transient token needs no trip to plex.tv")
	assert.Equal(t, 2, fake.StoredUses(), "one trade before the restart and one after")
}

// TestPlexWithoutTransientTokens covers a server that refuses to issue transient tokens:
// browsing and searching use the stored token and ask for a transient one only once.
func TestPlexWithoutTransientTokens(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{3, 2})
	fake.RefuseTransient()

	_, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	for name, call := range plexCalls(ctx, server) {
		require.NoError(t, call(), name)
	}

	page, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 2, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"322", "420"}, refs(page.Items))
	assert.Equal(t, 1, fake.TradeAttempts(), "a refusal is not asked again")
	assert.Zero(t, fake.Lookups())
}

// TestPlexRenewsServerTokenOnce covers the server refusing the stored token while album pages,
// an artist's albums, an album's tracks and a search all run at once: gofi looks the server's
// current token up on plex.tv once for all of them, keeps it, and every call carries on.
func TestPlexRenewsServerTokenOnce(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{3, 2})
	fake.RefuseTransient()

	_, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	fake.Expire()

	calls := make([]func() error, 0, 8)
	for offset := range 4 {
		calls = append(calls, func() error {
			_, pageErr := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: offset, Limit: 2})

			return pageErr
		})
	}

	for _, call := range plexCalls(ctx, server) {
		calls = append(calls, call)
	}

	var wg sync.WaitGroup

	start := make(chan struct{})
	failures := make([]error, len(calls))

	for i, call := range calls {
		wg.Go(func() {
			<-start

			failures[i] = call()
		})
	}

	close(start)
	wg.Wait()

	for i, failure := range failures {
		require.NoError(t, failure, "call %d", i)
	}

	assert.Equal(t, 1, fake.Lookups(), "calls that all see the expired token look the new one up once")

	token, err := creds.Get(ctx, secrets.Item(acct.ID, FieldPlexToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the new server token is kept")
}

// TestPlexRevokedSignIn covers gofi's sign-in being revoked: browsing and searching fail and say
// to sign in again.
func TestPlexRevokedSignIn(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"albums", "artist's albums", "album tracks", "search"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := plextest.New(t, 0, [2]int{2, 0})
			fake.RefuseTransient()

			_, creds, acct := plexFixture(t, fake)

			server, err := Connect(t.Context(), creds, &acct, httpx.NewClient())
			require.NoError(t, err)

			fake.Expire()
			fake.Revoke()

			call := plexCalls(t.Context(), server)[name]
			for range 3 {
				require.ErrorIs(t, call(), ErrSignedOut)
			}

			assert.Equal(t, 1, fake.Lookups(), "a revoked sign-in is not looked up again")
		})
	}
}

// TestPlexRenewsAfterTransientRefusal covers a server that refuses transient tokens and later
// rotates its token: gofi still looks the new token up on plex.tv and carries on.
func TestPlexRenewsAfterTransientRefusal(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	_, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	albums := plexCalls(ctx, server)["albums"]
	require.NoError(t, albums(), "the first call learns that the server issues no transient tokens")

	fake.Expire()

	require.NoError(t, albums())
	assert.Equal(t, 1, fake.Lookups())
}

// TestPlexTokenWaitHonorsContext covers a call waiting for another call's token renewal: it gives
// up when its own context ends instead of waiting for the renewal.
func TestPlexTokenWaitHonorsContext(t *testing.T) {
	t.Parallel()

	server, _ := plexBrowser(t, [2]int{1, 0})
	server.tokens <- struct{}{}

	t.Cleanup(func() { <-server.tokens })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for name, call := range map[string]func() error{
		"current": func() error {
			_, err := server.Current(ctx)

			return err
		},
		"refresh": func() error {
			_, err := server.Refresh(ctx)

			return err
		},
	} {
		require.ErrorIs(t, call(), context.Canceled, name)
	}
}

// TestNewPlexServer covers the refusals for missing details and bad addresses.
func TestNewPlexServer(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{
		Kind: KindPlex, Name: "den", URL: "https://den.example:32400",
		Extra: map[string]string{ExtraPlexClient: "c", ExtraPlexMachine: "m"},
	}
	fields := map[string]secrets.Secret{FieldPlexToken: secrets.New("t"), FieldPlexAccount: secrets.New("a")}
	client := httpx.NewClient()

	_, err := newPlexServer(&acct, fields, secretstest.NewMemory(), client)
	require.NoError(t, err)

	_, err = newPlexServer(&acct, map[string]secrets.Secret{}, secretstest.NewMemory(), client)
	require.ErrorIs(t, err, ErrMissingDetails)

	_, err = newPlexServer(&acct, map[string]secrets.Secret{FieldPlexToken: secrets.New("t")}, secretstest.NewMemory(), client)
	require.ErrorIs(t, err, ErrMissingDetails, "no account token")

	bad := acct
	bad.URL = "den.example"
	_, err = newPlexServer(&bad, fields, secretstest.NewMemory(), client)
	require.ErrorIs(t, err, plex.ErrBadResponse)

	badTV := acct
	badTV.Extra = map[string]string{ExtraPlexClient: "c", ExtraPlexMachine: "m", ExtraPlexTV: "::"}
	_, err = newPlexServer(&badTV, fields, secretstest.NewMemory(), client)
	require.ErrorIs(t, err, plex.ErrBadResponse)
}

// TestPlexTrack covers a track without a file being listed under its rating key.
func TestPlexTrack(t *testing.T) {
	t.Parallel()

	track := plexTrack(&plex.Track{RatingKey: "9", Title: "Exchange", GrandparentTitle: "Massive Attack"})
	assert.Equal(t, "item:9", track.Ref)
	assert.Equal(t, "Massive Attack", track.Artist)
}
