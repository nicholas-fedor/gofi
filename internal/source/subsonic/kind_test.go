// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// managed is an accounts manager of Subsonic servers over a fresh database, with what it works
// through.
type managed struct {
	// accts signs in to the servers, adds them, and edits them.
	accts *manager.Manager
	// db is the database.
	db *store.Store
	// enlisted is the registry the servers join.
	enlisted *source.Registry
}

// managedTotal is the album count the token server sends to the manager's logins.
const managedTotal = 2104

// passwordInputs returns the inputs of a password sign-in to the server at rawURL as nick.
//
// Parameters:
//   - rawURL: the server's address.
//   - password: the password.
//
// Returns:
//   - *signin.Inputs: the inputs.
func passwordInputs(rawURL, password string) *signin.Inputs {
	return &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: rawURL, signin.FieldUser: subsonictest.ServerUser},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New(password)},
	}
}

// signIn signs in to the server at rawURL as nick with password, through the kind's flow.
//
// Parameters:
//   - t: the test.
//   - rawURL: the server's address.
//   - password: the password.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the sign-in's failure.
func signIn(t *testing.T, rawURL, password string) (signin.Result, error) {
	t.Helper()

	flow, err := Kind{}.Begin(t.Context(), signin.MethodPassword, passwordInputs(rawURL, password), nil, nil, httpx.NewClient())
	require.NoError(t, err)

	return signin.Finish(t.Context(), flow)
}

// addServer adds the server at rawURL as nick under name.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the account's name.
//   - rawURL: the server's address.
//
// Returns:
//   - accounts.Account: the account as stored.
func addServer(t *testing.T, db *store.Store, creds secrets.Store, name, rawURL string) accounts.Account {
	t.Helper()

	found, err := signIn(t, rawURL, subsonictest.ServerPassword)
	require.NoError(t, err)

	added, err := accounts.Record(t.Context(), db, creds, accounts.KindSubsonic, name, &found)
	require.NoError(t, err)

	return added
}

// openManager returns an accounts manager of Subsonic servers over a fresh database whose secrets
// store opens through open, with the database and the playback sources it registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//
// Returns:
//   - *managed: the manager, the database, and the sources registered.
func openManager(t *testing.T, open func(ctx context.Context) (secrets.Store, error)) *managed {
	t.Helper()

	db := openStore(t)
	enlisted := source.NewRegistry()
	accts := manager.New(&manager.Options{
		Registry: enlisted, Removed: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{accounts.KindSubsonic: Kind{}},
	})

	return &managed{accts: accts, db: db, enlisted: enlisted}
}

// memoryOpener returns an opener that returns the same secrets store on every call.
//
// Parameters:
//   - creds: the store to open.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): the opener.
func memoryOpener(creds secrets.Store) func(context.Context) (secrets.Store, error) {
	return func(context.Context) (secrets.Store, error) { return creds, nil }
}

// addThrough adds the server the inputs sign in to through the manager.
//
// Parameters:
//   - t: the test.
//   - accts: the manager.
//   - in: the inputs of a password sign-in.
//
// Returns:
//   - source.Connection: the server's connection.
//   - signin.Result: what the sign-in found.
//   - error: the failure of the add.
func addThrough(
	t *testing.T, accts *manager.Manager, in *signin.Inputs,
) (source.Connection, signin.Result, error) {
	t.Helper()

	flow, err := accts.Begin(t.Context(), accounts.KindSubsonic, signin.MethodPassword, in)
	require.NoError(t, err)

	return accts.Add(t.Context(), accounts.KindSubsonic, "", flow)
}

// signInAgainThrough signs in to the server with key again through the manager.
//
// Parameters:
//   - t: the test.
//   - accts: the manager.
//   - key: the server's key.
//   - in: the inputs of a password sign-in.
//
// Returns:
//   - source.Connection: the server's new connection.
//   - error: the sign-in's failure.
func signInAgainThrough(t *testing.T, accts *manager.Manager, key string, in *signin.Inputs) (source.Connection, error) {
	t.Helper()

	flow, err := accts.BeginAgain(t.Context(), key, signin.MethodPassword, in)
	if err != nil {
		return source.Connection{}, err
	}

	return accts.SignInAgain(t.Context(), key, flow)
}

// keptInputs returns the inputs of an edit to the address rawURL as nick, which keeps the stored
// token.
//
// Parameters:
//   - rawURL: the server's address.
//
// Returns:
//   - *signin.Inputs: the inputs.
func keptInputs(rawURL string) *signin.Inputs {
	return &signin.Inputs{
		Text: map[string]string{signin.FieldURL: rawURL, signin.FieldUser: subsonictest.ServerUser}, Secrets: nil,
	}
}

