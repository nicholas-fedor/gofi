// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// testKind is the kind the tests sign in with, which listens on a free loopback port.
var testKind = Kind{Listen: "127.0.0.1:0", Base: ""}

// appInputs returns the inputs of a sign-in with the fake's app.
//
// Returns:
//   - *signin.Inputs: the inputs.
func appInputs() *signin.Inputs {
	return &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		signin.FieldClientID: secrets.New(soundcloudtest.ClientID), signin.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
	}}
}

// approved takes a flow's first step, approves it with the address the fake's browser ends on,
// pasted, and takes the flow's last step.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - flow: the flow.
//
// Returns:
//   - signin.Prompt: the first step.
//   - signin.Result: what the sign-in found.
func approved(t *testing.T, fake *soundcloudtest.Fake, flow signin.Flow) (signin.Prompt, signin.Result) {
	t.Helper()

	t.Cleanup(func() { _ = flow.Close() })

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	require.NotNil(t, prompt.Paste)

	link, ok := flow.(*linkFlow)
	require.True(t, ok)
	require.NoError(t, prompt.Paste(t.Context(), browse(t, fake, link.link)))

	found, err := signin.Finish(t.Context(), flow)
	require.NoError(t, err)

	return prompt, found
}

// TestKindAdd covers a sign-in with the user's app:
//   - its page and redirect address.
//   - its result. The credentials are the app and the refresh token alone, and the username, the
//     redirect address, and soundcloud.com come with them.
//   - the source built from it once stored, which plays from the stored sign-in.
func TestKindAdd(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds, ctx := openDB(t), secretstest.NewMemory(), t.Context()

	flow, err := testKind.Begin(ctx, signin.MethodApp, appInputs(), nil, nil, fake.Client())
	require.NoError(t, err)

	prompt, found := approved(t, fake, flow)
	assert.NotEmpty(t, prompt.URL)
	assert.Equal(t, 10*time.Minute, prompt.Expires, "the sign-in waits as long as the listener does")
	require.NoError(t, prompt.Listening)
	assert.Equal(t, "nick", found.User)
	assert.Equal(t, home, found.URL)
	assert.Equal(t, prompt.Redirect, found.Extra[extraRedirect])
	assert.ElementsMatch(t, []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}, keysOf(found.Secrets))

	added, err := accounts.Record(ctx, db, creds, accounts.KindSoundCloud, name, &found)
	require.NoError(t, err)
	assert.Len(t, creds.Items(), 3)

	conn := testKind.Connect(ctx, &added, creds, fake.Client())
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Open)

	checked, err := Kind{Listen: "", Base: ""}.Check(ctx, &added, nil, creds, fake.Client())
	require.NoError(t, err)
	assert.Equal(t, card{User: "nick", Playlists: 5}.String(), checked.Summary)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &added), "the rotated token is stored")

	_, err = testKind.Begin(ctx, "loopback", appInputs(), nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindSignInAgain covers signing in to a source again.
//
// With no app given, the sign-in uses the app the source keeps and listens where its redirect
// address says. Its approval replaces the refresh token and keeps the source's ID. A source whose
// app the store does not hold cannot start without one.
func TestKindSignInAgain(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds, ctx := openDB(t), secretstest.NewMemory(), t.Context()

	flow, err := testKind.Begin(ctx, signin.MethodApp, appInputs(), nil, nil, fake.Client())
	require.NoError(t, err)

	_, found := approved(t, fake, flow)

	added, err := accounts.Record(ctx, db, creds, accounts.KindSoundCloud, name, &found)
	require.NoError(t, err)

	none := &signin.Inputs{Text: nil, Secrets: nil}

	flow, err = testKind.Begin(ctx, signin.MethodApp, none, &added, creds, fake.Client())
	require.NoError(t, err)

	prompt, again := approved(t, fake, flow)
	assert.Equal(t, added.Extra[extraRedirect], prompt.Redirect)

	relinked, err := accounts.RecordAgain(ctx, db, creds, testKind, &added, &again)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &relinked))

	flow, err = testKind.Begin(ctx, signin.MethodApp, none, &added, secretstest.NewMemory(), fake.Client())
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

// TestKindConnect covers the source of a SoundCloud account. It keeps playlists alone, in the order
// they were added, at soundcloud.com. A source whose sign-in the store does not hold fails every
// listing and asks to sign in again.
func TestKindConnect(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)
	assert.True(t, conn.PlaylistsOnly)
	assert.Equal(t, []catalog.AlbumSort{catalog.SortAdded}, conn.Sorts)
	assert.Equal(t, playlistSorts(), conn.PlaylistSorts)
	assert.Equal(t, host, conn.Host)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.NotNil(t, conn.Avail)

	down := testKind.Connect(t.Context(), &acct, secretstest.NewMemory(), fake.Client())
	require.ErrorIs(t, down.Err, source.ErrSignIn)
	assert.Equal(t, source.StatusSignIn, down.Status)
	assert.Nil(t, down.Open)

	_, err := down.Lists.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistAdded})
	require.ErrorIs(t, err, source.ErrSignIn)
}

// TestKindKeepsListings covers a playlist that opens again. Its tracks come from memory with their
// availability, and from SoundCloud again after a refresh.
func TestKindKeepsListings(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)

	for range 2 {
		likes, err := conn.Lists.PlaylistTracks(t.Context(), likesRef)
		require.NoError(t, err)
		assert.Equal(t, []string{"Night Drive", "Morning Light", "Teaser", "Locked Away"}, titles(likes))
		assert.Equal(t, catalog.PreviewOnly, conn.Avail.Availability(likes[2].Ref))
	}

	assert.Len(t, fake.Calls(), 1)

	conn.Refresh()

	_, err := conn.Lists.PlaylistTracks(t.Context(), likesRef)
	require.NoError(t, err)
	assert.Len(t, fake.Calls(), 2)
}

