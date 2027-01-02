// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// testPoll is how long the tests' Quick Connect waits sleep between checks.
const testPoll = time.Millisecond

// openManager returns an accounts manager of Jellyfin servers over a fresh database whose secrets
// store opens through open, with the playback sources it registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//
// Returns:
//   - *manager.Manager: the manager.
//   - *source.Registry: the registry the servers join.
func openManager(t *testing.T, open func(ctx context.Context) (secrets.Store, error)) (*manager.Manager, *source.Registry) {
	t.Helper()

	db := openStore(t)
	enlisted := source.NewRegistry()
	accts := manager.New(&manager.Options{
		Registry: enlisted, Removed: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{accounts.KindJellyfin: Kind{Poll: testPoll}},
	})

	return accts, enlisted
}

// memoryOpener returns an opener of one secrets store.
//
// Parameters:
//   - creds: the store to open.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): the opener.
func memoryOpener(creds secrets.Store) func(context.Context) (secrets.Store, error) {
	return func(context.Context) (secrets.Store, error) { return creds, nil }
}

// urlInputs returns the inputs of a Quick Connect sign-in, or of an edit that keeps the token, at
// rawURL.
//
// Parameters:
//   - rawURL: the server address.
//
// Returns:
//   - *signin.Inputs: the inputs.
func urlInputs(rawURL string) *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}
}

// passwordInputs returns the inputs of a password sign-in as nick at rawURL.
//
// Parameters:
//   - rawURL: the server address.
//   - password: the password.
//
// Returns:
//   - *signin.Inputs: the inputs.
func passwordInputs(rawURL, password string) *signin.Inputs {
	return &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: rawURL, signin.FieldUser: "nick"},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New(password)},
	}
}

// prompted takes a Quick Connect flow's first step, which must show the fake's code.
//
// Parameters:
//   - t: the test.
//   - flow: the flow.
//   - err: the failure of the flow's start.
//
// Returns:
//   - signin.Flow: the flow, which waits for approval.
func prompted(t *testing.T, flow signin.Flow, err error) signin.Flow {
	t.Helper()

	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, signin.Prompt{Code: jellyfintest.SignInCode}, step)

	return flow
}

