// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// declared declares kinds of source by name, as the accounts manager hands them out, and no
// other kind.
type declared map[string]Declaration

// Declaration returns the declaration of kind, or the tests' refusal for a kind it does not declare.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - Declaration: the declaration.
//   - error: the tests' refusal for a kind it does not declare.
func (d declared) Declaration(kind string) (Declaration, error) {
	decl, ok := d[kind]
	if !ok {
		return Declaration{}, errRefused
	}

	return decl, nil
}

// driverLabels are the labels the drivers declare.
var driverLabels = declared{
	KindSubsonic: {Name: KindSubsonic, Label: "Subsonic"}, KindJellyfin: {Name: KindJellyfin, Label: "Jellyfin"},
	KindPlex: {Name: KindPlex, Label: "Plex"}, KindYouTube: {Name: KindYouTube, Label: "YouTube"},
	KindSoundCloud: {Name: KindSoundCloud, Label: "SoundCloud"},
}

// clipKinds are kinds no driver declares: one whose users post videos, one whose users post
// tracks, and a library whose name is a driver's.
var clipKinds = declared{
	"clips":     {Name: "clips", PlaysVideos: true, UserPosted: true},
	"posts":     {Name: "posts", UserPosted: true},
	KindYouTube: {Name: KindYouTube, Label: "YouTube"},
}

// TestPlaysVideos covers telling a source whose tracks are videos by its key: a source of a kind
// that declares it in any account, and no other source. A kind's name decides nothing, so a kind
// named "youtube" that does not declare videos plays none.
func TestPlaysVideos(t *testing.T) {
	t.Parallel()

	assert.True(t, DeclarationOf("clips:4", clipKinds).PlaysVideos)
	assert.True(t, DeclarationOf("clips", clipKinds).PlaysVideos)
	assert.False(t, DeclarationOf("local", clipKinds).PlaysVideos)
	assert.False(t, DeclarationOf("posts:1", clipKinds).PlaysVideos)
	assert.False(t, DeclarationOf("clipsfan:3", clipKinds).PlaysVideos, "only the kind before the colon counts")
	assert.False(t, DeclarationOf("", clipKinds).PlaysVideos)
	assert.False(t, DeclarationOf("youtube:4", clipKinds).PlaysVideos, "the kind's declaration decides")
	assert.False(t, DeclarationOf("clips:4", nil).PlaysVideos, "no declarations declare no videos")
}

// TestUserPosted covers telling a source whose users post its tracks by its key: a source of a
// kind that declares it, and no library's.
func TestUserPosted(t *testing.T) {
	t.Parallel()

	assert.True(t, DeclarationOf("clips:4", clipKinds).UserPosted)
	assert.True(t, DeclarationOf("posts:6", clipKinds).UserPosted)
	assert.False(t, DeclarationOf("local", clipKinds).UserPosted)
	assert.False(t, DeclarationOf("youtube:4", clipKinds).UserPosted, "the kind's declaration decides")
	assert.False(t, DeclarationOf("posts:6", clipKinds).PlaysVideos, "the posted tracks are no videos")
	assert.False(t, DeclarationOf("posts:6", nil).UserPosted)
}

// TestDeclarationLinks covers telling a kind that signs in by linking: one that declares the link
// method, whatever its name, and no other. A kind named plex that does not declare it does not.
func TestDeclarationLinks(t *testing.T) {
	t.Parallel()

	code := signin.Method{Name: signin.MethodCode, Label: "Code", Page: "", Redirect: "", Fields: nil}
	link := signin.Method{Name: signin.MethodLink, Label: "Link", Page: "", Redirect: "", Fields: nil}

	linking := Declaration{Name: "approves", Methods: []signin.Method{code, link}}
	assert.True(t, linking.Links())

	coded := Declaration{Name: KindPlex, Methods: []signin.Method{code}}
	assert.False(t, coded.Links(), "the methods decide")

	var none Declaration
	assert.False(t, none.Links())
}

// TestKindOf covers the kind a key starts with: the part before the colon, or the whole key.
func TestKindOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, KindYouTube, kindOf("youtube:4"))
	assert.Equal(t, "local", kindOf("local"))
	assert.Empty(t, kindOf(""))
}

// TestSourceLabel covers naming known, empty and unknown sources by their keys. A kind without a
// declaration shows capitalized.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]string{
		"local": "Local", "navidrome:3": "Navidrome", "radio": "Internet radio", "youtube:7": "YouTube",
		"soundcloud:6": "SoundCloud", "": "Unknown", "funkwhale": "Funkwhale", "plex:2": "Plex",
		"jellyfin:1": "Jellyfin", "subsonic:4": "Subsonic",
	} {
		assert.Equal(t, want, SourceLabel(key, driverLabels), key)
	}
}

// TestNames covers naming a source by its listed name, as an account named Navidrome on a
// Subsonic server is, and an unlisted one by its kind.
func TestNames(t *testing.T) {
	t.Parallel()

	registry := source.NewRegistry()
	registry.Put(&source.Connection{Key: "subsonic:3", Name: "Navidrome", InSearch: true})

	names := Names{Registry: registry, Kinds: driverLabels}
	assert.Equal(t, "Navidrome", names.Name("subsonic:3"))
	assert.Equal(t, "Internet radio", names.Name(source.RadioKey))
	assert.Equal(t, "SoundCloud", names.Name("soundcloud:6"), "an unlisted source shows its kind's label")
}

// TestDeclarationOpensStore covers when the secrets store opens before a kind's dialogs: before
// every add and edit of a kind that keeps credentials, before an edit that renames only when it
// also links again, and never first for a kind that uses the store only for a sign-in the user
// chooses.
func TestDeclarationOpensStore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		decl       Declaration
		add, edits bool
	}{
		{"server", Declaration{Name: KindSubsonic}, true, true},
		{"renames", Declaration{Name: KindSoundCloud, Renames: true}, true, false},
		{"renames and links", Declaration{Name: KindPlex, Renames: true, Relink: true}, true, true},
		{"on sign-in", Declaration{Name: KindYouTube, StoreOnSignIn: true}, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.add, tt.decl.AddOpensStore())
			assert.Equal(t, tt.edits, tt.decl.EditOpensStore())
		})
	}
}

// TestStoreClosed covers the failures opening the secrets store fixes, wrapped or not, and one it
// does not.
func TestStoreClosed(t *testing.T) {
	t.Parallel()

	assert.True(t, StoreClosed(secrets.ErrUnavailable))
	assert.True(t, StoreClosed(fmt.Errorf("open: %w", secrets.ErrLocked)))
	assert.True(t, StoreClosed(secrets.ErrNoFile))
	assert.False(t, StoreClosed(secrets.ErrNotFound))
}
