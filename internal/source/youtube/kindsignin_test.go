// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestKindDeclaration covers what a YouTube source tells the frontends: its own name, its home,
// a store reached only for a Google sign-in, the page Google's code is entered at, the fields an
// edit changes, and the credential items a Google sign-in keeps, whose names must never change so
// the stored credentials stay readable.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{Find: anyYtdlp, Ends: Endpoints{}, Poll: 0}.Declaration()

	assert.Equal(t, accounts.KindYouTube, decl.Name)
	assert.Equal(t, "YouTube", decl.DefaultName)
	assert.Equal(t, "https://www.youtube.com", decl.Home)
	assert.True(t, decl.StoreOnSignIn)
	assert.False(t, decl.AddOpensStore())
	assert.False(t, decl.EditOpensStore())
	assert.Equal(t, []string{youtubelogin.FieldBrowser, youtubelogin.FieldGoogle, signin.MethodGoogle}, decl.EditFields)

	google, err := signin.MethodNamed(decl.Methods, signin.MethodGoogle)
	require.NoError(t, err)
	assert.Equal(t, "https://www.google.com/device", google.Page)
	assert.Equal(t, []string{"client-id", "client-secret", "refresh-token"}, youtubelogin.GoogleFields())
}

// TestKindReady covers the check an add makes of yt-dlp: one that answers its version, one that
// is not installed, and one that fails to run.
func TestKindReady(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})
	ready := Kind{Find: func() (*ytdlp.Runner, error) { return yt.Runner(), nil }, Ends: Endpoints{}, Poll: 0}
	require.NoError(t, ready.Ready(t.Context()))

	missing := Kind{Find: noYtdlp, Ends: Endpoints{}, Poll: 0}
	require.ErrorIs(t, missing.Ready(t.Context()), toolchain.ErrNoYtdlp)

	broken := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stderr: "ERROR: broken\n", Exit: 1})
	failing := Kind{Find: func() (*ytdlp.Runner, error) { return broken.Runner(), nil }, Ends: Endpoints{}, Poll: 0}
	err := failing.Ready(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "check yt-dlp")
}

// TestKindPlanEdit covers the Google rule of an edit: turning on a Google account the source keeps
// a sign-in for reuses it, and one it keeps none for, or a new client, signs in. An edit that asks
// to sign in again always signs in. Forgetting the account deletes its fields, and any other
// edit revises the source.
func TestKindPlanEdit(t *testing.T) {
	t.Parallel()

	kept := googleAccount()
	unkept := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{}}
	on := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil}
	client := signin.Inputs{
		Text:    map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn},
		Secrets: map[string]secrets.Secret{signin.FieldClientID: secrets.New("other")},
	}
	forget := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleForget}, Secrets: nil}
	cookies := signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: "firefox"}, Secrets: nil}
	again := signin.Inputs{Text: cookies.Text, Secrets: nil, SignInAgain: true}

	tests := []struct {
		acct *accounts.Account
		in   *signin.Inputs
		want accounts.EditPlan
		name string
	}{
		{&kept, &on, accounts.EditPlan{SignIn: "", Method: signin.MethodNone}, "kept Google on"},
		{&unkept, &on, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "none kept"},
		{&kept, &client, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "new client"},
		{&kept, &again, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "again"},
		{
			&kept, &forget,
			accounts.EditPlan{SignIn: "", Method: signin.MethodNone, Forget: youtubelogin.GoogleFields()},
			"forget",
		},
		{&unkept, &forget, accounts.EditPlan{SignIn: "", Method: signin.MethodNone, Forget: []string{}}, "none"},
		{&kept, &cookies, accounts.EditPlan{SignIn: "", Method: signin.MethodNone}, "cookies"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := Kind{}.PlanEdit(tt.acct, tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, plan)
		})
	}
}

// TestKindEditChecks covers what a YouTube edit refuses and how it reports a source: a browser
// gofi does not read, a summary of how the source reaches the account, and a revise that
// forgets the Google account's channel.
func TestKindEditChecks(t *testing.T) {
	t.Parallel()

	acct := googleAccount()
	odd := signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: "netscape"}, Secrets: nil}

	require.ErrorIs(t, Kind{}.CheckEdit(&acct, &odd), browsers.ErrUnknown)
	require.NoError(t, Kind{}.CheckEdit(&acct, &signin.Inputs{Text: nil, Secrets: nil}))
	assert.Empty(t, Kind{}.MethodOf(&acct))

	summary, err := Kind{}.Summary(&acct)
	require.NoError(t, err)
	assert.Contains(t, summary, "Google account")

	bad := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "odd"}}
	_, err = Kind{}.Summary(&bad)
	require.ErrorIs(t, err, youtubelogin.ErrBadLogin)

	forget := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleForget}, Secrets: nil}
	forgotten, err := Kind{}.Revise(&acct, &forget)
	require.NoError(t, err)
	assert.Empty(t, forgotten.User)
	assert.Empty(t, forgotten.Extra)
}