// TestKindPassword covers a password sign-in, which keeps the token alone and a new device for a
// new server. It also covers the device of a server signed in to again and a method the kind does
// not offer.
func TestKindPassword(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewSignIn(t, 0)

	flow, err := Kind{Poll: testPoll}.Begin(t.Context(), signin.MethodPassword,
		passwordInputs(server.URL, jellyfintest.ServerPassword), nil, nil, httpx.NewClient())
	require.NoError(t, err)

	found, err := signin.Finish(t.Context(), flow)
	require.NoError(t, err)
	assert.Equal(t, map[string]secrets.Secret{fieldToken: secrets.New(jellyfintest.SignInToken)}, found.Secrets)
	assert.Equal(t, name, found.Name)
	assert.Equal(t, "Jellyfin 10.11.0", found.Summary)
	assert.Equal(t, "nick", found.User)
	assert.NotEmpty(t, found.Extra[extraDevice])

	existing := accounts.Account{Extra: map[string]string{extraDevice: "device-1"}}

	flow, err = Kind{Poll: testPoll}.Begin(t.Context(), signin.MethodPassword,
		passwordInputs(server.URL, jellyfintest.ServerPassword), &existing, nil, httpx.NewClient())
	require.NoError(t, err)

	found, err = signin.Finish(t.Context(), flow)
	require.NoError(t, err)
	assert.Equal(t, "device-1", found.Extra[extraDevice], "a sign-in again keeps the device")

	_, err = Kind{Poll: testPoll}.Begin(t.Context(), "pin", urlInputs(server.URL), nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindQuickConnect covers a Quick Connect sign-in, whose first step shows the code. Its second
// waits for the approval and finds the token, and there is no third.
func TestKindQuickConnect(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewSignIn(t, 2)
	flow, err := Kind{Poll: testPoll}.Begin(t.Context(), signin.MethodQuickConnect, urlInputs(server.URL), nil, nil,
		httpx.NewClient())
	flow = prompted(t, flow, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	done, ok := step.(signin.Done)
	require.True(t, ok)
	assert.Equal(t, jellyfintest.SignInToken, done.Result.Secrets[fieldToken].Reveal())

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, signin.ErrFlowDone)
	require.NoError(t, flow.Close())
}

// TestKindCheck covers checking the stored token at a new address, and a token the server
// refuses.
func TestKindCheck(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server := jellyfintest.NewSignIn(t, 0)
	_, creds, added := jellyfinFixture(t, server.URL, jellyfintest.SignInToken)

	found, err := accounts.Check(ctx, creds, Kind{Poll: testPoll}, &added, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin 10.11.0", found.Summary)
	assert.Equal(t, added.Extra, found.Extra)

	revoked := map[string]secrets.Secret{fieldToken: secrets.New("revoked")}

	_, err = Kind{Poll: testPoll}.Check(ctx, &added, revoked, nil, httpx.NewClient())
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: /System/Info: the server refused the user name, password or token")
}

// TestKindThroughManager covers the accounts manager signing in to Jellyfin servers.
//
// A Quick Connect add gives the server the name Jellyfin, and a password add gives the second the
// name Jellyfin-2. The token is all that is stored, and a sign-in again keeps the server's ID and
// device. It also covers a refused password and a server that is gone.
func TestKindThroughManager(t *testing.T) {
	t.Parallel()

	server, creds, ctx := jellyfintest.NewSignIn(t, 0), secretstest.NewMemory(), t.Context()
	accts, enlisted := openManager(t, memoryOpener(creds))

	flow, err := accts.Begin(ctx, accounts.KindJellyfin, signin.MethodQuickConnect, urlInputs(server.URL))
	flow = prompted(t, flow, err)

	first, _, err := accts.Add(ctx, accounts.KindJellyfin, "", flow)
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, name, first.Name)

	flow, err = accts.Begin(ctx, accounts.KindJellyfin, signin.MethodPassword, passwordInputs(server.URL, jellyfintest.ServerPassword))
	require.NoError(t, err)

	second, _, err := accts.Add(ctx, accounts.KindJellyfin, "", flow)
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin-2", second.Name)
	assert.Len(t, enlisted.All(), 2)

	for item, value := range creds.Items() {
		assert.Equal(t, jellyfintest.SignInToken, value.Reveal(), "only the token is stored, %s", item)
	}

	key := first.Key

	stored, err := accts.ByKey(ctx, key)
	require.NoError(t, err)

	device := stored.Extra[extraDevice]

	flow, err = accts.BeginAgain(ctx, key, signin.MethodQuickConnect, urlInputs(server.URL))
	flow = prompted(t, flow, err)

	relinked, err := accts.SignInAgain(ctx, key, flow)
	require.NoError(t, err)
	assert.Equal(t, first.Key, relinked.Key, "the account keeps its ID")

	stored, err = accts.ByKey(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, device, stored.Extra[extraDevice], "the server keeps one device for gofi")

	_, err = accts.BeginAgain(ctx, key, signin.MethodPassword, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, signin.ErrRefused, "a sign-in again takes its first step as it starts")
	require.EqualError(t, err, "log in: /Users/AuthenticateByName: the server refused the user name, password or token")

	_, err = accts.BeginAgain(ctx, "jellyfin:99", signin.MethodPassword, passwordInputs(server.URL, jellyfintest.ServerPassword))
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	closed, _ := openManager(t, nil)

	_, err = closed.Begin(ctx, accounts.KindJellyfin, signin.MethodQuickConnect, urlInputs(server.URL))
	require.ErrorIs(t, err, secrets.ErrNotOpen, "nothing reaches the server without a secrets store")
}

// TestKindEdit covers editing a Jellyfin server through the accounts manager.
//
// The edits are a rename at a new address that keeps the token, a password sign-in again, and one
// by Quick Connect, each of which keeps its key. An edit fails for a name gofi keeps and for a
// refused password.
func TestKindEdit(t *testing.T) {
	t.Parallel()

	server, moved, creds, ctx := jellyfintest.NewSignIn(t, 0), jellyfintest.NewSignIn(t, 0), secretstest.NewMemory(), t.Context()
	accts, _ := openManager(t, memoryOpener(creds))

	flow, err := accts.Begin(ctx, accounts.KindJellyfin, signin.MethodPassword, passwordInputs(server.URL, jellyfintest.ServerPassword))
	require.NoError(t, err)

	added, _, err := accts.Add(ctx, accounts.KindJellyfin, "", flow)
	require.NoError(t, err)

	key := added.Key

	renamed, err := accts.Edit(ctx, key, "Den", signin.MethodPassword, urlInputs(moved.URL))
	require.NoError(t, err)
	assert.Equal(t, "Den", renamed.Name)

	stored, err := accts.ByKey(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, moved.URL, stored.URL)
	assert.Equal(t, "nick", stored.User, "the edit keeps the user")

	signed, err := accts.Edit(ctx, key, "Den", signin.MethodPassword, passwordInputs(server.URL, jellyfintest.ServerPassword))
	require.NoError(t, err)
	assert.Equal(t, added.Key, signed.Key, "the account keeps its ID")

	stored, err = accts.ByKey(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, server.URL, stored.URL)

	flow, err = accts.BeginAgain(ctx, key, signin.MethodQuickConnect, urlInputs(server.URL))
	flow = prompted(t, flow, err)

	quick, err := accts.EditSignIn(ctx, key, "Attic", flow)
	require.NoError(t, err)
	assert.Equal(t, "Attic", quick.Name)
	assert.Equal(t, key, quick.Key)

	_, err = accts.Edit(ctx, key, "local", signin.MethodPassword, urlInputs(server.URL))
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = accts.Edit(ctx, key, "Attic", signin.MethodPassword, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: /Users/AuthenticateByName: the server refused the user name, password or token")
}

// TestDevice covers the device a sign-in ties its token to. That is a new one for a new server or
// one that records none, and the stored one for a server signed in to again.
func TestDevice(t *testing.T) {
	t.Parallel()

	fresh, err := device(nil)
	require.NoError(t, err)
	assert.NotEmpty(t, fresh)

	none, err := device(&accounts.Account{Extra: nil})
	require.NoError(t, err)
	assert.NotEqual(t, fresh, none)

	kept, err := device(&accounts.Account{Extra: map[string]string{extraDevice: "device-1"}})
	require.NoError(t, err)
	assert.Equal(t, "device-1", kept)
}

// TestKindConnect covers a server built from complete details, which sends ffmpeg's formats as they are only with
// ffmpeg installed. It offers the playlist orders a Jellyfin server lists in. It also covers the refusals for missing
// details or a bad URL.
func TestKindConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example",
		Extra: map[string]string{extraUser: "u1", extraDevice: "d1"},
	}
	fields := map[string]secrets.Secret{fieldToken: secrets.New("tok")}

	for ffmpeg, want := range map[bool]string{false: api.StreamContainers, true: api.FFmpegContainers} {
		conn := Kind{FFmpeg: ffmpeg}.Connect(ctx, &acct, storedFor(t, &acct, fields), httpx.NewClient())
		require.NoError(t, conn.Err)

		src, ok := conn.Open.(*player)
		require.True(t, ok)
		assert.Equal(t, want, src.containers, "with ffmpeg: %v", ffmpeg)
		assert.Equal(t, playlistSorts(), conn.PlaylistSorts, "it offers the playlist orders it lists in")
	}

	conn := Kind{}.Connect(ctx, &acct, storedFor(t, &acct, map[string]secrets.Secret{}), httpx.NewClient())
	require.ErrorIs(t, conn.Err, accounts.ErrMissingDetails)

	bad := acct
	bad.URL = "jf.example"
	conn = Kind{}.Connect(ctx, &bad, storedFor(t, &bad, fields), httpx.NewClient())
	require.EqualError(t, conn.Err, "connect den: den: server URL must start with http:// or https://")
}

// storedFor returns a secrets store that holds an account's credential fields, and sets the
// account's Fields to their names.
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

	values := map[string]string{signin.FieldURL: "https://jellyfin.example.com", signin.FieldUser: "nick"}
	given := map[string]secrets.Secret{signin.FieldPassword: secrets.New("hunter2")}
	kind := Kind{Poll: time.Millisecond, FFmpeg: false}
	methods := kind.Methods()

	assert.Equal(t, []string{signin.MethodPassword, signin.MethodQuickConnect}, methodNames(methods))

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

// TestKindDeclaration covers what a Jellyfin server tells the frontends. Its token belongs to its
// user. It gives the fields and methods an edit takes and the credential item a sign-in keeps.
//
// That item's name must never change because the stored token could not be read then.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{}.Declaration()

	assert.Equal(t, accounts.KindJellyfin, decl.Name)
	assert.Equal(t, "Jellyfin", decl.Label)
	assert.False(t, decl.PlaysVideos || decl.UserPosted || decl.Links(), "a library of the user's own")
	assert.True(t, decl.UserSignsIn)
	assert.Equal(t, Kind{}.Methods(), decl.Methods)
	assert.Contains(t, decl.EditFields, signin.MethodQuickConnect)
	assert.Equal(t, "token", fieldToken)

	password, err := signin.MethodNamed(decl.Methods, signin.MethodPassword)
	require.NoError(t, err)
	assert.True(t, password.Fields[1].EditRequired, "a new password signs in as the user")
}