// TestKindKeepsPlaylists covers one reading of the account's playlists, which answers the check as gofi
// starts and every order. A refresh reads them again. The user's test does too, and the listings after
// it come from what it read.
func TestKindKeepsPlaylists(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)

	list := func(order catalog.PlaylistSort) {
		page, err := conn.Lists.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: order})
		require.NoError(t, err)
		assert.Equal(t, 5, page.Total)
	}

	require.NoError(t, conn.Check(t.Context()))
	list(catalog.PlaylistAdded)
	list(catalog.PlaylistName)
	assert.ElementsMatch(t, []string{"GET /me", "GET /me/playlists"}, fake.Calls())

	conn.Refresh()
	list(catalog.PlaylistName)
	assert.Len(t, fake.Calls(), 4)

	tested, err := conn.Test(t.Context())
	require.NoError(t, err)
	assert.Equal(t, source.Tested{Limits: nil, User: "nick", Playlists: 5, Counted: true}, tested)
	list(catalog.PlaylistName)
	assert.Len(t, fake.Calls(), 6)
}

// TestKindChecksAgain covers the check of a source that keeps a listing. It asks SoundCloud again, so it
// tells of an account that has to sign in again since the listing was read.
func TestKindChecksAgain(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)

	_, err := conn.Lists.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistAdded})
	require.NoError(t, err)

	fake.Change(func(opts *soundcloudtest.Options) { opts.Revoked = true })
	fake.DropAccess()

	require.ErrorIs(t, conn.Check(t.Context()), source.ErrSignIn)
}

// TestKindServiceStatus covers the status of SoundCloud's service. A search for albums, which SoundCloud has
// none of, tells nothing. The check connects it. Once the account has to sign in again, the playlists gofi
// keeps leave that status as it is.
func TestKindServiceStatus(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)

	_, err := conn.Searcher.Search(t.Context(), "night drive", catalog.KindAlbums, 10)
	require.NoError(t, err)
	assert.Equal(t, source.StatusUnchecked, conn.ServiceStatus())

	require.NoError(t, conn.Check(t.Context()))
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())

	fake.Change(func(opts *soundcloudtest.Options) { opts.Revoked = true })
	fake.DropAccess()

	_, err = conn.Searcher.Search(t.Context(), "night drive", catalog.KindTracks, 10)
	require.ErrorIs(t, err, source.ErrSignIn)

	_, err = conn.Lists.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, source.StatusSignIn, conn.ServiceStatus())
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

// TestKindRevise covers an edit returning the account as it is, since an edit changes the account's
// name alone.
func TestKindRevise(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 3, Name: "den", URL: "https://example.com", Extra: map[string]string{"a": "b"}}
	moved := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://elsewhere.example"}, Secrets: nil}

	revised, err := testKind.Revise(&acct, moved)
	require.NoError(t, err)
	assert.Equal(t, acct, revised)
}

// TestMethods covers the sign-in methods the kind declares, each started by Begin with the fields
// it declares, and the refusal of a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{}
	given := map[string]secrets.Secret{signin.FieldClientID: secrets.New("id"), signin.FieldClientSecret: secrets.New("secret")}
	kind := testKind
	methods := kind.Methods()

	assert.Equal(t, []string{signin.MethodApp}, methodNames(methods))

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

// TestKindDeclaration covers what a SoundCloud source tells the frontends:
//   - its own name.
//   - tracks its users post that are no videos.
//   - the redirect address to register.
//   - a check that renews the sign-in.
//   - an edit that renames or signs in again.
//   - the credential items a sign-in keeps.
//
// The items' names must never change, or gofi could not read the credentials already stored.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := testKind.Declaration()

	assert.Equal(t, accounts.KindSoundCloud, decl.Name)
	assert.Equal(t, "SoundCloud", decl.DefaultName)
	assert.Equal(t, "https://soundcloud.com", decl.Home)
	assert.True(t, decl.UserPosted)
	assert.False(t, decl.PlaysVideos)
	assert.False(t, decl.Links())
	assert.True(t, decl.RenewsOnCheck)
	assert.True(t, decl.Renames)
	assert.False(t, decl.EditOpensStore(), "a rename reaches no store")
	assert.Equal(t, []string{signin.MethodApp}, decl.EditFields)

	app, err := signin.MethodNamed(decl.Methods, signin.MethodApp)
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:8765/callback", app.Redirect)
	assert.Equal(t, []string{"client-id", "client-secret", "refresh-token"}, fields)
}

// TestKindEdits covers a SoundCloud edit, which renames alone or signs in again with the app.
func TestKindEdits(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{Kind: accounts.KindSoundCloud, User: "nick"}
	none := signin.Inputs{Text: nil, Secrets: nil}

	assert.Empty(t, testKind.MethodOf(&acct))
	require.NoError(t, testKind.CheckEdit(&acct, &none))

	summary, err := testKind.Summary(&acct)
	require.NoError(t, err)
	assert.Equal(t, "SoundCloud · nick", summary)

	plan, err := testKind.PlanEdit(&acct, &none)
	require.NoError(t, err)
	assert.Empty(t, plan.SignIn)

	plan, err = testKind.PlanEdit(&acct, &signin.Inputs{Text: nil, Secrets: nil, SignInAgain: true})
	require.NoError(t, err)
	assert.Equal(t, signin.MethodApp, plan.SignIn)
}

// TestKindSameLibrary covers a SoundCloud source signed in to as another user, which gives the same library.
func TestKindSameLibrary(t *testing.T) {
	t.Parallel()

	assert.True(t, testKind.SameLibrary(&accounts.Account{User: "nick"}, &accounts.Account{User: "ann"}))
}
