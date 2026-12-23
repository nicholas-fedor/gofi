// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Client timeouts. The client sets none on a whole request, because a stream body is read for as
// long as the track plays, and API calls bound themselves with their context.
const (
	// dialTimeout bounds connecting.
	dialTimeout = 10 * time.Second
	// tlsTimeout bounds the TLS handshake.
	tlsTimeout = 10 * time.Second
	// headerTimeout bounds waiting for response headers. It is a safety net behind each call's own
	// timeout, which is long enough for a large library's first listing.
	headerTimeout = 2 * time.Minute
	// idleTimeout closes idle keep-alive connections.
	idleTimeout = 90 * time.Second
	// keepAlive is the TCP keep-alive interval.
	keepAlive = 30 * time.Second
	// idlePerHost is how many idle connections are kept to each host. They serve the requests a
	// source sends at once, such as a search's.
	idlePerHost = 8
	// maxHeaderBytes bounds a response's headers, far past what a server sends.
	maxHeaderBytes = 64 << 10
	// APITimeout bounds one API call, for callers to apply with their context.
	APITimeout = 30 * time.Second
)

// NewClient returns an HTTP client for remote sources. TLS certificates are always verified. The
// player builds one and hands it to every source, so they share its connections. A request whose
// context [WithOrigin] made keeps to the addresses its origin allows.
//
// Returns:
//   - *[http.Client]: the client.
func NewClient() *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive}

	transport := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            originDialer(dialer),
		TLSHandshakeTimeout:    tlsTimeout,
		ResponseHeaderTimeout:  headerTimeout,
		IdleConnTimeout:        idleTimeout,
		MaxIdleConnsPerHost:    idlePerHost,
		MaxResponseHeaderBytes: maxHeaderBytes,
		ForceAttemptHTTP2:      true,
	}

	return &http.Client{Transport: transport, CheckRedirect: nil, Jar: nil, Timeout: 0}
}

// Proxied reports whether a client sends its requests for an address through a proxy, which then finds
// the host in DNS itself.
//
// Parameters:
//   - client: the client, such as the one [NewClient] returns.
//   - target: the address.
//
// Returns:
//   - bool: whether a proxy applies, which is false for a client without an [*http.Transport].
func Proxied(client *http.Client, target *url.URL) bool {
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy == nil {
		return false
	}

	// A proxy function reads the address alone.
	req := new(http.Request)

	req.URL = target

	proxy, err := transport.Proxy(req)

	return err == nil && proxy != nil
}

// Redact removes the query string and user info from the URL inside a [*url.Error], where sources
// put credentials, leaving other errors alone.
//
// Parameters:
//   - err: the error, or nil.
//
// Returns:
//   - error: the redacted error, or nil.
func Redact(err error) error {
	var urlErr *url.Error

	if !errors.As(err, &urlErr) {
		return err
	}

	return &url.Error{Op: urlErr.Op, URL: RedactURL(urlErr.URL), Err: urlErr.Err}
}

// RedactURL returns raw without its query string, fragment, and user info.
//
// Parameters:
//   - raw: the URL.
//
// Returns:
//   - string: the scheme, host, and path, or "(url)" when raw does not parse.
func RedactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "(url)"
	}

	parsed.RawQuery, parsed.Fragment, parsed.User = "", "", nil

	return parsed.String()
}

// HostOf returns a link's scheme and host.
//
// Parameters:
//   - raw: the link.
//
// Returns:
//   - string: such as https://rr1---sn-abc.googlevideo.com, or "(link)" when it has no host.
func HostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "(link)"
	}

	return parsed.Scheme + "://" + parsed.Host
}

// RedactHost cuts the URL inside a [*url.Error] to its scheme and host, for a service whose URLs
// have a signature in their path as well as their query, and leaves other errors alone.
//
// Parameters:
//   - err: the error, or nil.
//
// Returns:
//   - error: the redacted error, or nil.
func RedactHost(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}

	return &url.Error{Op: urlErr.Op, URL: HostOf(urlErr.URL), Err: urlErr.Err}
}
