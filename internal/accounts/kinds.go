// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"errors"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Declaration is what a kind of source tells the frontends of itself: its names, its sign-in
// methods and the rules its add and edit follow. Both frontends read it, so neither declares a
// kind's rules of its own.
type Declaration struct {
	// Name is the kind, as the accounts name it, such as [KindSubsonic].
	Name string
	// Label names the kind, such as Jellyfin.
	Label string
	// Home is the address a source of the kind records when it reaches a service rather than a
	// server of the user's, such as https://soundcloud.com, or "".
	Home string
	// DefaultName is the name a new source gets when the user names none, or "" when the user
	// names every source of the kind.
	DefaultName string
	// Methods are the kind's sign-in methods, each with the fields its Begin reads, in the order a
	// form offers them.
	Methods []signin.Method
	// EditFields names what an edit of a source changes beside its name, in the order the kind
	// takes them: the fields it takes, such as url, and the sign-in methods it signs in again
	// with, such as quick-connect. A kind with none takes a new name alone.
	EditFields []string
	// StoreOnSignIn reports whether the kind's add and edit reach the secrets store only for a
	// sign-in that keeps credentials, such as a YouTube source's Google account.
	StoreOnSignIn bool
	// RenewsOnCheck reports whether a check of a source spends the credential it signs in with,
	// such as a refresh token that every renewal replaces. Such a check stores the one that
	// replaces it, so it needs the instance lock.
	RenewsOnCheck bool
	// Renames reports whether an edit of a source changes its name alone, keeping its sign-in and
	// its player.
	Renames bool
	// UserSignsIn reports whether a source's credentials belong to its user. An edit that changes
	// the user then signs in again.
	UserSignsIn bool
	// Relink reports whether an edit that renames also offers to sign in to the source again.
	Relink bool
}

// EditPlan is how an edit changes a source, as its kind plans it.
type EditPlan struct {
	// SignIn is the sign-in method the edit signs in again with, through a flow whose prompts the
	// user is shown, or "" for an edit that signs in with nothing the user approves.
	SignIn string
	// Method is the sign-in method an edit that gives a secret signs in again with, and the one
	// the edit revises the source with otherwise.
	Method string
	// Forget are the credential fields the edit deletes from the secrets store, when the edit
	// leaves a sign-in, such as a Google account. It is empty for one that leaves a sign-in with no
	// credentials kept, and nil for an edit that leaves none.
	Forget []string
}

// Declarer hands out what each kind of source declares of itself, as the accounts manager does.
type Declarer interface {
	// Declaration returns what kind declares of itself, or fails for a kind no driver declares.
	Declaration(kind string) (Declaration, error)
}

// Names names sources as gofi shows them outside the TUI, such as on the desktop: a listed
// source by its own name, such as Navidrome, and any other by [SourceLabel], such as Internet
// radio.
type Names struct {
	// Registry lists the sources.
	Registry *source.Registry
	// Kinds declares the label of each kind of source, which names a source the registry does
	// not list.
	Kinds Declarer
}

// PlaysVideos reports whether a source's tracks are videos, as a YouTube source's are. It tells
// by the kind the key starts with, as [Account.Key] makes it.
//
// Parameters:
//   - key: the source's key, such as youtube:4.
//
// Returns:
//   - bool: whether the source plays videos.
func PlaysVideos(key string) bool {
	return kindOf(key) == KindYouTube
}

// UserPosted reports whether a source's tracks are posted by its users, as YouTube's videos and
// SoundCloud's tracks are. It tells by the kind the key starts with. The user who posted a track
// is the track's artist, and can stand where another source's track names its album.
//
// Parameters:
//   - key: the source's key, such as soundcloud:4.
//
// Returns:
//   - bool: whether users post the source's tracks.
func UserPosted(key string) bool {
	kind := kindOf(key)

	return kind == KindYouTube || kind == KindSoundCloud
}

// SourceLabel returns the display name of a source by its key: Local, Internet radio, or the
// label the kind its key starts with declares, such as Subsonic for subsonic:3.
//
// Parameters:
//   - key: the source's key.
//   - kinds: declares the label of each kind of source, or nil to declare none.
//
// Returns:
//   - string: the display name, Unknown for no key, or the kind capitalized when no driver
//     declares it.
func SourceLabel(key string, kinds Declarer) string {
	switch kind := kindOf(key); kind {
	case source.LocalKey:
		return source.LocalLabel
	case source.RadioKey:
		return source.RadioLabel
	case "":
		return "Unknown"
	default:
		if kinds == nil {
			return labelOf(kind, "")
		}

		decl, err := kinds.Declaration(kind)
		if err != nil {
			return labelOf(kind, "")
		}

		return labelOf(kind, decl.Label)
	}
}

// Name returns the display name of the source with key.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - string: the name.
func (n Names) Name(key string) string {
	if name, ok := n.Registry.Named(key); ok {
		return name
	}

	return SourceLabel(key, n.Kinds)
}

// AddOpensStore reports whether the secrets store opens before the kind's add does, so the user
// gives no secret that has nowhere to go. It does for every add but one that reaches the store
// only for a sign-in the user chooses.
//
// Returns:
//   - bool: whether the store opens first.
func (d *Declaration) AddOpensStore() bool {
	return !d.StoreOnSignIn
}

// EditOpensStore reports whether the secrets store opens before the kind's edit does, as an edit
// that can change the credentials it keeps needs. It does not for an edit that renames alone and
// offers no sign-in again. Nor does it for an edit that reaches the store only for a sign-in the
// user chooses. It does for every other edit.
//
// Returns:
//   - bool: whether the store opens first.
func (d *Declaration) EditOpensStore() bool {
	return !d.StoreOnSignIn && (!d.Renames || d.Relink)
}

// StoreClosed reports whether a failure is the secrets store's, which opening the store fixes: a
// keyring that does not answer, or a secrets file that is locked or not there yet.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the store is closed.
func StoreClosed(err error) bool {
	return errors.Is(err, secrets.ErrUnavailable) || errors.Is(err, secrets.ErrLocked) ||
		errors.Is(err, secrets.ErrNoFile)
}

// kindOf returns the kind a source's key starts with, the part before its colon.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: the kind, or the whole key when it has no colon.
func kindOf(key string) string {
	kind, _, _ := strings.Cut(key, ":")

	return kind
}

// labelOf returns the label a source of kind shows: the label its kind declares, or the kind
// capitalized for a kind no driver declares.
//
// Parameters:
//   - kind: the kind, such as soundcloud.
//   - label: the label the kind declares, such as SoundCloud, or "".
//
// Returns:
//   - string: the label.
func labelOf(kind, label string) string {
	if label != "" {
		return label
	}

	return strings.ToUpper(kind[:1]) + kind[1:]
}
