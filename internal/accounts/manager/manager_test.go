// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// removals records the keys a manager tells of removing.
type removals struct {
	// err is what each call returns.
	err error
	// keys lists the keys told, in order.
	keys []string
}

// managerFixture holds a manager over a fresh database with two servers, and what it changes.
type managerFixture struct {
	// manager is the manager.
	manager *Manager
	// creds is the secrets store.
	creds *secretstest.Memory
	// removed records the removals the manager tells of.
	removed *removals
	// registry lists the sources the manager builds.
	registry *source.Registry
	// db is the database.
	db *store.Store
	// cfg is the settings.
	cfg *settings.Settings
	// navidrome is the key of the Navidrome server.
	navidrome string
	// jellyfin is the key of the Jellyfin server.
	jellyfin string
	// opened records the servers the connector built, as name=token.
	opened []string
}

// errController is a controller that stopped taking commands.
var errController = errors.New("controller stopped")

// navidrome returns a source to add.
//
// Returns:
//   - *accounts.Account: the source.
func navidrome() *accounts.Account {
	return &accounts.Account{
		Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick", Server: "navidrome",
		Extra: map[string]string{"userId": "u1"}, InSearch: true,
	}
}

// openStore opens a fresh database, closed when the test ends.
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

// tell records key and returns err.
//
// Parameters:
//   - key: the source removed.
//
// Returns:
//   - error: err.
func (r *removals) tell(_ context.Context, key string) error {
	r.keys = append(r.keys, key)

	return r.err
}

// newManagerFixture opens a database with a Navidrome server and a Jellyfin server, each with a
// token. It builds a manager over the database whose connector builds stub servers, and records
// the removals it tells of.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *managerFixture: the fixture.
func newManagerFixture(t *testing.T) *managerFixture {
	t.Helper()

	ctx := t.Context()
	db := openStore(t)
	creds := secretstest.NewMemory()
	keys := make([]string, 0, 2)

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindSubsonic, Name: "Navidrome", URL: "https://music.home.lan", User: "nick", Server: "navidrome"},
		{Kind: accounts.KindJellyfin, Name: "Jellyfin", URL: "https://jellyfin.home.lan", User: "", Server: ""},
	} {
		added, err := accounts.Add(ctx, db, creds, &acct, map[string]secrets.Secret{"token": secrets.New("t")})
		require.NoError(t, err)

		keys = append(keys, added.Key())
	}

	f := &managerFixture{
		creds: creds, registry: source.NewRegistry(), db: db, cfg: settings.New(db, settings.Builtin()),
		navidrome: keys[0], jellyfin: keys[1],
		removed: &removals{err: nil, keys: nil},
	}

	opener := stubOpener(t, &f.opened)
	f.manager = New(&Options{
		Registry: f.registry, Removed: f.removed.tell, Creds: secrets.NewHolder(creds, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: f.cfg, Kinds: map[string]accounts.Kind{accounts.KindSubsonic: opener, accounts.KindJellyfin: opener},
	})

	return f
}

// TestManagerAccounts covers listing the servers by name and finding one by key. It also covers
// a key no server has.
func TestManagerAccounts(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	all, err := f.manager.Accounts(ctx)
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Key()+" "+all[i].URL)
	}

	assert.Equal(t, []string{f.jellyfin + " https://jellyfin.home.lan", f.navidrome + " https://music.home.lan"}, names)

	acct, err := f.manager.ByKey(ctx, f.navidrome)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", acct.Name)

	_, err = f.manager.ByKey(ctx, "plex:9")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	assert.Same(t, http.DefaultClient, f.manager.Client())
	assert.Same(t, f.db, f.manager.DB())
}

// TestManagerFreeName covers a name no source has, which stays. It also covers names taken in any
// case, which get the first number from two that no source has.
func TestManagerFreeName(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	for base, want := range map[string]string{"Plex": "Plex", "navidrome": "navidrome-2", "Jellyfin": "Jellyfin-2"} {
		name, err := f.manager.FreeName(ctx, base)
		require.NoError(t, err)
		assert.Equal(t, want, name, base)
	}

	_, err := accounts.Add(ctx, f.db, f.creds, &accounts.Account{Kind: accounts.KindJellyfin, Name: "Jellyfin-2", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("t")})
	require.NoError(t, err)

	name, err := f.manager.FreeName(ctx, "Jellyfin")
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin-3", name)
}