// TestKindEdits covers a Jellyfin edit. A new user without a password is refused. An edit signs in
// again through Quick Connect unless it gives a password.
func TestKindEdits(t *testing.T) {
	t.Parallel()

	kind := Kind{}
	acct := accounts.Account{Kind: accounts.KindJellyfin, URL: "https://jf.example", User: "nick"}
	newUser := signin.Inputs{Text: map[string]string{signin.FieldUser: "ana"}, Secrets: nil}
	withPassword := signin.Inputs{
		Text: map[string]string{signin.FieldUser: "ana"}, Secrets: map[string]secrets.Secret{
			signin.FieldPassword: secrets.New("pw"),
		},
	}
	sameUser := signin.Inputs{Text: map[string]string{signin.FieldUser: "nick"}, Secrets: nil}

	assert.Empty(t, kind.MethodOf(&acct))
	require.ErrorIs(t, kind.CheckEdit(&acct, &newUser), accounts.ErrNewUserSignsIn)
	require.NoError(t, kind.CheckEdit(&acct, &withPassword))
	require.NoError(t, kind.CheckEdit(&acct, &sameUser))

	summary, err := kind.Summary(&acct)
	require.NoError(t, err)
	assert.Equal(t, "nick at https://jf.example", summary)

	again, withPasswordAgain := sameUser, withPassword
	again.SignInAgain, withPasswordAgain.SignInAgain = true, true

	plan, err := kind.PlanEdit(&acct, &again)
	require.NoError(t, err)
	assert.Equal(t, signin.MethodQuickConnect, plan.SignIn)

	plan, err = kind.PlanEdit(&acct, &withPasswordAgain)
	require.NoError(t, err)
	assert.Equal(t, accounts.EditPlan{SignIn: "", Method: signin.MethodPassword, Forget: nil}, plan)

	plan, err = kind.PlanEdit(&acct, &sameUser)
	require.NoError(t, err)
	assert.Empty(t, plan.SignIn)
}

// TestKindSameLibrary covers which sign-ins give a Jellyfin source another library. Jellyfin gives each
// user of each server an ID of its own, so only another ID does.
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
		{name: "the same ID", before: accounts.Account{User: "nick", Extra: map[string]string{extraUser: "u1"}}, after: accounts.Account{User: "renamed", Extra: map[string]string{extraUser: "u1"}}, want: true},
		{name: "another ID", before: accounts.Account{User: "nick", Extra: map[string]string{extraUser: "u1"}}, after: accounts.Account{User: "nick", Extra: map[string]string{extraUser: "u2"}}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Kind{}.SameLibrary(&tt.before, &tt.after))
		})
	}
}
