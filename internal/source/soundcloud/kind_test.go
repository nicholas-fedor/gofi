// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// testKind is the kind the tests sign in with: it listens on a free loopback port.
var testKind = Kind{Listen: "127.0.0.1:0", Base: ""}

// appInputs returns the inputs of a sign-in with the fake's app.
//
// Returns:
//   - *signin.Inputs: the inputs.
func appInputs() *signin.Inputs {
	return &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		soundcloudkind.FieldClientID: secrets.New(soundcloudtest.ClientID), soundcloudkind.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
	}}
}

// approved takes a flow's first step and approves it with the address the fake's browser ends
// on, pasted. Then it takes the flow's last step.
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
//   - its result, which holds the app and the refresh token and nothing else, with the username,
//     the redirect address and soundcloud.com.
//   - the source built from it once stored, which plays from the stored sign-in.
func TestKindAdd(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds, ctx := openDB(t), secretstest.NewMemory(), t.Context()

	flow, err := testKind.Begin(ctx, soundcloudkind.MethodApp, appInputs(), nil, nil, fake.Client())
	require.NoError(t, err)

	prompt, found := approved(t, fake, flow)
	assert.NotEmpty(t, prompt.URL)
	require.NoError(t, prompt.Listening)
	assert.Equal(t, "nick", found.User)
	assert.Equal(t, soundcloudkind.Home, found.URL)
	assert.Equal(t, prompt.Redirect, found.Extra[soundcloudkind.ExtraRedirect])
	assert.ElementsMatch(t, []string{soundcloudkind.FieldClientID, soundcloudkind.FieldClientSecret, soundcloudkind.FieldRefreshToken}, keysOf(found.Secrets))

	added, err := accounts.Record(ctx, db, creds, accounts.KindSoundCloud, soundcloudkind.Name, &found)
	require.NoError(t, err)
	assert.Len(t, creds.Items(), 3)

	conn := testKind.Connect(ctx, &added, creds, fake.Client())
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Open)

	checked, err := Kind{Listen: "", Base: ""}.Check(ctx, &added, nil, creds, fake.Client())
	require.NoError(t, err)
	assert.Equal(t, Summary{User: "nick", Playlists: 5}.String(), checked.Summary)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &added), "the rotated token is stored")

	_, err = testKind.Begin(ctx, "loopback", appInputs(), nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindSignInAgain covers signing in to a source again. With no app given, the sign-in uses
// the app the source keeps and listens where its redirect address says. Its approval replaces the
// refresh token and keeps the source's ID. A source whose app the store does not hold cannot
// start without one.
func TestKindSignInAgain(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds, ctx := openDB(t), secretstest.NewMemory(), t.Context()

	flow, err := testKind.Begin(ctx, soundcloudkind.MethodApp, appInputs(), nil, nil, fake.Client())
	require.NoError(t, err)

	_, found := approved(t, fake, flow)

	added, err := accounts.Record(ctx, db, creds, accounts.KindSoundCloud, soundcloudkind.Name, &found)
	require.NoError(t, err)

	none := &signin.Inputs{Text: nil, Secrets: nil}

	flow, err = testKind.Begin(ctx, soundcloudkind.MethodApp, none, &added, creds, fake.Client())
	require.NoError(t, err)

	prompt, again := approved(t, fake, flow)
	assert.Equal(t, added.Extra[soundcloudkind.ExtraRedirect], prompt.Redirect)

	relinked, err := accounts.RecordAgain(ctx, db, creds, &added, &again)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &relinked))

	flow, err = testKind.Begin(ctx, soundcloudkind.MethodApp, none, &added, secretstest.NewMemory(), fake.Client())
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

// TestKindConnect covers the source of a SoundCloud account. It keeps playlists alone, in the
// order they were added, at soundcloud.com. A source whose sign-in the store does not hold fails
// every listing and asks to sign in again.
func TestKindConnect(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()

	conn := testKind.Connect(t.Context(), &acct, signedIn(t, fake), fake.Client())
	require.NoError(t, conn.Err)
	assert.True(t, conn.PlaylistsOnly)
	assert.Equal(t, []media.AlbumSort{media.SortAdded}, conn.Sorts)
	assert.Equal(t, host, conn.Host)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.NotNil(t, conn.Avail)

	down := testKind.Connect(t.Context(), &acct, secretstest.NewMemory(), fake.Client())
	require.ErrorIs(t, down.Err, source.ErrSignIn)
	assert.Equal(t, source.StatusSignIn, down.Status)
	assert.Nil(t, down.Open)

	_, err := down.Lists.Playlists(t.Context(), media.ListQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, source.ErrSignIn)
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

// TestKindRevise covers an edit, which changes the account's name alone, leaving the account as
// it is.
func TestKindRevise(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{ID: 3, Name: "den", URL: "https://example.com", Extra: map[string]string{"a": "b"}}
	moved := &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://elsewhere.example"}, Secrets: nil}

	revised, err := testKind.Revise(&acct, moved)
	require.NoError(t, err)
	assert.Equal(t, acct, revised)
}

// TestMethods covers the sign-in methods the kind declares: Begin starts each with the fields it
// declares, and refuses a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{}
	given := map[string]secrets.Secret{soundcloudkind.FieldClientID: secrets.New("id"), soundcloudkind.FieldClientSecret: secrets.New("secret")}
	kind := testKind
	methods := kind.Methods()

	assert.Equal(t, []string{soundcloudkind.MethodApp}, methodNames(methods))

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
