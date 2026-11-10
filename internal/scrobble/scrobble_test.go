// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestLabelOf covers the services' labels, which their own Label gives too, and a name gofi does
// not know, which names itself.
func TestLabelOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Last.fm", LabelOf(Lastfm))
	assert.Equal(t, listenBrainzService{}.Label(), LabelOf(ListenBrainz))
	assert.Equal(t, lastfmService{}.Label(), LabelOf(Lastfm))
	assert.Equal(t, "servers", LabelOf(Servers))
}

// The credentials of the fake services, distinctive so a test can look for them anywhere.
const (
	// lbToken is the ListenBrainz token.
	lbToken = "lb-token-SECRET-1111"
	// lbUser is the ListenBrainz account.
	lbUser = "nick-lb"
)

// fmAccount is the Last.fm API account and user the fake knows.
var fmAccount = lastfmtest.Account{
	Key: "fm-key-SECRET-2222", Secret: "fm-secret-SECRET-3333", User: "nick-fm", Session: "fm-session-SECRET-4444",
}

// openStore opens a database in a fresh directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// linkListenBrainz links ListenBrainz through [Link] with a token, as a sign-in ListenBrainz took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - token: the user token.
//   - user: the token's account.
//
// Returns:
//   - error: the secrets or database failure.
func linkListenBrainz(ctx context.Context, db *store.Store, creds secrets.Store, token secrets.Secret, user string) error {
	return Link(ctx, db, creds, listenBrainzService{root: ""}, &signin.Result{
		Secrets: map[string]secrets.Secret{itemListenBrainzToken: token},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// linkLastfm links Last.fm through [Link] with an API account and a session key, as a sign-in
// Last.fm took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - key: the API key.
//   - secret: the shared secret.
//   - session: the session key.
//   - user: the session's account.
//
// Returns:
//   - error: the secrets or database failure.
func linkLastfm(
	ctx context.Context, db *store.Store, creds secrets.Store, key, secret, session secrets.Secret, user string,
) error {
	return Link(ctx, db, creds, lastfmService{root: "", poll: 0}, &signin.Result{
		Secrets: map[string]secrets.Secret{itemLastfmKey: key, itemLastfmSecret: secret, itemLastfmSession: session},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// builtin are the built-in services on their default roots.
var builtin = Builtin(DefaultEndpoints())

// named returns the built-in service with a name.
//
// Parameters:
//   - t: the test.
//   - name: the service's name.
//
// Returns:
//   - Service: the service.
func named(t *testing.T, name string) Service {
	t.Helper()

	service, err := builtin.Named(name)
	require.NoError(t, err)

	return service
}

// angel is a local track of known length with its tags.
var angel = Track{
	Source: "local", Ref: "/music/angel.flac", Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
	Length: 6*time.Minute + 19*time.Second, Radio: false,
}
