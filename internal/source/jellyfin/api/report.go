// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// playState is the body of a progress or stop report. PositionTicks is always sent, because a stop
// report without it makes Jellyfin count a play.
type playState struct {
	//nolint:tagliatelle // The Jellyfin wire format names it so.
	ItemID string `json:"ItemId"`
	//nolint:tagliatelle // The Jellyfin wire format names it so.
	PlayMethod string `json:"PlayMethod"`
	//nolint:tagliatelle // The Jellyfin wire format names it so.
	PositionTicks int64 `json:"PositionTicks"`
	//nolint:tagliatelle // The Jellyfin wire format names it so.
	IsPaused bool `json:"IsPaused"`
	//nolint:tagliatelle // The Jellyfin wire format names it so.
	CanSeek bool `json:"CanSeek"`
}

// UserData is what the server keeps of one user's plays of an item.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type UserData struct {
	// LastPlayedDate is when the user last played the item in ISO 8601, or "" when the server keeps
	// none.
	LastPlayedDate string `json:"LastPlayedDate"`
	// PlayCount is how many times the user played the item.
	PlayCount int `json:"PlayCount"`
}

// Play reporting.
const (
	// playMethod says gofi streams the files the server sends without asking it to remux them.
	playMethod = "DirectStream"
	// tick is the length of one Jellyfin position tick.
	tick = 100 * time.Nanosecond
)

// ReportProgress tells the server where the item with itemID is playing. The server then shows it
// as playing now on its dashboard, and leaves the item's play count alone. A start report would
// count as a play in Jellyfin at once.
//
// Parameters:
//   - ctx: bounds the request.
//   - itemID: the item ID.
//   - position: how far the item has played.
//
// Returns:
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) ReportProgress(ctx context.Context, itemID string, position time.Duration) error {
	return c.report(ctx, "/Sessions/Playing/Progress", itemID, position)
}

// ReportStopped tells the server that the item with itemID stopped playing at position, which
// clears it from the server's dashboard. The position is always sent, so Jellyfin counts no play
// for the stop.
//
// Parameters:
//   - ctx: bounds the request.
//   - itemID: the item ID.
//   - position: where the item stopped.
//
// Returns:
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) ReportStopped(ctx context.Context, itemID string, position time.Duration) error {
	return c.report(ctx, "/Sessions/Playing/Stopped", itemID, position)
}

// MarkPlayed counts one play of an item for the user, with the time the play started. Jellyfin adds
// one to the item's play count only when the request includes the time.
//
// Parameters:
//   - ctx: bounds the request.
//   - userID: the user who played the item.
//   - itemID: the item ID.
//   - at: when the play started.
//
// Returns:
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) MarkPlayed(ctx context.Context, userID, itemID string, at time.Time) error {
	query := url.Values{paramUser: {userID}, "datePlayed": {at.UTC().Format(time.RFC3339)}}

	resp, err := c.do(ctx, http.MethodPost, "/UserPlayedItems/"+url.PathEscape(itemID), query, nil)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}

// UserData returns what the server keeps of the user's plays of the item with itemID.
//
// Parameters:
//   - ctx: bounds the request.
//   - userID: the user.
//   - itemID: the item ID.
//
// Returns:
//   - UserData: the user's play count and last play of the item.
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) UserData(ctx context.Context, userID, itemID string) (UserData, error) {
	var data UserData

	err := c.getJSON(ctx, "/UserItems/"+url.PathEscape(itemID)+"/UserData", url.Values{paramUser: {userID}}, &data)
	if err != nil {
		return UserData{}, err
	}

	return data, nil
}

// LastPlayed returns when the user last played the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server keeps none or sends a date that is
//     not RFC 3339.
func (d UserData) LastPlayed() time.Time {
	played, err := time.Parse(time.RFC3339Nano, d.LastPlayedDate)
	if err != nil {
		return time.Time{}
	}

	return played
}

// report sends a progress or stop report.
//
// Parameters:
//   - ctx: bounds the request.
//   - path: the report's API path.
//   - itemID: the item ID.
//   - position: how far the item has played.
//
// Returns:
//   - error: the request failure.
func (c *Client) report(ctx context.Context, path, itemID string, position time.Duration) error {
	body := playState{
		ItemID: itemID, PlayMethod: playMethod, PositionTicks: int64(position / tick), IsPaused: false,
		CanSeek: true,
	}

	resp, err := c.do(ctx, http.MethodPost, path, nil, body)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}
