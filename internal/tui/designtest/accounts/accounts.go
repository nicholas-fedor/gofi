// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Accounts is a manager of Subsonic, Jellyfin, Plex, SoundCloud and YouTube sources. It hands each
// call to the fake of the source's kind, as the accounts manager hands it to the kind. It finds the
// kind by the kind itself or by the kind its key starts with.
type Accounts struct {
	// Subsonic answers the calls for Subsonic servers.
	Subsonic *Subsonic
	// Jellyfin answers the calls for Jellyfin servers.
	Jellyfin *Jellyfin
	// Plex answers the calls for Plex servers.
	Plex *Plex
	// SoundCloud answers the calls for SoundCloud sources.
	SoundCloud *SoundCloud
	// YouTube answers the calls for YouTube sources.
	YouTube *YouTube
}

// NewAccounts returns a manager over a new fake of each kind.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Accounts: the manager.
func NewAccounts(t *testing.T) *Accounts {
	t.Helper()

	return &Accounts{
		Subsonic: NewSubsonic(), Jellyfin: NewJellyfin(t), Plex: NewPlex(t),
		SoundCloud: NewSoundCloud(t, new(ServerConn(accounts.KindSoundCloud+":7", "SoundCloud",
			accounts.KindSoundCloud))),
		YouTube: NewYouTube(t, new(ServerConn(YouTubeKey, "YouTube", accounts.KindYouTube))),
	}
}

// Add hands the add to the fake of kind.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the server's kind.
//   - name: the source's name, or "" for one the sign-in names.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: the fake's connection.
//   - signin.Result: what the fake found.
//   - error: the fake's failure.
func (a *Accounts) Add(
	ctx context.Context, kind, name string, flow signin.Flow,
) (source.Connection, signin.Result, error) {
	switch kind {
	case accounts.KindJellyfin:
		return a.Jellyfin.Add(ctx, kind, name, flow)
	case accounts.KindPlex:
		return a.Plex.Add(ctx, kind, name, flow)
	case accounts.KindSoundCloud:
		return a.SoundCloud.Add(ctx, kind, name, flow)
	case accounts.KindYouTube:
		return a.YouTube.Add(ctx, kind, name, flow)
	default:
	}

	return a.Subsonic.Add(ctx, kind, name, flow)
}

// Begin hands the start to the fake of kind.
//
// Parameters:
//   - ctx: bounds the start.
//   - kind: the server's kind.
//   - method: the sign-in method.
//   - in: the form.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the fake's failure.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (a *Accounts) Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error) {
	switch kind {
	case accounts.KindJellyfin:
		return a.Jellyfin.Begin(ctx, kind, method, in)
	case accounts.KindPlex:
		return a.Plex.Begin(ctx, kind, method, in)
	case accounts.KindSoundCloud:
		return a.SoundCloud.Begin(ctx, kind, method, in)
	case accounts.KindYouTube:
		return a.YouTube.Begin(ctx, kind, method, in)
	default:
	}

	return a.Subsonic.Begin(ctx, kind, method, in)
}

// BeginAgain hands the start to the fake of the server with key.
//
// Parameters:
//   - ctx: bounds the start.
//   - key: the server's key.
//   - method: the sign-in method.
//   - in: the form.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the fake's failure.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (a *Accounts) BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error) {
	switch {
	case ofKind(key, accounts.KindJellyfin):
		return a.Jellyfin.BeginAgain(ctx, key, method, in)
	case ofKind(key, accounts.KindPlex):
		return a.Plex.BeginAgain(ctx, key, method, in)
	case ofKind(key, accounts.KindSoundCloud):
		return a.SoundCloud.BeginAgain(ctx, key, method, in)
	case ofKind(key, accounts.KindYouTube):
		return a.YouTube.BeginAgain(ctx, key, method, in)
	default:
	}

	return a.Subsonic.BeginAgain(ctx, key, method, in)
}

// CheckNew takes every add, as each fake's kind is ready to add, and hands back the name typed.
//
// Parameters:
//   - ctx: unused.
//   - kind: unused.
//   - name: the name typed, or "".
//
// Returns:
//   - string: name.
//   - error: nil.
func (*Accounts) CheckNew(_ context.Context, _, name string) (string, error) {
	return name, nil
}

// Declaration returns what the driver of kind declares of it, as the accounts manager hands it
// out, so the dialogs read each kind's own rules.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - accounts.Declaration: the declaration.
//   - error: [manager.ErrUnknownKind] for a kind no driver declares.
func (*Accounts) Declaration(kind string) (accounts.Declaration, error) {
	signer, ok := Kinds()[kind]
	if !ok {
		return accounts.Declaration{}, fmt.Errorf("%w: %q", manager.ErrUnknownKind, kind)
	}

	return signer.Declaration(), nil
}

// Edit hands the edit to the fake of the server with key.
//
// Parameters:
//   - ctx: bounds the edit.
//   - key: the server's key.
//   - name: the new name.
//   - method: the sign-in method.
//   - in: the form.
//
// Returns:
//   - source.Connection: the fake's connection.
//   - error: the fake's failure.
func (a *Accounts) Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error) {
	switch {
	case ofKind(key, accounts.KindJellyfin):
		return a.Jellyfin.Edit(ctx, key, name, method, in)
	case ofKind(key, accounts.KindYouTube):
		return a.YouTube.Edit(ctx, key, name, method, in)
	default:
	}

	return a.Subsonic.Edit(ctx, key, name, method, in)
}

