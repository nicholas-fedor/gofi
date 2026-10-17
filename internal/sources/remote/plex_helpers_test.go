// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// The paths of the Plex calls the tests count.
const (
	// plexSections lists the music libraries.
	plexSections = "/library/sections/all"
	// plexFirst lists the albums of the first music library.
	plexFirst = "/library/sections/3/all"
	// plexSecond lists the albums of the second music library.
	plexSecond = "/library/sections/4/all"
	// plexKey is the source key of the Plex server the browse tests connect to.
	plexKey = "plex:2"
)

// The formats and gain data of the fake Plex's tracks, which are all 16-bit FLAC at 44.1 kHz and
// 1,011 kbps.
var (
	// plexListed is a track's format as listings give it: the codec and the bitrate, without the
	// streams that carry the bit depth and sample rate.
	plexListed = playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 1011}
	// plexStreamed is a track's format as the track's own metadata gives it, with its streams.
	plexStreamed = playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	// plexAnalyzed is the gain data of an album's first track as the loudness analysis on its
	// streams gives it, which the fake sends as text.
	plexAnalyzed = playback.Gain{
		TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
	// plexAnalyzedSecond is the gain data of an album's second track, whose track gain the fake
	// sets 1 dB lower than the first's, so each track's details are its own.
	plexAnalyzedSecond = playback.Gain{
		TrackGain: -8.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
)

// plexBrowser starts a fake Plex whose two music libraries hold sizes albums and connects to
// it, through a client that counts requests.
//
// Parameters:
//   - t: the test.
//   - sizes: the album count of each music library.
//
// Returns:
//   - *plexServer: the connected server, keyed [plexKey].
//   - *counter: the requests sent.
func plexBrowser(t *testing.T, sizes [2]int) (*plexServer, *counter) {
	t.Helper()

	fake := plextest.New(t, 0, sizes)
	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: fake.URL(), Server: accounts.KindPlex, ID: 2,
		Extra: map[string]string{ExtraPlexClient: "client-1", ExtraPlexMachine: plextest.Machine, ExtraPlexTV: fake.URL()},
	}
	fields := map[string]secrets.Secret{
		FieldPlexToken: secrets.New(fake.ServerToken()), FieldPlexAccount: secrets.New("account-token-1"),
	}

	server, err := newPlexServer(&acct, fields, secretstest.NewMemory(), client)
	require.NoError(t, err)

	return server, count
}

// pageAt reads the start and size of each counted listing of path.
//
// Parameters:
//   - t: the test.
//   - count: the counted requests.
//   - path: the listing's path.
//
// Returns:
//   - [][2]string: the start and size of each listing, in order.
func pageAt(t *testing.T, count *counter, path string) [][2]string {
	t.Helper()

	pages := make([][2]string, 0, count.calls(path))

	for _, sent := range count.sent(path) {
		query, err := url.ParseQuery(sent)
		require.NoError(t, err)

		pages = append(pages, [2]string{query.Get("X-Plex-Container-Start"), query.Get("X-Plex-Container-Size")})
	}

	return pages
}
