// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

// A page of a search.
type (
	// searchAnswer is the page.
	searchAnswer struct {
		// EstimatedResults is about how many results the search has, such as 2115321.
		EstimatedResults string `json:"estimatedResults"`
		// Contents wraps the first page.
		Contents searchColumns `json:"contents"`
		// OnResponseReceivedCommands add a later page's sections.
		OnResponseReceivedCommands []more `json:"onResponseReceivedCommands"`
	}

	// searchColumns wraps the columns of the page.
	searchColumns struct {
		// TwoColumnSearchResultsRenderer has the results.
		TwoColumnSearchResultsRenderer searchResults `json:"twoColumnSearchResultsRenderer"`
	}

	// searchResults wraps the column with the results.
	searchResults struct {
		// PrimaryContents is the column. After its sections comes the link to the next page.
		PrimaryContents sectionList `json:"primaryContents"`
	}
)

// A page of a playlist, or the page of a YouTube Music album.
type (
	// browseAnswer is the page.
	browseAnswer struct {
		// Contents wraps the first page.
		Contents browseColumns `json:"contents"`
		// OnResponseReceivedActions add a later page's entries.
		OnResponseReceivedActions []more `json:"onResponseReceivedActions"`
		// Alerts are the alerts above the page, or in place of it.
		Alerts []pageAlert `json:"alerts"`
		// Microformat wraps the page's description for other sites.
		Microformat microformat `json:"microformat"`
	}

	// pageAlert wraps an alert.
	pageAlert struct {
		// AlertRenderer is the alert.
		AlertRenderer alertText `json:"alertRenderer"`
	}

	// alertText is an alert, which YouTube shows the viewer.
	alertText struct {
		// Type is ERROR for an alert in place of the page.
		Type string `json:"type"`
		// Text is what it says, such as that the playlist does not exist.
		Text text `json:"text"`
	}

	// browseColumns wraps the columns of the page.
	browseColumns struct {
		// TwoColumnBrowseResultsRenderer has the page's tabs.
		TwoColumnBrowseResultsRenderer browseTabs `json:"twoColumnBrowseResultsRenderer"`
	}

	// browseTabs are the tabs of the page.
	browseTabs struct {
		// Tabs are the tabs, of which a playlist has one.
		Tabs []browseTab `json:"tabs"`
	}

	// browseTab wraps a tab.
	browseTab struct {
		// TabRenderer is the tab.
		TabRenderer tabContent `json:"tabRenderer"`
	}

	// tabContent wraps what a tab shows.
	tabContent struct {
		// Content has the sections. The videos are in the first one, and what follows it leads to
		// playlists YouTube recommends.
		Content sectionList `json:"content"`
	}

	// microformat wraps a page's description for other sites.
	microformat struct {
		// MicroformatDataRenderer is the description.
		MicroformatDataRenderer pageDescription `json:"microformatDataRenderer"`
	}

	// pageDescription is a page's description for other sites.
	pageDescription struct {
		// URLCanonical is the page's address, which for an album is its playlist's.
		URLCanonical string `json:"urlCanonical"`
		// Thumbnail has the playlist's thumbnails.
		Thumbnail images `json:"thumbnail"`
		// Noindex reports whether search engines leave the page out.
		Noindex bool `json:"noindex"`
	}
)

// What plays beside a video of a mix.
type (
	// mixAnswer is the page.
	mixAnswer struct {
		// Contents wraps the page's columns.
		Contents mixColumns `json:"contents"`
	}

	// mixColumns wraps the columns of the page.
	mixColumns struct {
		// TwoColumnWatchNextResults has the page's parts.
		TwoColumnWatchNextResults mixParts `json:"twoColumnWatchNextResults"`
	}

	// mixParts are the parts of the page.
	mixParts struct {
		// Playlist wraps the mix.
		Playlist mixPanel `json:"playlist"`
	}

	// mixPanel wraps the mix.
	mixPanel struct {
		// Playlist is the mix.
		Playlist mixVideos `json:"playlist"`
	}

	// mixVideos are the videos of a mix around the one that plays.
	mixVideos struct {
		// Contents are the videos.
		Contents []mixVideo `json:"contents"`
	}

	// mixVideo wraps a video of a mix.
	mixVideo struct {
		// PlaylistPanelVideoRenderer is the video.
		PlaylistPanelVideoRenderer videoRenderer `json:"playlistPanelVideoRenderer"`
	}
)

// A video as one of YouTube's apps plays it.
type (
	// playerAnswer is the video.
	playerAnswer struct {
		// PlayabilityStatus says whether the app plays the video.
		PlayabilityStatus playability `json:"playabilityStatus"`
		// StreamingData has the video's formats.
		StreamingData streams `json:"streamingData"`
		// VideoDetails describes the video.
		VideoDetails videoDetails `json:"videoDetails"`
	}

	// playability says whether an app plays a video.
	playability struct {
		// Status is OK for a video that plays.
		Status string `json:"status"`
		// Reason is why a video does not play, in YouTube's words.
		Reason string `json:"reason"`
	}

	// streams are a video's formats.
	streams struct {
		// AdaptiveFormats are the formats with audio or video alone.
		AdaptiveFormats []adaptiveFormat `json:"adaptiveFormats"`
	}

	// adaptiveFormat is a format with audio or video alone.
	adaptiveFormat struct {
		// AudioTrack is the language of the audio, for a video with several.
		AudioTrack audioTrack `json:"audioTrack"`
		// URL is the signed address, or "" for a format the app gets in another way.
		URL string `json:"url"`
		// MimeType is the container and the codec.
		MimeType string `json:"mimeType"`
		// ContentLength is the file's size in bytes.
		ContentLength int64 `json:"contentLength,string"`
		// ApproxDurationMs is the length in milliseconds.
		ApproxDurationMs int64 `json:"approxDurationMs,string"`
		// Itag is the format's ID.
		Itag int `json:"itag"`
		// AverageBitrate is the bits per second.
		AverageBitrate int `json:"averageBitrate"`
		// AudioChannels is how many channels the audio has, or 0 for a format with video.
		AudioChannels int `json:"audioChannels"`
		// IsDRC reports whether YouTube compressed the loudness.
		IsDRC bool `json:"isDrc"`
	}

	// audioTrack is the language of a format's audio.
	audioTrack struct {
		// DisplayName is the language's name, such as English original.
		DisplayName string `json:"displayName"`
		// ID is the track's ID, or "" for a video with one track.
		ID string `json:"id"`
	}

	// videoDetails describes a video.
	videoDetails struct {
		// VideoID is the video ID.
		VideoID string `json:"videoId"`
		// Title is the title as posted.
		Title string `json:"title"`
		// Author is the channel that posted it.
		Author string `json:"author"`
		// ShortDescription is its description.
		ShortDescription string `json:"shortDescription"`
		// Thumbnail has its thumbnails.
		Thumbnail images `json:"thumbnail"`
		// LengthSeconds is its length in seconds, or 0 for a live video.
		LengthSeconds int64 `json:"lengthSeconds,string"`
		// IsLive reports whether it is live now.
		IsLive bool `json:"isLive"`
	}
)

// The part of an answer with the viewer's ID.
type (
	// visitorAnswer is the answer.
	visitorAnswer struct {
		// ResponseContext describes the answer.
		ResponseContext responseContext `json:"responseContext"`
	}

	// responseContext describes an answer.
	responseContext struct {
		// VisitorData is the viewer's ID.
		VisitorData string `json:"visitorData"`
	}
)
