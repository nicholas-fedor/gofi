// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// declared declares the labels of the kinds the drivers declare, as the accounts manager hands
// them out, and no other kind.
type declared map[string]string

// Declaration returns the declaration of kind with its label, or [errRefused] for a kind with
// none.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - Declaration: the declaration.
//   - error: [errRefused] for a kind with no label.
func (d declared) Declaration(kind string) (Declaration, error) {
	label, ok := d[kind]
	if !ok {
		return Declaration{}, errRefused
	}

	return Declaration{Name: kind, Label: label}, nil
}

// driverLabels are the labels the drivers declare.
var driverLabels = declared{
	KindSubsonic: "Subsonic", KindJellyfin: "Jellyfin", KindPlex: "Plex", KindYouTube: "YouTube",
	KindSoundCloud: "SoundCloud",
}

// TestPlaysVideos covers telling a source whose tracks are videos by its key: a YouTube key in
// any account, and no other source.
func TestPlaysVideos(t *testing.T) {
	t.Parallel()

	assert.True(t, PlaysVideos("youtube:4"))
	assert.True(t, PlaysVideos("youtube"))
	assert.False(t, PlaysVideos("local"))
	assert.False(t, PlaysVideos("subsonic:1"))
	assert.False(t, PlaysVideos("youtubefan:3"), "only the kind before the colon counts")
	assert.False(t, PlaysVideos(""))
}

// TestUserPosted covers telling a source whose users post its tracks by its key: YouTube's and
// SoundCloud's, and no library's.
func TestUserPosted(t *testing.T) {
	t.Parallel()

	assert.True(t, UserPosted("youtube:4"))
	assert.True(t, UserPosted("soundcloud:6"))
	assert.False(t, UserPosted("local"))
	assert.False(t, UserPosted("subsonic:1"))
	assert.False(t, PlaysVideos("soundcloud:6"), "SoundCloud's tracks are no videos")
}

// TestKindOf covers the kind a key starts with: the part before the colon, or the whole key.
func TestKindOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, KindYouTube, kindOf("youtube:4"))
	assert.Equal(t, "local", kindOf("local"))
	assert.Empty(t, kindOf(""))
}

// TestSourceLabel covers naming known, empty and unknown sources by their keys. A kind no driver
// declares shows capitalized.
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
// also links again, and never first for a kind that reaches the store only for a sign-in the user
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
