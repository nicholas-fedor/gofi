// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
)

// places are where a private feed's audio and cover art are, as a fetch of the feed gave them.
// They stay in memory and never reach the database.
type places struct {
	// audio maps each episode's GUID, as its row keeps it, to the address of its audio.
	audio map[string]string
	// image is the address of the cover art, or "".
	image string
}

// memory keeps the places of the private feeds the library fetched, by podcast. It keeps them
// for as long as the library lives.
type memory struct {
	// byPodcast holds the places by podcast ID.
	byPodcast map[int64]*places
	// mu guards byPodcast.
	mu sync.Mutex
}

// ErrNotInFeed is returned for an episode of a private feed that the feed does not list anymore,
// so the address of its audio is not known.
var ErrNotInFeed = errors.New("the feed no longer lists the episode")

// Enclosure returns the address of an episode's audio. A public feed's episode keeps it in the
// database. A private feed's keeps none, so it is found by the episode's GUID. Enclosure looks
// among what the library's last fetch of the feed gave, which a refresh, an add or this call
// made. Without that, it looks in a fresh fetch of the whole feed. The address stays in memory
// for as long as the library lives, so a seek or a resume of the episode fetches nothing more.
//
// Parameters:
//   - ctx: bounds the lookups and the fetch.
//   - episode: the episode.
//
// Returns:
//   - string: the address.
//   - error: [ErrNotInFeed], [private.ErrNoSecrets], [ErrNoPodcast], or the fetch failure, which does
//     not show the feed's token.
func (l *Library) Enclosure(ctx context.Context, episode *Episode) (string, error) {
	if episode.EnclosureURL != "" {
		return episode.EnclosureURL, nil
	}

	address, ok := l.places.audioOf(episode.PodcastID, episode.GUID)
	if ok {
		return address, nil
	}

	podcast, err := Get(ctx, l.db, episode.PodcastID)
	if err != nil {
		return "", err
	}

	err = l.fetchPlaces(ctx, &podcast)
	if err != nil {
		return "", err
	}

	address, ok = l.places.audioOf(episode.PodcastID, episode.GUID)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrNotInFeed, episode.Title)
	}

	return address, nil
}

// Image returns the address of a podcast's cover art. A public feed's is in the database. A
// private feed's is not, so it comes from the library's last fetch of the feed, or else from a
// fresh one. It stays in memory as [Library.Enclosure] keeps the episodes'.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - podcast: the podcast.
//
// Returns:
//   - string: the address, or "" when the feed gives no cover art.
//   - error: [private.ErrNoSecrets], or the fetch failure, which does not show the feed's token.
func (l *Library) Image(ctx context.Context, podcast *Podcast) (string, error) {
	if !podcast.Private {
		return podcast.ImageURL, nil
	}

	image, ok := l.places.imageOf(podcast.ID)
	if ok {
		return image, nil
	}

	err := l.fetchPlaces(ctx, podcast)
	if err != nil {
		return "", err
	}

	image, _ = l.places.imageOf(podcast.ID)

	return image, nil
}

// fetchPlaces fetches a private podcast's whole feed, without asking whether it changed, and
// keeps where its audio and cover art are.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - podcast: the podcast.
//
// Returns:
//   - error: [private.ErrNoSecrets], or the fetch failure.
func (l *Library) fetchPlaces(ctx context.Context, podcast *Podcast) error {
	src, err := l.sourceOf(ctx, podcast)
	if err != nil {
		return err
	}

	got, err := feed.Fetch(ctx, src.client, src.address, feed.Validators{ETag: "", LastModified: ""}, src.redact)
	if err != nil {
		return err //nolint:wrapcheck // The feed package says what failed.
	}

	_, found := strip(got.Feed)
	l.places.remember(podcast.ID, found)

	return nil
}

// strip returns what a private feed's rows keep of it, and where its audio and cover art are,
// which stay in memory. The rows keep the feed without the cover art's address and without its
// episodes' audio addresses. Each episode keeps a sealed GUID, which is a hash for a GUID that is
// an address.
//
// Parameters:
//   - got: the feed, as it was fetched.
//
// Returns:
//   - *feed.Feed: what the rows keep.
//   - *places: the addresses, by the GUIDs the rows keep.
func strip(got *feed.Feed) (*feed.Feed, *places) {
	kept := &feed.Feed{Title: got.Title, Author: got.Author, Image: "", Items: make([]feed.Item, 0, len(got.Items))}
	found := &places{audio: make(map[string]string, len(got.Items)), image: got.Image}

	for _, episode := range got.Items {
		episode.GUID = private.SealGUID(episode.GUID)
		found.audio[episode.GUID] = episode.EnclosureURL
		episode.EnclosureURL = ""

		kept.Items = append(kept.Items, episode)
	}

	return kept, found
}

// newMemory returns an empty memory of places.
//
// Returns:
//   - *memory: the memory.
func newMemory() *memory {
	return &memory{byPodcast: map[int64]*places{}, mu: sync.Mutex{}}
}

// audioOf returns the address of an episode's audio, when a fetch of its feed gave it.
//
// Parameters:
//   - podcastID: the podcast's ID.
//   - guid: the episode's GUID, as its row keeps it.
//
// Returns:
//   - string: the address.
//   - bool: whether it is known.
func (m *memory) audioOf(podcastID int64, guid string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	found, ok := m.byPodcast[podcastID]
	if !ok {
		return "", false
	}

	address, ok := found.audio[guid]

	return address, ok
}

// forget drops the places of a podcast, once it is removed.
//
// Parameters:
//   - podcastID: the podcast's ID.
func (m *memory) forget(podcastID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.byPodcast, podcastID)
}

// imageOf returns the address of a podcast's cover art, when a fetch of its feed was made.
//
// Parameters:
//   - podcastID: the podcast's ID.
//
// Returns:
//   - string: the address, or "" when the feed gives none.
//   - bool: whether the feed was fetched.
func (m *memory) imageOf(podcastID int64) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	found, ok := m.byPodcast[podcastID]
	if !ok {
		return "", false
	}

	return found.image, true
}

// remember keeps the places a fetch of a private feed gave, in place of any earlier ones.
//
// Parameters:
//   - podcastID: the podcast's ID.
//   - found: the places.
func (m *memory) remember(podcastID int64, found *places) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.byPodcast[podcastID] = found
}
