// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// places are where a private feed's episodes' audio is, as a fetch of the feed gave it.
//
// They stay in memory and never reach the database.
type places struct {
	// audio maps each episode's GUID, as its row keeps it, to the address of its audio.
	audio map[string]string
}

// memory keeps the places found in the library's fetches of private feeds, by podcast. It keeps
// them for as long as the library exists.
type memory struct {
	// byPodcast holds the places by podcast ID.
	byPodcast map[int64]*places
	// mu guards byPodcast.
	mu sync.Mutex
}

// ErrNotInFeed is returned for a private feed's episode that the feed does not list anymore. The
// address of its audio is then not known.
var ErrNotInFeed = errors.New("the feed no longer lists the episode")

// ErrBadRef is returned for a queue item's ref that is no episode's ID.
var ErrBadRef = errors.New("not an episode reference")

// The library tells the playback controller where episodes resume.
var _ queue.Resumer = (*Library)(nil)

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

// ResumeAt returns where an episode resumes: where the user stopped it, as the progress follower
// recorded it. These start from their start:
//   - a finished episode.
//   - an episode never started.
//   - every item that is no episode.
//   - an episode whose progress cannot be read.
//
// The controller asks on the goroutine that opens the item. The episode then resumes there in
// each way it can start: from a command, from the queue, or by playing on into it.
//
// Parameters:
//   - ctx: bounds the query.
//   - item: the queue item.
//
// Returns:
//   - [time.Duration]: where the episode resumes.
//   - bool: whether it resumes partway through.
func (l *Library) ResumeAt(ctx context.Context, item *queue.Item) (time.Duration, bool) {
	if item.Source != source.PodcastKey {
		return 0, false
	}

	id, err := ParseRef(item.Ref)
	if err != nil {
		return 0, false
	}

	episode, err := EpisodeByID(ctx, l.db, id)
	if err != nil || episode.Finished || episode.Position <= 0 {
		return 0, false
	}

	return episode.Position, true
}

// fetchPlaces fetches a private podcast's whole feed, without asking whether it changed, and
// keeps where its audio is.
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

// strip returns what a private feed's rows keep of it, and where its audio is, which stays in
// memory.
//
// The rows keep the feed without the cover art's address and without its episodes' audio addresses.
// Each episode keeps a sealed GUID, which is a hash for a GUID that is an address.
//
// Parameters:
//   - got: the feed, as it was fetched.
//
// Returns:
//   - *feed.Feed: what the rows keep.
//   - *places: the addresses, by the GUIDs the rows keep.
func strip(got *feed.Feed) (*feed.Feed, *places) {
	kept := &feed.Feed{Title: got.Title, Author: got.Author, Image: "", Items: make([]feed.Item, 0, len(got.Items))}
	found := &places{audio: make(map[string]string, len(got.Items))}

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

// episodeItem returns the queue item that plays an episode. Its ref is the episode's ID, which
// has no address in it. Its album is the podcast, and its artist is the podcast's author.
//
// Parameters:
//   - podcast: the episode's podcast.
//   - episode: the episode.
//
// Returns:
//   - queue.Item: the item.
func episodeItem(podcast *Podcast, episode *Episode) queue.Item {
	codec := audio.CodecForMIME(episode.EnclosureType).String()

	year := 0
	if !episode.Published.IsZero() {
		year = episode.Published.Year()
	}

	return queue.Item{
		Source: source.PodcastKey, Ref: idRef(episode.ID), Title: episode.Title, Artist: podcast.Author, ArtistRef: "",
		Album: podcast.Title, AlbumRef: idRef(podcast.ID), Genre: "", From: catalog.Origin{Source: "", Ref: ""},
		Format: audio.Format{Codec: codec, BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: audio.Gain{}, Year: year,
		Disc: 0, Number: 0, TrackCount: 0, Duration: episode.Duration,
	}
}

// ParseRef reads the ID in an episode's or a podcast's ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - int64: the ID.
//   - error: [ErrBadRef].
func ParseRef(ref string) (int64, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	return id, nil
}

// idRef returns the ref of an episode or a podcast: its ID in decimal.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - string: the ref.
func idRef(id int64) string {
	return strconv.FormatInt(id, 10)
}
