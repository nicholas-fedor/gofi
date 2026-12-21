// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

// The YouTube Data API's answers, as far as gofi reads them.
type (
	// image is one of the images the API names for a playlist or a video.
	image struct {
		// URL is the image.
		URL string `json:"url"`
		// Width is the thumbnail's width in pixels.
		Width int `json:"width"`
		// Height is the thumbnail's height in pixels.
		Height int `json:"height"`
	}

	// thumbnailSet is the images the API names, by size, such as default or high.
	thumbnailSet map[string]image

	// channelSnippet holds a channel's name.
	channelSnippet struct {
		// Title is the channel's name.
		Title string `json:"title"`
	}

	// relatedPlaylists names a channel's own playlists.
	relatedPlaylists struct {
		// Likes is the playlist of the videos the account liked.
		Likes string `json:"likes"`
	}

	// channelDetails holds a channel's own playlists.
	channelDetails struct {
		// RelatedPlaylists names them.
		RelatedPlaylists relatedPlaylists `json:"relatedPlaylists"`
	}

	// channelItem is one channel of the account.
	channelItem struct {
		// Snippet holds its name.
		Snippet channelSnippet `json:"snippet"`
		// ContentDetails contains the channel's own playlists.
		ContentDetails channelDetails `json:"contentDetails"`
	}

	// channelList is the answer of channels.list.
	channelList struct {
		// Items are the account's channels.
		Items []channelItem `json:"items"`
	}

	// playlistSnippet holds a playlist's name, owner, and images.
	playlistSnippet struct {
		// Thumbnails are its images.
		Thumbnails thumbnailSet `json:"thumbnails"`
		// Title is its name.
		Title string `json:"title"`
		// ChannelTitle is the channel that made it.
		ChannelTitle string `json:"channelTitle"`
	}

	// playlistDetails holds a playlist's size.
	playlistDetails struct {
		// ItemCount is how many videos it holds.
		ItemCount int `json:"itemCount"`
	}

	// playlistItem is one playlist.
	playlistItem struct {
		// Snippet holds its name, owner, and images.
		Snippet playlistSnippet `json:"snippet"`
		// ID is the playlist ID.
		ID string `json:"id"`
		// ContentDetails holds its size.
		ContentDetails playlistDetails `json:"contentDetails"`
	}

	// playlistList is the answer of playlists.list.
	playlistList struct {
		// NextPageToken is the token of the next page, or "".
		NextPageToken string `json:"nextPageToken"`
		// Items are the playlists.
		Items []playlistItem `json:"items"`
	}

	// itemSnippet holds a playlist video's title, channel, and images.
	itemSnippet struct {
		// Thumbnails are its images.
		Thumbnails thumbnailSet `json:"thumbnails"`
		// Title is the video's title.
		Title string `json:"title"`
		// VideoOwnerChannelTitle is the channel that posted the video.
		VideoOwnerChannelTitle string `json:"videoOwnerChannelTitle"`
	}

	// itemDetails holds a playlist video's ID.
	itemDetails struct {
		// VideoID is the video ID.
		VideoID string `json:"videoId"`
	}

	// itemEntry is one video of a playlist.
	itemEntry struct {
		// Snippet holds its title, channel, and images.
		Snippet itemSnippet `json:"snippet"`
		// ContentDetails holds its ID.
		ContentDetails itemDetails `json:"contentDetails"`
	}

	// itemList is the answer of playlistItems.list.
	itemList struct {
		// NextPageToken is the token of the next page, or "".
		NextPageToken string `json:"nextPageToken"`
		// Items are the videos.
		Items []itemEntry `json:"items"`
	}

	// videoDetails holds a video's length.
	videoDetails struct {
		// Duration is the length, such as PT4M13S.
		Duration string `json:"duration"`
	}

	// videoEntry is one video.
	videoEntry struct {
		// ID is the video ID.
		ID string `json:"id"`
		// ContentDetails holds its length.
		ContentDetails videoDetails `json:"contentDetails"`
	}

	// videoList is the answer of videos.list.
	videoList struct {
		// Items are the videos.
		Items []videoEntry `json:"items"`
	}

	// apiReason is one reason of a failure.
	apiReason struct {
		// Reason is the reason, such as quotaExceeded.
		Reason string `json:"reason"`
	}

	// apiFailure is a failure the API answered with.
	apiFailure struct {
		// Message describes it.
		Message string `json:"message"`
		// Errors give its reasons, such as quotaExceeded.
		Errors []apiReason `json:"errors"`
		// Details give more reasons, such as SERVICE_DISABLED.
		Details []apiReason `json:"details"`
	}

	// apiBody is an error answer of the API.
	apiBody struct {
		// Error is the failure.
		Error apiFailure `json:"error"`
	}
)
