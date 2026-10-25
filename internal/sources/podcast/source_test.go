// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestOpen covers streaming an episode from its start: the audio arrives read ahead, named for
// its codec by the media type the host sent, or else the feed's, with the length the feed gives.
func TestOpen(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, _, episodes := subscribed(t, served)

	for _, title := range []string{"Ranged", "Whole"} {
		stream, err := source.Open(t.Context(), podcasts.Ref(episodes[title].ID))
		require.NoError(t, err, title)

		got, err := io.ReadAll(stream.Body)
		require.NoError(t, err, title)
		require.NoError(t, stream.Body.Close())

		assert.Equal(t, served.audio, got, title)
		assert.Equal(t, media.CodecMP3, stream.Codec, title)
		assert.Nil(t, stream.Redial, "an episode ends with its file")
	}

	stream, err := source.Open(t.Context(), podcasts.Ref(episodes["Ranged"].ID))
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, 26*time.Second, stream.Length)
}

// TestOpenRefuses covers episodes that do not open: a format gofi cannot tell, a file the host
// does not have, a ref that is no episode's ID, and an episode that is not in the database. The
// failure never shows an enclosure's token.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	source, _, episodes := subscribed(t, newHost(t))

	_, err := source.Open(t.Context(), podcasts.Ref(episodes["Mystery"].ID))
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = source.Open(t.Context(), podcasts.Ref(episodes["Gone"].ID))
	require.ErrorIs(t, err, ErrRefused)

	_, err = source.Open(t.Context(), "https://cdn.example/a.mp3")
	require.ErrorIs(t, err, podcasts.ErrBadRef)

	_, err = source.Open(t.Context(), "9999")
	require.ErrorIs(t, err, podcasts.ErrNoEpisode)

	_, err = source.OpenAt(t.Context(), "9999", time.Second)
	require.ErrorIs(t, err, podcasts.ErrNoEpisode)
}

// TestOpenAt covers opening an episode partway through: an MP3 from a host that sends ranges
// starts at the frame the offset lies in, while an M4A, and an MP3 from a host that sends no
// ranges, cannot start partway through.
func TestOpenAt(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, _, episodes := subscribed(t, served)

	stream, err := source.OpenAt(t.Context(), podcasts.Ref(episodes["Ranged"].ID), 10*time.Second)
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	assert.InDelta(t, 10*time.Second, stream.Start, float64(100*time.Millisecond))
	assert.Less(t, len(got), len(served.audio), "the stream starts partway through the file")
	assert.Equal(t, media.CodecMP3, stream.Codec)

	for _, title := range []string{"Apple", "Whole"} {
		_, err = source.OpenAt(t.Context(), podcasts.Ref(episodes[title].ID), 10*time.Second)
		require.ErrorIs(t, err, decode.ErrNotSeekable, title)
		assert.NotContains(t, err.Error(), "secret", title)
	}

	_, err = source.OpenAt(t.Context(), podcasts.Ref(episodes["Gone"].ID), 10*time.Second)
	require.ErrorIs(t, err, ErrRefused)
}

// TestOpenPrivate covers playing a private feed's episodes, whose rows keep no audio address:
// the source's library finds the address by the episode's GUID in one fresh fetch of the feed,
// at its full address from the secrets store, and opens the episode from its start and partway
// through without fetching the feed again.
func TestOpenPrivate(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, _, episodes := subscribedPrivate(t, served)
	added := served.feeds.Load()

	ranged := episodes["Ranged"]
	require.Empty(t, ranged.EnclosureURL)

	stream, err := source.Open(t.Context(), podcasts.Ref(ranged.ID))
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, served.audio, got)
	assert.Equal(t, media.CodecMP3, stream.Codec)

	stream, err = source.OpenAt(t.Context(), podcasts.Ref(ranged.ID), 10*time.Second)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.InDelta(t, 10*time.Second, stream.Start, float64(100*time.Millisecond))

	assert.Equal(t, added+1, served.feeds.Load(), "one fresh fetch found the address")
}

// TestOpenPrivateHides covers the failures of a private feed's episodes: a file the host does
// not have, and a host that is gone. Neither shows the token, which the feed's address and the
// audio's both carry.
func TestOpenPrivateHides(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, _, episodes := subscribedPrivate(t, served)

	_, err := source.Open(t.Context(), podcasts.Ref(episodes["Gone"].ID))
	require.ErrorIs(t, err, ErrRefused)
	assert.NotContains(t, err.Error(), testToken)

	served.server.Close()

	for _, title := range []string{"Ranged", "Gone"} {
		_, err = source.Open(t.Context(), podcasts.Ref(episodes[title].ID))
		require.Error(t, err, title)
		assert.NotContains(t, err.Error(), testToken, title)
		assert.Contains(t, err.Error(), "open episode", title)
	}
}

// TestOpenPrivateNoStore covers a private feed's episode when its library has no secrets store,
// which cannot fetch the feed to find the episode's audio.
func TestOpenPrivateNoStore(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, _, episodes := subscribedPrivate(t, served)

	bare := NewSource(source.db, httpx.NewClient(), podcasts.NewLibrary(source.db, httpx.NewClient()))

	_, err := bare.Open(t.Context(), podcasts.Ref(episodes["Ranged"].ID))
	require.ErrorIs(t, err, podcasts.ErrNoSecrets)
}

// TestRegistryResume covers resuming an episode through the registry, as the controller does:
// the decoder starts at the offset, and the registry knows the source opens items partway.
func TestRegistryResume(t *testing.T) {
	t.Parallel()

	source, _, episodes := subscribed(t, newHost(t))

	registry := sources.NewRegistry()
	registry.Register(sources.PodcastKey, source)

	item := playback.Item{Source: sources.PodcastKey, Ref: podcasts.Ref(episodes["Ranged"].ID), Title: "Ranged"}
	require.True(t, open.New(registry, nil, nil).CanOpenAt(&item))

	dec, start, err := open.New(registry, nil, nil).OpenAt(t.Context(), &item, 12*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.InDelta(t, 12*time.Second, start, float64(time.Millisecond))
}
