// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser/browsertest"
)

// newFinder returns a finder that asks a fake radio-browser and remembers its searches in a file
// of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Finder: the finder.
//   - *browsertest.Fake: the fake, which lists [browsertest.Stations].
func newFinder(t *testing.T) (Finder, *browsertest.Fake) {
	t.Helper()

	fake := browsertest.New(t, browsertest.Stations())
	client := browser.New(browser.Options{
		HTTP: &http.Client{}, Resolver: nil, Shuffle: nil, UserAgent: "gofi/test", Servers: []string{fake.URL()},
	})

	return Finder{Directory: client, Memory: filepath.Join(t.TempDir(), "cache", "radio-search.json")}, fake
}

// TestResolve covers the IDs a pick takes: a full UUID in any case, with or without a search, the
// start of one from the last search, and the IDs that name no station or several.
func TestResolve(t *testing.T) {
	t.Parallel()

	finder, _ := newFinder(t)

	id, err := finder.resolve(" " + strings.ToUpper(browsertest.FIP) + " ")
	require.NoError(t, err)
	assert.Equal(t, browsertest.FIP, id, "a full id needs no search")

	_, err = finder.resolve("56f6bfc1")
	require.ErrorIs(t, err, ErrUnknownID, "no search is remembered")

	require.NoError(t, finder.remember([]browser.Station{
		{UUID: browsertest.FIP}, {UUID: browsertest.Paradise}, {UUID: "9a1c3e5f-0000-4000-8000-000000000000"},
	}))

	info, err := os.Stat(finder.Memory)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the search is the user's own")

	id, err = finder.resolve("56F6BFC1")
	require.NoError(t, err)
	assert.Equal(t, browsertest.FIP, id)

	_, err = finder.resolve("9a1c3e5f")
	require.ErrorIs(t, err, ErrAmbiguousID)

	id, err = finder.resolve("9a1c3e5f-7")
	require.NoError(t, err)
	assert.Equal(t, browsertest.Paradise, id)

	for _, unknown := range []string{"0f2e4d6c", "56f", ""} {
		_, err = finder.resolve(unknown)
		require.ErrorIs(t, err, ErrUnknownID, unknown)
	}
}

// TestResolveUnreadable covers a memory file that does not decode naming no station, and one
// that cannot be read failing.
func TestResolveUnreadable(t *testing.T) {
	t.Parallel()

	garbled := filepath.Join(t.TempDir(), "radio-search.json")
	require.NoError(t, os.WriteFile(garbled, []byte("{not json"), 0o600))

	_, err := Finder{Directory: nil, Memory: garbled}.resolve("56f6bfc1")
	require.ErrorIs(t, err, ErrUnknownID)

	_, err = Finder{Directory: nil, Memory: t.TempDir()}.resolve("56f6bfc1")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrUnknownID)

	blocked := filepath.Join(garbled, "radio-search.json")
	require.Error(t, Finder{Directory: nil, Memory: blocked}.remember(nil), "the cache directory is a file")
}

// TestShortIDs covers the IDs a search shows: eight characters each, and more while two
// stations share their start.
func TestShortIDs(t *testing.T) {
	t.Parallel()

	assert.Empty(t, shortIDs(nil))
	assert.Equal(t, []string{"56f6bfc1", "9a1c3e5f"}, shortIDs([]browser.Station{
		{UUID: browsertest.FIP}, {UUID: browsertest.Paradise},
	}))
	assert.Equal(t, []string{"56f6bfc1-0", "56f6bfc1-1"}, shortIDs([]browser.Station{
		{UUID: browsertest.FIP}, {UUID: "56f6bfc1-1b2c-4c7f-a7b4-1d6b2a0c3e01"},
	}))
	assert.Equal(t, []string{browsertest.FIP, browsertest.FIP}, shortIDs([]browser.Station{
		{UUID: browsertest.FIP}, {UUID: browsertest.FIP},
	}), "the same station twice shows its whole id")
}
