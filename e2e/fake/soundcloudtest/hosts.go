// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
)

// router carries requests to SoundCloud's hosts to the fake's servers over plain http, and any
// other request as it is.
type router struct {
	// api serves the sign-in and the API.
	api *httptest.Server
	// cdn serves the audio and the artwork.
	cdn *httptest.Server
	// transport carries the requests.
	//
	// It keeps its idle connections apart from [http.DefaultTransport]'s, which every httptest
	// server closes as it shuts down.
	transport *http.Transport
}

// SoundCloud's hosts, which [Fake.Client] sends to the fake.
const (
	// apiHost serves the API.
	apiHost = "api.soundcloud.com"
	// signInHost serves the sign-in.
	signInHost = "secure.soundcloud.com"
	// cdnHost serves the media.
	cdnHost = "cf-media.sndcdn.com"
	// cdnSuffix ends every CDN host.
	cdnSuffix = ".sndcdn.com"
	// playbackSuffix ends the hosts of the AAC playlists.
	playbackSuffix = ".soundcloud.cloud"
)

var _ http.RoundTripper = (*router)(nil)

// AuthorizeURL returns the address of SoundCloud's sign-in page as the fake names it.
//
// Returns:
//   - string: such as https://secure.soundcloud.com/authorize.
func (f *Fake) AuthorizeURL() string {
	return f.signInBase() + "/authorize"
}

// Client returns an HTTP client that sends requests to SoundCloud's hosts to the fake over plain
// http.
//
// It sends any other request as it is.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	return &http.Client{Transport: f.servers}
}

// TokenURL returns the address of SoundCloud's token endpoint as the fake names it.
//
// Returns:
//   - string: such as https://secure.soundcloud.com/oauth/token.
func (f *Fake) TokenURL() string {
	return f.signInBase() + "/oauth/token"
}

// URL returns the address of the API server itself, which GOFI_E2E_SOUNDCLOUD names for a gofi
// binary.
//
// Returns:
//   - string: the address.
func (f *Fake) URL() string {
	return f.servers.api.URL
}

// apiURL returns the address of SoundCloud's API as the fake names it.
//
// Returns:
//   - string: the API server's address with [Options.Direct], or https://api.soundcloud.com.
func (f *Fake) apiURL() string {
	if f.direct() {
		return f.servers.api.URL
	}

	return "https://" + apiHost
}

// cdnURL returns the CDN's address as the fake's links name it.
//
// Returns:
//   - string: the CDN server's address with [Options.Direct], or https://cf-media.sndcdn.com.
func (f *Fake) cdnURL() string {
	if f.direct() {
		return f.servers.cdn.URL
	}

	return "https://" + cdnHost
}

// direct reports whether the fake's links have its servers' own addresses.
//
// Returns:
//   - bool: whether [Options.Direct] is set.
func (f *Fake) direct() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opts.Direct
}

// signInBase returns the address the sign-in's pages live under.
//
// Returns:
//   - string: the API server's address with [Options.Direct], or https://secure.soundcloud.com.
func (f *Fake) signInBase() string {
	if f.direct() {
		return f.servers.api.URL
	}

	return "https://" + signInHost
}

// RoundTrip sends a request to SoundCloud's hosts to the server the host stands for, and any
// other request as it is.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response, which answers req itself.
//   - error: the failure to send it.
func (r *router) RoundTrip(req *http.Request) (*http.Response, error) {
	sent := req

	if target := r.route(req.URL.Hostname()); target != nil {
		sent = req.Clone(req.Context())
		sent.URL.Scheme, sent.URL.Host = target.Scheme, target.Host
	}

	resp, err := r.transport.RoundTrip(sent)
	if err != nil {
		return nil, err //nolint:wrapcheck // A RoundTripper hands the error on, and http.Client wraps it.
	}

	// The response is recorded as the answer to the request for SoundCloud's host. An address
	// that a playlist gives relative to it is then resolved against that host.
	resp.Request = req

	return resp, nil
}

// route returns the server a host stands for.
//
// Parameters:
//   - host: the request's host.
//
// Returns:
//   - *[url.URL]: the API or CDN server's address, or nil for a host that is not SoundCloud's.
func (r *router) route(host string) *url.URL {
	var server *httptest.Server

	switch {
	case host == apiHost, host == signInHost:
		server = r.api
	case strings.HasSuffix(host, cdnSuffix), strings.HasSuffix(host, playbackSuffix):
		server = r.cdn
	default:
		return nil
	}

	target, err := url.Parse(server.URL)
	if err != nil {
		return nil
	}

	return target
}