// TestKindBegin covers a password sign-in.
//
// Its result keeps the salted token and never the password. It gives the account the software's
// name and sums the server up. It also covers a refused password, a password with no user, and a
// method the kind does not offer.
func TestKindBegin(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewTokenServer(t, "12")

	found, err := signIn(t, server.URL, subsonictest.ServerPassword)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", found.Name)
	assert.Equal(t, "navidrome", found.Software)
	assert.Equal(t, "Navidrome 0.58.0", found.Summary)
	assert.Equal(t, 12, found.Albums)
	assert.Equal(t, subsonictest.ServerUser, found.User)
	assert.Equal(t, server.URL, found.URL)
	assert.ElementsMatch(t, []string{"salt", "token"}, keysOf(found.Secrets))

	for field, value := range found.Secrets {
		assert.NotEqual(t, subsonictest.ServerPassword, value.Reveal(), "the password is no credential, %s", field)
	}

	_, err = signIn(t, server.URL, "wrong")
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: ping: server error 40: no")

	noUser := passwordInputs(server.URL, subsonictest.ServerPassword)
	noUser.Text[signin.FieldUser] = ""

	_, err = Kind{}.Begin(t.Context(), signin.MethodPassword, noUser, nil, nil, nil)
	require.ErrorIs(t, err, errNoUser)

	_, err = Kind{}.Begin(t.Context(), "pin", passwordInputs(server.URL, subsonictest.ServerPassword), nil, nil, httpx.NewClient())
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindAPIKey covers starting an API key sign-in, which sends nothing until its step.
func TestKindAPIKey(t *testing.T) {
	t.Parallel()

	in := &signin.Inputs{
		Text: map[string]string{signin.FieldURL: "https://music.example"}, Secrets: map[string]secrets.Secret{
			signin.FieldAPIKey: secrets.New("key-1"),
		},
	}

	flow, err := Kind{}.Begin(t.Context(), signin.MethodAPIKey, in, nil, nil, nil)
	require.NoError(t, err)
	require.NoError(t, flow.Close())
}

// TestKindCheck covers logging in with the stored credentials.
//
// The salted token as its user reports what the server runs. The server refuses the token as
// another user. An API key with a user and missing credentials are refused before anything is sent.
func TestKindCheck(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := subsonictest.NewTokenServer(t, "12")
	added := addServer(t, db, creds, "Navidrome", server.URL)

	found, err := accounts.Check(ctx, creds, Kind{}, &added, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58.0", found.Summary)
	assert.Equal(t, 12, found.Albums)
	assert.Equal(t, server.URL, found.URL)

	other := added
	other.User = "someone"

	_, err = accounts.Check(ctx, creds, Kind{}, &other, httpx.NewClient())
	require.ErrorIs(t, err, signin.ErrRefused, "the token belongs to its user")
	require.EqualError(t, err, "log in: ping: server error 40: no")

	keyed := api.APIKeyAuth(secrets.New("k3y"))

	_, err = Kind{}.Check(ctx, &added, keyed.Fields(), nil, nil)
	require.ErrorIs(t, err, errKeyHasNoUser)

	_, err = Kind{}.Check(ctx, &added, nil, nil, nil)
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorContains(t, err, "no credentials")
}

// TestKindCheckAPIKey covers checking an API key, which finds the user the key belongs to. The account keeps the
// user it has when the server does not say.
func TestKindCheckAPIKey(t *testing.T) {
	t.Parallel()

	auth := api.APIKeyAuth(secrets.New(subsonictest.CatalogKey))

	for want, served := range map[string]subsonictest.Catalog{
		subsonictest.ServerUser: {Albums: 1, OpenSubsonic: true},
		"ann":                   {Albums: 1},
	} {
		server := subsonictest.NewServer(t, served.Serve)
		acct := accounts.Account{URL: server.URL, Extra: map[string]string{extraKeyUser: "ann"}}

		found, err := Kind{}.Check(t.Context(), &acct, auth.Fields(), nil, httpx.NewClient())
		require.NoError(t, err)
		assert.Equal(t, want, found.Extra[extraKeyUser])
	}
}

// TestKindRecord covers storing what a sign-in found, which keeps the software and the salted
// token. A reserved name and a name already taken keep nothing.
func TestKindRecord(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := subsonictest.NewTokenServer(t, "12")

	added := addServer(t, db, creds, "Navidrome", server.URL)
	assert.Equal(t, "navidrome", added.Server)
	assert.Equal(t, subsonictest.ServerUser, added.User)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)

	found, err := signIn(t, server.URL, subsonictest.ServerPassword)
	require.NoError(t, err)

	_, err = accounts.Record(ctx, db, creds, accounts.KindSubsonic, "local", &found)
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = accounts.Record(ctx, db, creds, accounts.KindSubsonic, "Navidrome", &found)
	require.ErrorIs(t, err, accounts.ErrExists)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "only the first add stored an account")
	assert.Len(t, creds.Items(), 2, "only the first add stored credentials")
}

