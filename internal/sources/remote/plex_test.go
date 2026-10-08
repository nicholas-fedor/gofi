// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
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

	tracks, err := library.AlbumTracks(ctx, db, acct.ID, "Band", "Album 4")
	require.NoError(t, err)
	require.Len(t, tracks, 3)
	assert.Equal(t, "/library/parts/4-0/1/file.flac", tracks[0].Ref)

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	stream, err := server.Source().Open(ctx, tracks[0].Ref)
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
	db, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	_, err = server.Describe(ctx)
	require.NoError(t, err)

	fake.Restart()

	_, err = server.Page(ctx, 0, 2)
	require.NoError(t, err)
	assert.Zero(t, fake.Lookups(), "a new transient token needs no trip to plex.tv")
	assert.Equal(t, 2, fake.StoredUses(), "one trade before the restart and one after")

	_ = db
}

// TestPlexWithoutTransientTokens covers a server that refuses to issue transient tokens: the
// sync uses the stored token and asks for a transient one only once.
func TestPlexWithoutTransientTokens(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{plexPageSize + 2, 3})
	fake.RefuseTransient()

	db, creds, acct := plexFixture(t, fake)

	report, err := Sync(t.Context(), db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.Equal(t, plexPageSize+5, report.Result.Added)
	assert.Equal(t, 1, fake.TradeAttempts(), "a refusal is not asked again")
	assert.Zero(t, fake.Lookups())
}

// TestPlexRenewsServerToken covers the server refusing the stored token: gofi looks up the
// server's current token on plex.tv once, keeps it, and carries on.
func TestPlexRenewsServerToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	db, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	fake.Expire()

	report, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.Equal(t, 2, report.Result.Added)
	assert.Equal(t, 1, fake.Lookups(), "parallel pages look the new token up once")

	token, err := creds.Get(ctx, secrets.Item(acct.ID, FieldPlexToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the new server token is kept")
}

// TestPlexRevokedSignIn covers gofi's sign-in being revoked: the sync fails and says to sign in
// again.
func TestPlexRevokedSignIn(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	db, creds, acct := plexFixture(t, fake)

	fake.Expire()
	fake.Revoke()

	_, err := Sync(t.Context(), db, creds, &acct, httpx.NewClient(), nil)
	require.ErrorIs(t, err, ErrSignedOut)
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
