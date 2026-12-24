// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

// The parts that YouTube's answers share, as far as gofi reads them. Each field has YouTube's name.
type (
	// item is an entry of a listing. YouTube sends one of its fields, or one that gofi does not read,
	// such as a channel or an advertisement.
	item struct {
		// ItemSectionRenderer is a section with entries of its own.
		ItemSectionRenderer section `json:"itemSectionRenderer"`
		// ContinuationItemRenderer leads to a search's next page.
		ContinuationItemRenderer searchLink `json:"continuationItemRenderer"`
		// ContinuationItemViewModel leads to a playlist's next page.
		ContinuationItemViewModel playlistLink `json:"continuationItemViewModel"`
		// VideoRenderer is a video of a search.
		VideoRenderer videoRenderer `json:"videoRenderer"`
		// LockupViewModel is a video of a playlist, or a playlist of a search.
		LockupViewModel lockup `json:"lockupViewModel"`
	}

	// section is a list of entries.
	section struct {
		// Contents are the entries.
		Contents []item `json:"contents"`
	}

	// sectionList wraps a page's sections.
	sectionList struct {
		// SectionListRenderer has the sections as its entries.
		SectionListRenderer section `json:"sectionListRenderer"`
	}

	// searchLink leads to the next page of a search.
	searchLink struct {
		// ContinuationEndpoint is where the page is.
		ContinuationEndpoint continuation `json:"continuationEndpoint"`
	}

	// playlistLink leads to the next page of a playlist.
	playlistLink struct {
		// ContinuationCommand wraps where the page is.
		ContinuationCommand playlistCommand `json:"continuationCommand"`
	}

	// playlistCommand wraps where the next page of a playlist is.
	playlistCommand struct {
		// InnertubeCommand is where the page is.
		InnertubeCommand continuation `json:"innertubeCommand"`
	}

	// continuation is where the next page of a listing is.
	continuation struct {
		// ContinuationCommand asks for the page.
		ContinuationCommand pageToken `json:"continuationCommand"`
	}

	// pageToken identifies a page.
	pageToken struct {
		// Token is what the request for the page sends.
		Token string `json:"token"`
	}

	// more is an action of a later page, which adds entries to the listing.
	more struct {
		// AppendContinuationItemsAction adds the entries.
		AppendContinuationItemsAction addedItems `json:"appendContinuationItemsAction"`
	}

	// addedItems are the entries a later page adds.
	addedItems struct {
		// ContinuationItems are the entries.
		ContinuationItems []item `json:"continuationItems"`
	}

	// text is a text of the API, which comes whole or in runs.
	text struct {
		// SimpleText is the whole text.
		SimpleText string `json:"simpleText"`
		// Runs are the parts of the text, each with its own style or link.
		Runs []textRun `json:"runs"`
	}

	// textRun is a part of a text.
	textRun struct {
		// Text is the part.
		Text string `json:"text"`
	}

	// images are the sizes of a thumbnail.
	images struct {
		// Thumbnails are the sizes, the largest last.
		Thumbnails []Thumbnail `json:"thumbnails"`
	}
)

// A video as a search and a mix show it.
type (
	// videoRenderer is the video.
	videoRenderer struct {
		// UpcomingEventData says when a premiere or a live video starts, and is left out of any other.
		UpcomingEventData *startEvent `json:"upcomingEventData"`
		// VideoID is the video ID.
		VideoID string `json:"videoId"`
		// Title is the title.
		Title text `json:"title"`
		// ShortBylineText has the channel.
		ShortBylineText text `json:"shortBylineText"`
		// LengthText is the length, such as 4:05, which a live video has none of.
		LengthText text `json:"lengthText"`
		// Thumbnail has the thumbnails.
		Thumbnail images `json:"thumbnail"`
		// Badges are the marks beside the title, such as the one for a members-only video.
		Badges []videoBadge `json:"badges"`
	}

	// startEvent is the start of a premiere or a live video, of which gofi reads nothing.
	startEvent struct{}

	// videoBadge wraps a mark beside a video's title.
	videoBadge struct {
		// MetadataBadgeRenderer is the mark.
		MetadataBadgeRenderer badgeStyle `json:"metadataBadgeRenderer"`
	}

	// badgeStyle is the kind of a mark.
	badgeStyle struct {
		// Style is the kind.
		Style string `json:"style"`
	}
)