// TestKindThroughManager covers the accounts manager signing in to Subsonic servers.
//
// Adding the same software twice opens the secrets store once and names the second after the first.
// Signing in again keeps the ID and stores a new token. A test and a refused password store
// nothing.
func TestKindThroughManager(t *testing.T) {
	t.Parallel()

	server, creds, ctx := subsonictest.NewTokenServer(t, "2104"), secretstest.NewMemory(), t.Context()
	opens := 0
	m := openManager(t, func(context.Context) (secrets.Store, error) {
		opens++

		return creds, nil
	})
	accts, db, enlisted := m.accts, m.db, m.enlisted

	tested, err := accts.Test(ctx, accounts.KindSubsonic, signin.MethodPassword, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)
	assert.Equal(t, managedTotal, tested.Albums)
	assert.Empty(t, creds.Items(), "a test stores nothing")

	first, found, err := addThrough(t, accts, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, "Navidrome", first.Name)
	assert.Equal(t, managedTotal, found.Albums)

	second, _, err := addThrough(t, accts, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Name)
	assert.Equal(t, 1, opens)
	assert.Len(t, enlisted.All(), 2)

	before := creds.Items()

	relinked, err := signInAgainThrough(t, accts, first.Key, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)
	assert.Equal(t, first.Key, relinked.Key, "the account keeps its ID")
	assert.NotEqual(t, before, creds.Items(), "a new salt and token are stored")

	_, err = signInAgainThrough(t, accts, first.Key, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: ping: server error 40: no")

	_, _, err = addThrough(t, accts, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: ping: server error 40: no")

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 2, "a refused add stores nothing")
}

// TestKindEdit covers the accounts manager editing a Subsonic server.
//
// It tests an edit with the stored token and with a new password. An edit to a new address renames
// the server and keeps its token, and registers the server again under its key.
//
// The edits that change nothing are a name another server has and a refused password. A test of a
// server needs it to exist and then the secrets store.
func TestKindEdit(t *testing.T) {
	t.Parallel()

	server, moved, creds, ctx := subsonictest.NewTokenServer(t, "2104"), subsonictest.NewTokenServer(t, ""), secretstest.NewMemory(), t.Context()
	m := openManager(t, memoryOpener(creds))

	first, _, err := addThrough(t, m.accts, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)

	second, _, err := addThrough(t, m.accts, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)

	key := first.Key

	found, err := m.accts.TestEdit(ctx, key, signin.MethodPassword, keptInputs(server.URL))
	require.NoError(t, err)
	assert.Equal(t, managedTotal, found.Albums, "the stored token logs in")

	_, err = m.accts.TestEdit(ctx, key, signin.MethodPassword, passwordInputs(server.URL, subsonictest.ServerPassword))
	require.NoError(t, err)

	before := creds.Items()

	m.enlisted.Remove(key)

	edited, err := m.accts.Edit(ctx, key, "Home", signin.MethodPassword, keptInputs(moved.URL))
	require.NoError(t, err)
	assert.Equal(t, "Home", edited.Name)

	stored, err := m.accts.ByKey(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, moved.URL, stored.URL)
	assert.Equal(t, key, edited.Key, "the key stays")
	_, err = m.enlisted.Lookup(key)
	require.NoError(t, err, "the server plays again")
	assert.Equal(t, before, creds.Items(), "a new address keeps the token")

	_, err = m.accts.Edit(ctx, key, second.Name, signin.MethodPassword, keptInputs(moved.URL))
	require.ErrorIs(t, err, accounts.ErrExists)

	_, err = m.accts.Edit(ctx, key, "Other", signin.MethodPassword, passwordInputs(moved.URL, "wrong"))
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: ping: server error 40: no")

	all, err := accounts.List(ctx, m.db)
	require.NoError(t, err)
	assert.Equal(t, []string{"Home", second.Name}, []string{all[0].Name, all[1].Name},
		"a failed edit renames nothing")

	_, err = m.accts.TestEdit(ctx, "subsonic:99", signin.MethodPassword, keptInputs(server.URL))
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	closed := openManager(t, nil)
	kept := addServer(t, closed.db, secretstest.NewMemory(), "Navidrome", server.URL)

	_, err = closed.accts.TestEdit(ctx, kept.Key(), signin.MethodPassword, keptInputs(server.URL))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestKindConnect covers a server built from an API key, which sends no request until asked.
//
// Then it is checked. It offers the playlist orders a Subsonic server lists in. It also covers the
// refusals of a key the server refuses on its first call, of missing credentials, and of a bad URL.
func TestKindConnect(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(subsonictest.Catalog{Albums: 1, Total: true}.Serve))
	t.Cleanup(fake.Close)

	ctx := t.Context()
	client, count := countingClient()
	query := catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10}
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}
	keyed := map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}

	conn := Kind{}.Connect(ctx, &acct, storedFor(t, &acct, keyed), client)
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Open)
	assert.Equal(t, playlistSorts(), conn.PlaylistSorts, "it offers the playlist orders it lists in")
	assert.Zero(t, count.total(), "opening sends no request")

	_, err := conn.Browser.Albums(ctx, query)
	require.NoError(t, err)

	refused := Kind{}.Connect(ctx, &acct, storedFor(t, &acct, map[string]secrets.Secret{"apikey": secrets.New("wrong")}), client)
	require.NoError(t, refused.Err)

	_, err = refused.Browser.Albums(ctx, query)
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "getAlbumList2: server error 40: Wrong username or password")

	none := Kind{}.Connect(ctx, &acct, storedFor(t, &acct, map[string]secrets.Secret{}), client)
	require.ErrorIs(t, none.Err, source.ErrSignIn)
	require.ErrorContains(t, none.Err, "no credentials")
	assert.Nil(t, none.Open)

	bad := acct
	bad.URL = "music.example"

	broken := Kind{}.Connect(ctx, &bad, storedFor(t, &bad, keyed), client)
	require.ErrorIs(t, broken.Err, accounts.ErrBadURL)
}

