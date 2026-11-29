// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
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

// kindFake is the fake of one kind of source, which answers the calls every kind answers.
type kindFake interface {
	// add finishes an add's sign-in and adds the source.
	add(ctx context.Context, kind, name string, flow signin.Flow) (source.Connection, signin.Result, error)
	// begin starts an add's sign-in.
	begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// beginAgain starts a sign-in again to the server with key.
	beginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// signInAgain finishes a sign-in again to the server with key.
	signInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error)
}

// Declared declares kinds of source by name, as the accounts manager hands them out, and no other
// kind.
//
// A test declares a kind no driver declares with it, so the kind's declaration decides what the
// frontends do and not its name.
type Declared map[string]accounts.Declaration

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
	return a.fakeOf(kind).add(ctx, kind, name, flow)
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
	return a.fakeOf(kind).begin(ctx, kind, method, in)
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
	return a.fakeOf(kindOf(key)).beginAgain(ctx, key, method, in)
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
		return a.Jellyfin.edit(ctx, key, name, method, in)
	case ofKind(key, accounts.KindYouTube):
		return a.YouTube.edit(ctx, key, name, method, in)
	default:
	}

	return a.Subsonic.edit(ctx, key, name, method, in)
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
		return a.YouTube.editSignIn(ctx, key, name, flow)
	}

	return a.Jellyfin.editSignIn(ctx, key, name, flow)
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
		return a.Plex.rename(ctx, key, name)
	}

	return a.SoundCloud.rename(ctx, key, name)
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
	return a.fakeOf(kindOf(key)).signInAgain(ctx, key, flow)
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
	return a.Subsonic.test(ctx, kind, method, in)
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
	return a.Subsonic.testEdit(ctx, key, method, in)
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
			Find: nil, Ends: youtube.Endpoints{Google: "", LoopbackMedia: false},
		},
	}
}

// Declaration returns the declaration of kind.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - accounts.Declaration: the declaration.
//   - error: [manager.ErrUnknownKind] for a kind it does not declare.
func (d Declared) Declaration(kind string) (accounts.Declaration, error) {
	decl, ok := d[kind]
	if !ok {
		return accounts.Declaration{}, fmt.Errorf("%w: %q", manager.ErrUnknownKind, kind)
	}

	return decl, nil
}

// fakeOf returns the fake of kind, the Subsonic fake for a kind no other fake answers.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - kindFake: the fake.
//
//nolint:ireturn // Each kind has a fake of its own type.
func (a *Accounts) fakeOf(kind string) kindFake {
	switch kind {
	case accounts.KindJellyfin:
		return a.Jellyfin
	case accounts.KindPlex:
		return a.Plex
	case accounts.KindSoundCloud:
		return a.SoundCloud
	case accounts.KindYouTube:
		return a.YouTube
	default:
		return a.Subsonic
	}
}

// kindOf returns the kind a server's key starts with.
//
// Parameters:
//   - key: the server's key, such as jellyfin:2.
//
// Returns:
//   - string: the kind, or the whole key when it names none.
func kindOf(key string) string {
	kind, _, _ := strings.Cut(key, ":")

	return kind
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