// A video or a playlist with its picture and texts, as YouTube's newer pages send both.
type (
	// lockup is the video or the playlist.
	lockup struct {
		// ContentID is the video or playlist ID.
		ContentID string `json:"contentId"`
		// ContentType is the kind of the lockup.
		ContentType string `json:"contentType"`
		// ContentImage is its picture.
		ContentImage lockupPicture `json:"contentImage"`
		// Metadata wraps its texts.
		Metadata lockupMetadata `json:"metadata"`
	}

	// lockupPicture is the thumbnail of a video, or the stack of thumbnails of a playlist.
	lockupPicture struct {
		lockupImage

		// CollectionThumbnailViewModel is a playlist's stack.
		CollectionThumbnailViewModel lockupStack `json:"collectionThumbnailViewModel"`
	}

	// lockupStack is a playlist's stack of thumbnails.
	lockupStack struct {
		// PrimaryThumbnail is the front one.
		PrimaryThumbnail lockupImage `json:"primaryThumbnail"`
	}

	// lockupImage wraps a thumbnail.
	lockupImage struct {
		// ThumbnailViewModel is the thumbnail.
		ThumbnailViewModel lockupThumbnail `json:"thumbnailViewModel"`
	}

	// lockupThumbnail is a thumbnail with what lies over it.
	lockupThumbnail struct {
		// Image has the sizes.
		Image lockupSizes `json:"image"`
		// Overlays lie over the thumbnail.
		Overlays []lockupOverlay `json:"overlays"`
	}

	// lockupSizes are the sizes of a thumbnail.
	lockupSizes struct {
		// Sources are the sizes, the largest last.
		Sources []Thumbnail `json:"sources"`
	}

	// lockupOverlay lies over a thumbnail.
	lockupOverlay struct {
		// ThumbnailBottomOverlayViewModel has a video's badges, such as its length.
		ThumbnailBottomOverlayViewModel videoOverlay `json:"thumbnailBottomOverlayViewModel"`
		// ThumbnailOverlayBadgeViewModel has a playlist's badges, such as its count of videos.
		ThumbnailOverlayBadgeViewModel playlistOverlay `json:"thumbnailOverlayBadgeViewModel"`
	}

	// videoOverlay has the badges over a video's thumbnail.
	videoOverlay struct {
		// Badges are the badges.
		Badges []lockupBadge `json:"badges"`
	}

	// playlistOverlay has the badges over a playlist's thumbnail.
	playlistOverlay struct {
		// ThumbnailBadges are the badges.
		ThumbnailBadges []lockupBadge `json:"thumbnailBadges"`
	}

	// lockupBadge wraps a badge over a thumbnail.
	lockupBadge struct {
		// ThumbnailBadgeViewModel has the badge's text, such as 6:20, LIVE, or 12 videos.
		ThumbnailBadgeViewModel textRun `json:"thumbnailBadgeViewModel"`
	}

	// lockupMetadata wraps the texts of a lockup.
	lockupMetadata struct {
		// LockupMetadataViewModel has the texts.
		LockupMetadataViewModel lockupTexts `json:"lockupMetadataViewModel"`
	}

	// lockupTexts are the texts of a lockup.
	lockupTexts struct {
		// Title is the title.
		Title content `json:"title"`
		// Metadata wraps the rows below the title.
		Metadata lockupDetails `json:"metadata"`
	}

	// lockupDetails wraps the rows below a title.
	lockupDetails struct {
		// ContentMetadataViewModel has the rows.
		ContentMetadataViewModel lockupRows `json:"contentMetadataViewModel"`
	}

	// lockupRows are the rows below a title.
	lockupRows struct {
		// MetadataRows are the rows, the channel's first.
		MetadataRows []lockupRow `json:"metadataRows"`
	}

	// lockupRow is a row below a title.
	lockupRow struct {
		// MetadataParts are the parts of the row, such as the channel.
		MetadataParts []rowPart `json:"metadataParts"`
		// Badges are the marks of the row, such as the one for a members-only video.
		Badges []rowBadge `json:"badges"`
	}

	// rowPart is a part of a row.
	rowPart struct {
		// Text is the part.
		Text content `json:"text"`
	}

	// rowBadge wraps a mark of a row.
	rowBadge struct {
		// BadgeViewModel is the mark.
		BadgeViewModel rowBadgeStyle `json:"badgeViewModel"`
	}

	// rowBadgeStyle is the kind of a mark of a row.
	rowBadgeStyle struct {
		// BadgeStyle is the kind.
		BadgeStyle string `json:"badgeStyle"`
	}

	// content is a text of a lockup.
	content struct {
		// Content is the text.
		Content string `json:"content"`
	}
)