// storedFor returns a secrets store with an account's credential fields in it. It sets the
// account's Fields to the names of those fields.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//   - fields: the credential fields.
//
// Returns:
//   - secrets.Store: the store.
func storedFor(t *testing.T, acct *accounts.Account, fields map[string]secrets.Secret) secrets.Store {
	t.Helper()

	creds := secretstest.NewMemory()
	acct.Fields = slices.Sorted(maps.Keys(fields))

	for name, value := range fields {
		require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{secrets.Item(acct.ID, name): value}))
	}

	return creds
}

// TestMethods covers the sign-in methods the kind declares. Begin starts each with the fields it
// declares and refuses a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{signin.FieldURL: "https://music.example.com", signin.FieldUser: "nick"}
	given := map[string]secrets.Secret{signin.FieldPassword: secrets.New("hunter2"), signin.FieldAPIKey: secrets.New("key")}
	kind := Kind{}
	methods := kind.Methods()

	assert.Equal(t, []string{signin.MethodPassword, signin.MethodAPIKey}, methodNames(methods))

	for i := range methods {
		flow, err := kind.Begin(
			t.Context(), methods[i].Name, methods[i].Inputs(values, given), nil, nil, nil,
		)
		require.NoError(t, err, methods[i].Name)
		require.NoError(t, flow.Close())
	}

	_, err := kind.Begin(t.Context(), "nothing", &signin.Inputs{Text: nil, Secrets: nil}, nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// methodNames returns the names of methods, in order.
//
// Parameters:
//   - methods: the methods.
//
// Returns:
//   - []string: the names.
func methodNames(methods []signin.Method) []string {
	names := make([]string, 0, len(methods))
	for i := range methods {
		names = append(names, methods[i].Name)
	}

	return names
}

// TestKindErrorCategories covers the kind's refusals of a user falling in their categories. A
// password with no user needs one, and an API key takes none.
func TestKindErrorCategories(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, errNoUser, signin.ErrNoUser)
	require.ErrorIs(t, errKeyHasNoUser, signin.ErrUserNotTaken)
}