// EditSignIn hands the edit to the YouTube fake for a YouTube source, and else to the Jellyfin
// fake. These are the kinds whose edit signs in by steps.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - key: the source's key.
//   - name: the new name.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: the fake's connection.
//   - error: the fake's failure.
func (a *Accounts) EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error) {
	if ofKind(key, accounts.KindYouTube) {
		return a.YouTube.EditSignIn(ctx, key, name, flow)
	}

	return a.Jellyfin.EditSignIn(ctx, key, name, flow)
}

// Kept hands the read to the YouTube fake, the one kind whose dialog shows a kept credential.
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the source's key.
//   - field: the credential field.
//
// Returns:
//   - secrets.Secret: the credential.
//   - error: the fake's failure.
func (a *Accounts) Kept(ctx context.Context, key, field string) (secrets.Secret, error) {
	return a.YouTube.Kept(ctx, key, field)
}

// Rename hands the rename to the fake of the source with key: Plex's or SoundCloud's, the kinds
// the dialogs rename alone.
//
// Parameters:
//   - ctx: bounds the rename.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account under its new name.
//   - error: the fake's failure.
func (a *Accounts) Rename(ctx context.Context, key, name string) (accounts.Account, error) {
	if ofKind(key, accounts.KindPlex) {
		return a.Plex.Rename(ctx, key, name)
	}

	return a.SoundCloud.Rename(ctx, key, name)
}

// SignInAgain hands the sign-in to the fake of the server with key.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - key: the server's key.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: the fake's connection.
//   - error: the fake's failure.
func (a *Accounts) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	switch {
	case ofKind(key, accounts.KindJellyfin):
		return a.Jellyfin.SignInAgain(ctx, key, flow)
	case ofKind(key, accounts.KindPlex):
		return a.Plex.SignInAgain(ctx, key, flow)
	case ofKind(key, accounts.KindSoundCloud):
		return a.SoundCloud.SignInAgain(ctx, key, flow)
	case ofKind(key, accounts.KindYouTube):
		return a.YouTube.SignInAgain(ctx, key, flow)
	default:
	}

	return a.Subsonic.SignInAgain(ctx, key, flow)
}

// Test hands the test to the Subsonic fake, the one kind the dialogs test.
//
// Parameters:
//   - ctx: bounds the test.
//   - kind: the server's kind.
//   - method: the sign-in method.
//   - in: the form.
//
// Returns:
//   - signin.Result: what the fake found.
//   - error: the fake's failure.
func (a *Accounts) Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error) {
	return a.Subsonic.Test(ctx, kind, method, in)
}

// TestEdit hands the test to the Subsonic fake, the one kind the dialogs test.
//
// Parameters:
//   - ctx: bounds the test.
//   - key: the server's key.
//   - method: the sign-in method.
//   - in: the form.
//
// Returns:
//   - signin.Result: what the fake found.
//   - error: the fake's failure.
func (a *Accounts) TestEdit(ctx context.Context, key, method string, in *signin.Inputs) (signin.Result, error) {
	return a.Subsonic.TestEdit(ctx, key, method, in)
}

// Kinds returns each kind of source the fakes stand in for, as its driver builds it with no
// service to reach. The dialogs and the Sources view read what each declares.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func Kinds() map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: 0, FFmpeg: false},
		accounts.KindPlex:       plex.Kind{TV: "", Poll: 0},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: "", Base: ""},
		accounts.KindYouTube: youtube.Kind{
			Find: nil, Ends: youtube.Endpoints{Google: "", LoopbackMedia: false}, Poll: 0,
		},
	}
}

// ofKind reports whether key is the key of a server of kind.
//
// Parameters:
//   - key: the server's key.
//   - kind: the kind.
//
// Returns:
//   - bool: whether the key starts with the kind.
func ofKind(key, kind string) bool {
	return strings.HasPrefix(key, kind+":")
}

// ServerConn returns the source a fake adds: a music server in search that lists nothing yet,
// browsed through a cache as a server is.
//
// Parameters:
//   - key: the source's key.
//   - name: the source's name.
//   - kind: the source's kind.
//
// Returns:
//   - source.Connection: the source.
func ServerConn(key, name, kind string) source.Connection {
	// A kind no driver declares has no label, as the accounts manager builds its source.
	label := ""

	decl, err := (*Accounts)(nil).Declaration(kind)
	if err == nil {
		label = decl.Label
	}

	conn := source.Connection{
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false,
		Browser: nil, Lists: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil, Avail: nil,
		Refresh: nil, Test: nil, Err: nil, Sorts: catalog.AlbumSorts(), Key: key, Name: name, Kind: kind,
		Label: label, Host: "", Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: false,
	}

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultSize)
}

// Served returns the source the accounts manager lists for a music server account: server, or a
// server that could not be built for err.
//
// Parameters:
//   - t: the test.
//   - acct: the account, whose fields are none, of a kind a driver declares.
//   - server: the server, unused when err is set. It is asked for its playback source.
//   - err: why the server could not be built, or nil.
//
// Returns:
//   - source.Connection: the source.
func Served(t *testing.T, acct *accounts.Account, server source.Server, err error) source.Connection {
	t.Helper()

	decl, declErr := (*Accounts)(nil).Declaration(acct.Kind)
	require.NoError(t, declErr)

	return accounts.Serve(t.Context(), acct, decl.Label, nil, func(map[string]secrets.Secret) (source.Server, error) {
		if err != nil {
			return nil, err
		}

		return server, nil
	})
}
