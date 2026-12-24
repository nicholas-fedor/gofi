// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/format"
)

// What a lockup is, and the badges gofi reads.
const (
	// lockupVideo is the type of a video.
	lockupVideo = "LOCKUP_CONTENT_TYPE_VIDEO"
	// lockupPlaylist is the type of a playlist.
	lockupPlaylist = "LOCKUP_CONTENT_TYPE_PLAYLIST"
	// lockupMembers is the badge of a video for the channel's members.
	lockupMembers = "BADGE_MEMBERS_ONLY"
	// lockupUpcoming is what the badge of a video that has not started says, in any case.
	lockupUpcoming = "upcoming"
)

// badges returns what the badges over the thumbnail say.
//
// Returns:
//   - []string: the texts, in order.
func (i *lockupImage) badges() []string {
	var found []string

	for at := range i.ThumbnailViewModel.Overlays {
		over := &i.ThumbnailViewModel.Overlays[at]

		for _, badge := range slices.Concat(
			over.ThumbnailBottomOverlayViewModel.Badges, over.ThumbnailOverlayBadgeViewModel.ThumbnailBadges,
		) {
			found = append(found, badge.ThumbnailBadgeViewModel.Text)
		}
	}

	return found
}

// locked reports whether the video plays for the channel's members alone.
//
// Returns:
//   - bool: whether a row has the badge of such a video.
func (l *lockup) locked() bool {
	for _, row := range l.Metadata.LockupMetadataViewModel.Metadata.ContentMetadataViewModel.MetadataRows {
		for i := range row.Badges {
			if row.Badges[i].BadgeViewModel.BadgeStyle == lockupMembers {
				return true
			}
		}
	}

	return false
}

// owner returns the channel in the first row.
//
// Returns:
//   - string: the channel's name, or "" for a lockup without rows.
func (l *lockup) owner() string {
	rows := l.Metadata.LockupMetadataViewModel.Metadata.ContentMetadataViewModel.MetadataRows
	if len(rows) == 0 || len(rows[0].MetadataParts) == 0 {
		return ""
	}

	return rows[0].MetadataParts[0].Text.Content
}

// playlist returns the playlist a lockup shows.
//
// Returns:
//   - Playlist: the playlist.
//   - bool: whether the lockup is a playlist with an ID and a title.
func (l *lockup) playlist() (Playlist, bool) {
	front := &l.ContentImage.CollectionThumbnailViewModel.PrimaryThumbnail

	found := Playlist{
		ID: l.ContentID, Title: l.Metadata.LockupMetadataViewModel.Title.Content, Owner: l.owner(),
		Thumbnails: front.ThumbnailViewModel.Image.Sources, Count: 0,
	}

	for _, badge := range front.badges() {
		found.Count = max(found.Count, count(badge))
	}

	return found, l.ContentType == lockupPlaylist && found.ID != "" && found.Title != ""
}

// video returns the video a lockup shows.
//
// Returns:
//   - Video: the video.
//   - bool: whether the lockup is a video with an ID and a title.
func (l *lockup) video() (Video, bool) {
	var (
		length   time.Duration
		upcoming bool
	)

	for _, badge := range l.ContentImage.badges() {
		if clock, ok := format.ParseClock(badge); ok {
			length = clock
		}

		upcoming = upcoming || strings.EqualFold(badge, lockupUpcoming)
	}

	found := Video{
		ID: l.ContentID, Title: l.Metadata.LockupMetadataViewModel.Title.Content, Channel: l.owner(),
		Thumbnails: l.ContentImage.ThumbnailViewModel.Image.Sources, Duration: length, Upcoming: upcoming,
		Locked: l.locked(),
	}

	return found, l.ContentType == lockupVideo && found.ID != "" && found.Title != ""
}