// TestKindDeclaration covers the names, the methods, the fields an edit changes, and the credential
// items a sign-in keeps, as the Subsonic kind declares them to the frontends. The items' names must
// never change, or gofi could not read the credentials already stored.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{}.Declaration()

	assert.Equal(t, accounts.KindSubsonic, decl.Name)
	assert.Equal(t, "Subsonic", decl.Label)
	assert.False(t, decl.PlaysVideos || decl.UserPosted || decl.Links(), "a library of the user's own")
	assert.Empty(t, decl.DefaultName, "the user names every server")
	assert.Equal(t, Kind{}.Methods(), decl.Methods)
	assert.Equal(t, []string{signin.FieldURL, signin.FieldUser, signin.FieldPassword}, decl.EditFields)
	assert.True(t, decl.AddOpensStore())
	assert.True(t, decl.EditOpensStore())
	assert.False(t, decl.RenewsOnCheck)

	password, err := signin.MethodNamed(decl.Methods, signin.MethodPassword)
	require.NoError(t, err)
	assert.True(t, password.Fields[0].EditRequired, "an edit needs the address")
	assert.True(t, password.Fields[2].Kept, "an edit keeps the stored password")

	token, err := api.TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"salt", "token"}, slices.Collect(maps.Keys(token.Fields())))
	assert.Equal(t, "apikey", signin.FieldAPIKey)
}

// TestKindEdits covers how a Subsonic server's edit goes:
//   - its method is read from the stored fields.
//   - its summary gives the user and address.
//   - every edit is taken.
//   - a new password signs in again with a password, even for a server that keeps an API key.
func TestKindEdits(t *testing.T) {
	t.Parallel()

	kind := Kind{}
	key := accounts.Account{Kind: accounts.KindSubsonic, URL: "https://music.example", Fields: []string{"apikey"}}
	salted := accounts.Account{Kind: accounts.KindSubsonic, URL: "https://music.example", User: "nick"}

	assert.Equal(t, signin.MethodAPIKey, kind.MethodOf(&key))

	summary, err := kind.Summary(&salted)
	require.NoError(t, err)
	assert.Equal(t, "nick at https://music.example", summary)
	require.NoError(t, kind.CheckEdit(&key, &signin.Inputs{Text: nil, Secrets: nil}))

	plan, err := kind.PlanEdit(&key, &signin.Inputs{Text: nil, Secrets: nil})
	require.NoError(t, err)
	assert.Equal(t, accounts.EditPlan{SignIn: "", Method: signin.MethodAPIKey, Forget: nil}, plan)

	given := signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New("pw")}}
	plan, err = kind.PlanEdit(&key, &given)
	require.NoError(t, err)
	assert.Equal(t, signin.MethodPassword, plan.Method)
}

// TestMethodOf covers reading an account's method from the credential fields it keeps. Those are
// the API key, a password's salt and token, or none.
func TestMethodOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		fields []string
		want   string
	}{
		{"api key", []string{signin.FieldAPIKey}, signin.MethodAPIKey},
		{"salt and token", []string{"salt", "token"}, signin.MethodPassword},
		{"none", nil, signin.MethodPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{Kind: accounts.KindSubsonic, Fields: tt.fields}
			assert.Equal(t, tt.want, Kind{}.MethodOf(&acct))
		})
	}
}

// keysOf returns the field names of credentials.
//
// Parameters:
//   - fields: the credentials.
//
// Returns:
//   - []string: the names, in no order.
func keysOf(fields map[string]secrets.Secret) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}

	return keys
}

// TestKindSameLibrary covers which edits give a Subsonic source another library. Another user does, and
// another address does not. A user that is not known counts as the same.
func TestKindSameLibrary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// before is the account before the edit.
		before accounts.Account
		// after is the account after it.
		after accounts.Account
		// want is whether the library is the same.
		want bool
	}{
		{name: "another address", before: accounts.Account{URL: "https://music.example", User: "nick"}, after: accounts.Account{URL: "https://moved.example", User: "nick"}, want: true},
		{name: "another case", before: accounts.Account{User: "nick"}, after: accounts.Account{User: "Nick"}, want: true},
		{name: "another user", before: accounts.Account{User: "nick"}, after: accounts.Account{User: "ann"}, want: false},
		{name: "to an API key", before: accounts.Account{User: "nick"}, after: accounts.Account{}, want: true},
		{name: "to another user's API key", before: accounts.Account{User: "nick"}, after: accounts.Account{Extra: map[string]string{extraKeyUser: "ann"}}, want: false},
		{name: "to the user's API key", before: accounts.Account{User: "nick"}, after: accounts.Account{Extra: map[string]string{extraKeyUser: "nick"}}, want: true},
		{name: "from another user's API key", before: accounts.Account{Extra: map[string]string{extraKeyUser: "ann"}}, after: accounts.Account{User: "nick"}, want: false},
		{name: "from an API key", before: accounts.Account{}, after: accounts.Account{User: "nick"}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Kind{}.SameLibrary(&tt.before, &tt.after))
		})
	}
}