// TestManagerEnlist covers building a server, which the registry lists and plays.
func TestManagerEnlist(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	creds, err := f.manager.OpenSecrets(ctx)
	require.NoError(t, err)

	acct, err := f.manager.ByKey(ctx, f.jellyfin)
	require.NoError(t, err)

	conn := f.manager.Enlist(ctx, creds, &acct)
	require.NoError(t, conn.Err)
	assert.Equal(t, []string{f.jellyfin}, playing(f.registry))
	assert.Equal(t, []string{"Jellyfin=t"}, f.opened)
}

// TestManagerSetInSearch covers putting the music folders and a server in search or leaving
// them out. The registry's listing of the server follows. It also covers a key no server has.
func TestManagerSetInSearch(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	enlistAll(t, f)

	require.NoError(t, f.manager.SetInSearch(ctx, source.LocalKey, false))

	on, err := settings.Get(ctx, f.cfg, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, f.manager.SetInSearch(ctx, f.jellyfin, true))

	acct, err := accounts.Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.True(t, acct.InSearch)
	assert.True(t, listed(t, f.registry, f.jellyfin).InSearch)

	require.NoError(t, f.manager.SetInSearch(ctx, f.jellyfin, false))
	assert.False(t, listed(t, f.registry, f.jellyfin).InSearch, "the registry follows the change")

	require.ErrorIs(t, f.manager.SetInSearch(ctx, "plex:9", true), accounts.ErrNoAccount)
}

// TestManagerRemove covers removing a server. Its credentials and record go, and it lists and
// plays no more. Then the removal is told once, with its key. The other server keeps its
// credentials and its player.
func TestManagerRemove(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	enlistAll(t, f)

	require.NoError(t, f.manager.Remove(ctx, f.navidrome))

	_, err := accounts.Find(ctx, f.db, "Navidrome")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = accounts.Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.Len(t, f.creds.Items(), 1, "only the other server's credentials stay")
	assert.Equal(t, []string{f.navidrome}, f.removed.keys)
	assert.False(t, plays(f.registry, f.navidrome), "a removed server plays nothing")
	assert.Equal(t, []string{f.jellyfin}, playing(f.registry))
	assert.Len(t, f.registry.All(), 1, "it lists no more")
}

// enlistAll builds the fixture's servers, as startup does.
//
// Parameters:
//   - t: the test.
//   - f: the fixture.
func enlistAll(t *testing.T, f *managerFixture) {
	t.Helper()

	creds, err := f.manager.OpenSecrets(t.Context())
	require.NoError(t, err)

	for _, key := range []string{f.navidrome, f.jellyfin} {
		acct, findErr := f.manager.ByKey(t.Context(), key)
		require.NoError(t, findErr)
		require.NoError(t, f.manager.Enlist(t.Context(), creds, &acct).Err)
	}
}

// listed returns the source registry lists under key.
//
// Parameters:
//   - t: the test.
//   - registry: the registry.
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
func listed(t *testing.T, registry *source.Registry, key string) source.Connection {
	t.Helper()

	all := registry.All()

	index := slices.IndexFunc(all, func(conn source.Connection) bool { return conn.Key == key })
	require.GreaterOrEqual(t, index, 0, key)

	return all[index]
}

