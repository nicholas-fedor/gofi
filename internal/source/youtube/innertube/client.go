// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// Client sends requests to YouTube's internal API. It is safe for concurrent use.
type Client struct {
	// http sends the requests, to the API's address alone.
	http *http.Client
	// base is the address of YouTube, or of a server with its paths.
	base string
	// visitor is the ID YouTube gave this client as an anonymous viewer, or "" before the first
	// request that needs it.
	visitor string
	// mu guards visitor.
	mu sync.Mutex
}

// app is one of YouTube's own pages or apps, which each request names as its sender. YouTube answers
// each of them differently.
//
//nolint:tagliatelle // The names are YouTube's.
type app struct {
	// Name is the app's name in the API.
	Name string `json:"clientName"`
	// Version is the app's version.
	Version string `json:"clientVersion"`
	// Language is the language of the texts in the answers. The lengths and the counts are read as
	// English writes them.
	Language string `json:"hl"`
	// DeviceMake is the maker of the device the app runs on, or "" for a page.
	DeviceMake string `json:"deviceMake,omitempty"`
	// DeviceModel is the model of the device, or "" for a page.
	DeviceModel string `json:"deviceModel,omitempty"`
	// OSName is the device's system, or "" for a page.
	OSName string `json:"osName,omitempty"`
	// OSVersion is the version of the system, or "" for a page.
	OSVersion string `json:"osVersion,omitempty"`
	// Visitor is the ID YouTube gave the viewer, or "" for an app that needs none.
	Visitor string `json:"visitorData,omitempty"`
	// id is the app's number, which goes in a header.
	id string
	// agent is the app's User-Agent header.
	agent string
	// identified reports whether YouTube answers the app only with a visitor ID.
	identified bool
}

// request is the body of a request. Each endpoint reads the fields it needs.
type request struct {
	// Query is the words of a search.
	Query string `json:"query,omitempty"`
	// Params is an encoded filter, such as a search's for videos alone.
	Params string `json:"params,omitempty"`
	// BrowseID is the page to read, such as a playlist's.
	BrowseID string `json:"browseId,omitempty"`
	// Continuation asks for the next page of a listing.
	Continuation string `json:"continuation,omitempty"`
	// VideoID is the video.
	VideoID string `json:"videoId,omitempty"`
	// PlaylistID is the mix a video plays from.
	PlaylistID string `json:"playlistId,omitempty"`
	// Context names the sender.
	Context requestContext `json:"context"`
	// ContentCheckOK accepts YouTube's warning about a video's content.
	ContentCheckOK bool `json:"contentCheckOk,omitempty"`
	// RacyCheckOK accepts YouTube's warning about a video's audience.
	RacyCheckOK bool `json:"racyCheckOk,omitempty"`
}

// requestContext names the sender of a request.
type requestContext struct {
	// Client is the app.
	Client app `json:"client"`
}

// How the API is reached.
const (
	// apiPath is the path of the API's endpoints.
	apiPath = "/youtubei/v1/"
	// answerLimit bounds one request. An answer takes under a second, and yt-dlp still has time
	// after a request that YouTube leaves unanswered.
	answerLimit = 10 * time.Second
	// bodyLimit is the most bytes gofi reads of one answer. A playlist's page of 100 videos has about
	// 1.4 MB.
	bodyLimit = 16 << 20
	// maxValues is the most JSON objects and arrays one answer may hold. A playlist's page has about
	// 26,000.
	maxValues = 256 << 10
	// language is the language of the answers.
	language = "en"
)

// The API's endpoints.
const (
	// endpointBrowse reads a page, such as a playlist's.
	endpointBrowse = "browse"
	// endpointNext reads what plays beside a video, such as the mix it plays from.
	endpointNext = "next"
	// endpointPlayer reads a video's details and its audio.
	endpointPlayer = "player"
	// endpointSearch searches.
	endpointSearch = "search"
	// endpointVisitor gives an anonymous viewer an ID.
	endpointVisitor = "visitor_id"
)

var (
	// errUnreadable is returned for an answer without the fields gofi reads.
	errUnreadable = errors.New("YouTube's answer has nothing gofi reads")
	// site is YouTube's website, which searches and lists.
	site = app{
		Name: "WEB", Version: "2.20260708.00.00", Language: language, DeviceMake: "", DeviceModel: "", OSName: "",
		OSVersion: "", Visitor: "", id: "1",
		agent: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) " +
			"Chrome/143.0.0.0 Safari/537.36",
		identified: false,
	}
)

// NewClient returns a client that has sent nothing yet.
//
// Parameters:
//   - client: the HTTP client. The API's client keeps a copy that sends to the API's address alone.
//   - base: the address of a server with YouTube's API paths, or "" for YouTube.
//
// Returns:
//   - *Client: the client.
func NewClient(client *http.Client, base string) *Client {
	if base == "" {
		base = links.Home
	}

	own := func(target *url.URL) bool { return target.Scheme+"://"+target.Host == base }

	return &Client{http: httpx.Pinned(client, own), base: base, visitor: "", mu: sync.Mutex{}}
}

// post sends a request and decodes its answer.
//
// Parameters:
//   - ctx: bounds the request, which takes ten seconds at most.
//   - from: the app that sends it.
//   - endpoint: the endpoint, such as search.
//   - ask: the request, whose Context post sets.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: the request's failure, a refusal as [refusal.Status] has it, or an error for an answer
//     that does not decode. No error includes the answer, since it may hold a signed address.
func (c *Client) post(ctx context.Context, from *app, endpoint string, ask *request, into any) error {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	ask.Context = requestContext{Client: *from}

	// A struct of strings, numbers, and booleans always encodes.
	body, _ := json.Marshal(ask)

	address := c.base + apiPath + endpoint + "?prettyPrint=false"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("ask YouTube: %w", httpx.RedactHost(err))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.base)
	req.Header.Set("User-Agent", from.agent)
	req.Header.Set("X-Youtube-Client-Name", from.id)
	req.Header.Set("X-Youtube-Client-Version", from.Version)

	if from.Visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", from.Visitor)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("ask YouTube: %w", httpx.RedactHost(err))
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ask YouTube: %w", refusal.Status(resp.StatusCode))
	}

	err = json.NewDecoder(httpx.LimitJSON(io.LimitReader(resp.Body, bodyLimit), maxValues)).Decode(into)
	if err != nil {
		return fmt.Errorf("read YouTube's answer: %w", httpx.RedactHost(err))
	}

	return nil
}

// visitorID returns the ID YouTube knows this client by, and asks for one the first time. The client
// keeps its ID, as a browser does.
//
// Parameters:
//   - ctx: bounds the request.
//
// Returns:
//   - string: the ID.
//   - error: the request's failure, or an error for an answer without an ID.
func (c *Client) visitorID(ctx context.Context) (string, error) {
	c.mu.Lock()

	kept := c.visitor

	c.mu.Unlock()

	if kept != "" {
		return kept, nil
	}

	var (
		ask    request
		answer visitorAnswer
	)

	err := c.post(ctx, &site, endpointVisitor, &ask, &answer)
	if err != nil {
		return "", err
	}

	if answer.ResponseContext.VisitorData == "" {
		return "", fmt.Errorf("%w: no visitor ID", errUnreadable)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Requests sent at once may each get an ID, and the first one stays.
	if c.visitor == "" {
		c.visitor = answer.ResponseContext.VisitorData
	}

	return c.visitor, nil
}