// TestManagerRemoveYouTube covers removing a YouTube source that keeps no credentials while no
// secrets store can open, which it needs none for.
func TestManagerRemoveYouTube(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	f.manager.creds = secrets.NewHolder(nil, nil, nil)

	acct := accounts.Account{Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com", InSearch: true}
	added, err := accounts.Add(t.Context(), f.db, secretstest.NewMemory(), &acct, nil)
	require.NoError(t, err)

	require.NoError(t, f.manager.Remove(t.Context(), added.Key()))

	_, err = accounts.Find(t.Context(), f.db, "youtube")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestManagerRemoveFails covers the removals that fail:
//   - with no secrets store.
//   - for a key no server has.
//   - when what is told of the removal fails, after the server is gone.
func TestManagerRemoveFails(t *testing.T) {
	t.Parallel()

	// tests lists each failure with the error it gives.
	tests := []struct {
		// want is the error the removal matches.
		want error
		// setup breaks the fixture.
		setup func(f *managerFixture)
		// name names the case.
		name string
		// key is the removed source, or "" for Navidrome.
		key string
		// kept reports whether the server stays.
		kept bool
	}{
		{
			name: "no secrets store", want: secrets.ErrNotOpen, kept: true,
			setup: func(f *managerFixture) { f.manager.creds = secrets.NewHolder(nil, nil, nil) },
		},
		{name: "unknown", key: "plex:9", want: accounts.ErrNoAccount, kept: true, setup: func(*managerFixture) {}},
		{
			name: "secrets down", want: secrets.ErrUnavailable, kept: true,
			setup: func(f *managerFixture) { f.creds.SetDown(true) },
		},
		{
			name: "told", want: errController, kept: false,
			setup: func(f *managerFixture) { f.removed.err = errController },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newManagerFixture(t)
			ctx := t.Context()
			tt.setup(f)

			key := tt.key
			if key == "" {
				key = f.navidrome
			}

			require.ErrorIs(t, f.manager.Remove(ctx, key), tt.want)

			_, err := accounts.Find(ctx, f.db, "Navidrome")
			assert.Equal(t, tt.kept, err == nil)
		})
	}
}

// TestManagerCheckNew covers the checks of an add's first call, before anything is asked. A kind
// that is not ready refuses the add, probed once. A name the user typed is refused when another
// source has it in any case, or when no source may take it. A kind's own name is the default, and
// a free variant of it once a source has it. A kind with no name of its own leaves the name to the
// sign-in.
func TestManagerCheckNew(t *testing.T) {
	t.Parallel()

	errNoTool := errors.New("the tool is not installed")
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{
		Name: "YouTube", URL: "https://www.youtube.com", Secrets: map[string]secrets.Secret{"token": secrets.New("t")},
	}, decl: accounts.Declaration{Name: accounts.KindSubsonic, DefaultName: "YouTube"}, ready: errNoTool}
	manager, _, _ := signInFixture(t, kind)
	ctx := t.Context()

	_, err := manager.CheckNew(ctx, accounts.KindSubsonic, "")
	require.ErrorIs(t, err, errNoTool, "a kind that is not ready refuses the add")
	assert.Equal(t, 1, kind.readied)
	assert.Empty(t, kind.users, "nothing signs in before the kind is ready")

	kind.ready = nil

	name, err := manager.CheckNew(ctx, accounts.KindSubsonic, "")
	require.NoError(t, err)
	assert.Equal(t, "YouTube", name)

	_, _, err = addThrough(t, manager, signin.MethodPassword, passwordIn("nick"))
	require.NoError(t, err)

	name, err = manager.CheckNew(ctx, accounts.KindSubsonic, "")
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", name, "a default name a source has gets a free variant")

	_, err = manager.CheckNew(ctx, accounts.KindSubsonic, "youtube")
	require.ErrorIs(t, err, accounts.ErrExists, "a typed name a source has is refused")

	name, err = manager.CheckNew(ctx, accounts.KindSubsonic, "den")
	require.NoError(t, err)
	assert.Equal(t, "den", name)

	_, err = manager.CheckNew(ctx, accounts.KindSubsonic, "Local")
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = manager.CheckNew(ctx, accounts.KindSubsonic, "bad name")
	require.ErrorIs(t, err, accounts.ErrBadName)

	kind.decl.DefaultName = ""
	name, err = manager.CheckNew(ctx, accounts.KindSubsonic, "")
	require.NoError(t, err)
	assert.Empty(t, name, "a kind with no name of its own leaves the name to the sign-in")

	_, err = manager.CheckNew(ctx, "nothing", "den")
	require.ErrorIs(t, err, ErrUnknownKind)
}

// TestManagerDeclaration covers reading a kind's declaration, and a kind the manager was not
// given.
func TestManagerDeclaration(t *testing.T) {
	t.Parallel()

	kind := &fakeKind{
		err: nil, users: nil, checked: nil, found: signin.Result{},
		decl: accounts.Declaration{Name: accounts.KindSubsonic, Label: "Subsonic"},
	}
	manager, _, _ := signInFixture(t, kind)

	decl, err := manager.Declaration(accounts.KindSubsonic)
	require.NoError(t, err)
	assert.Equal(t, "Subsonic", decl.Label)

	_, err = manager.Declaration("nothing")
	require.ErrorIs(t, err, ErrUnknownKind)
}
