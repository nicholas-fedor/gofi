// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// api reads SoundCloud's API as the signed-in account. The account's token goes to the API's
// own host alone.
type api struct {
	// http sends the requests, and follows no redirect off the API's host.
	http *http.Client
	// links resolves stream links and follows no redirect. The CDN address they name is then read
	// by hand and fetched without the token.
	links *http.Client
	// session keeps the access token working.
	session *oauth.Session
	// base is the API's address.
	base *url.URL
}

// SoundCloud's addresses, and how the API is read.
const (
	// apiURL is SoundCloud's API.
	apiURL = "https://api.soundcloud.com"
	// authorizeURL is SoundCloud's sign-in page.
	authorizeURL = "https://secure.soundcloud.com/authorize"
	// tokenURL is SoundCloud's token endpoint.
	tokenURL = "https://secure.soundcloud.com/oauth/token"
	// bodyLimit is the most of one answer gofi reads.
	bodyLimit = 8 << 20
	// pageLimit is the most entries one page asks for, the API's own most.
	pageLimit = 200
	// maxPages is the most pages one listing reads, 5,000 entries at the most.
	maxPages = 25
	// schemeHTTPS is the scheme every address SoundCloud names uses, apart from a fake's.
	schemeHTTPS = "https"
)

// cdnHosts are the hosts, with their subdomains, that SoundCloud serves its media from: the
// streams and artwork on sndcdn.com, such as cf-hls-media.sndcdn.com and i1.sndcdn.com, and the
// AAC playlists on soundcloud.cloud, such as playback.media-streaming.soundcloud.cloud.
var cdnHosts = []string{"sndcdn.com", "soundcloud.cloud"}

// newAPI returns the API of a signed-in account.
//
// Parameters:
//   - client: the HTTP client, which the API keeps guarded copies of.
//   - session: the account's session.
//   - base: the API's address.
//
// Returns:
//   - *api: the API.
//   - error: [ErrBadResponse] for an address that does not parse.
func newAPI(client *http.Client, session *oauth.Session, base string) (*api, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("%w: the API's address does not parse", ErrBadResponse)
	}

	links := httpx.Guard(client)

	links.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &api{http: httpx.Guard(client), links: links, session: session, base: parsed}, nil
}

// authorized runs a call with the access token, and once more with a new one when the API
// refuses it.
//
// Parameters:
//   - ctx: bounds the renewals.
//   - call: the call.
//
// Returns:
//   - error: the call's failure, the renewal's, or [ErrSignedOut] when no new token fixes a
//     refusal. A failure that signing in again fixes is wrapped with [source.ErrSignIn].
func (a *api) authorized(ctx context.Context, call func(access secrets.Secret) error) error {
	access, err := a.session.Access(ctx, secrets.Secret{})
	if err != nil {
		return signedOut(err)
	}

	err = call(access)
	if !errors.Is(err, errUnauthorized) {
		return err
	}

	access, err = a.session.Access(ctx, access)
	if err != nil {
		return signedOut(err)
	}

	err = call(access)
	if errors.Is(err, errUnauthorized) {
		return signedOut(ErrSignedOut)
	}

	return err
}

// cdn checks a CDN address, as [api.onCDN] does.
//
// Parameters:
//   - target: the address.
//
// Returns:
//   - *[url.URL]: target.
//   - error: [ErrForeignLink] for an address off SoundCloud's CDN.
func (a *api) cdn(target *url.URL) (*url.URL, error) {
	if !a.onCDN(target) {
		return nil, fmt.Errorf("%w: a stream link off SoundCloud's CDN", ErrForeignLink)
	}

	return target, nil
}

// get reads a resource of the API with the account's access token. It renews the token first
// when the token is about to expire, and once more when the API refuses it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - target: the resource's address, on the API's host.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], [ErrNotFound], an [*APIError], [ErrBadResponse], or the
//     request failure with its URL redacted.
func (a *api) get(ctx context.Context, target *url.URL, into any) error {
	if !a.onAPI(target) {
		return ErrForeignLink
	}

	return a.authorized(ctx, func(access secrets.Secret) error {
		return a.read(ctx, target, access, into)
	})
}

// media resolves a stream link to the signed CDN address it redirects to. It sends the account's
// token, which stays on the API's host. A link SoundCloud names off the API's host is already
// such an address.
//
// Parameters:
//   - ctx: bounds the calls.
//   - raw: the stream link.
//
// Returns:
//   - *[url.URL]: the CDN address, which holds its signature and lives in memory alone.
//   - error: [ErrForeignLink] for an address that is not https, [ErrUnavailable] for a link the
//     API refuses, [ErrBadResponse] for an answer without a redirect, or the API call's other
//     failure, such as [ErrSignedOut] wrapped with [source.ErrSignIn].
func (a *api) media(ctx context.Context, raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: a stream link does not parse", ErrBadResponse)
	}

	if !a.onAPI(target) {
		return a.cdn(target)
	}

	var found *url.URL

	err = a.authorized(ctx, func(access secrets.Secret) error {
		found, err = a.redirect(ctx, target, access)

		return err
	})

	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, errForbidden):
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	case err != nil:
		return nil, err
	default:
		return a.cdn(found)
	}
}

// onAPI reports whether an address is on the API's host, where the token may go.
//
// Parameters:
//   - target: the address.
//
// Returns:
//   - bool: whether it has the API's scheme and host.
func (a *api) onAPI(target *url.URL) bool {
	return strings.EqualFold(target.Scheme, a.base.Scheme) && strings.EqualFold(target.Host, a.base.Host)
}

// onCDN reports whether gofi fetches media from an address: an https address on SoundCloud's
// CDN hosts, sndcdn.com and soundcloud.cloud, or a subdomain of one. An API that is plain http,
// as a fake's is, serves its CDN on its own host name, over plain http too.
//
// Parameters:
//   - target: the address.
//
// Returns:
//   - bool: whether gofi fetches it.
func (a *api) onCDN(target *url.URL) bool {
	if a.base.Scheme != schemeHTTPS {
		return target.Scheme == a.base.Scheme && target.Hostname() != "" &&
			strings.EqualFold(target.Hostname(), a.base.Hostname())
	}

	return target.Scheme == schemeHTTPS && httpx.InDomains(target.Hostname(), cdnHosts)
}

// path returns the address of a resource of the API.
//
// Parameters:
//   - segments: the path's segments, such as tracks and a URN, escaped here.
//   - query: the query, or nil.
//
// Returns:
//   - *[url.URL]: the address.
func (a *api) path(query url.Values, segments ...string) *url.URL {
	target := a.base.JoinPath(segments...)

	target.RawQuery = query.Encode()

	return target
}

// read sends one GET with an access token and decodes its answer.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the address.
//   - access: the access token, which travels in the Authorization header alone.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: a refused access token or request, [ErrNotFound],
//     [soundcloudkind.ErrRateLimited] or an [*APIError] for an error answer, [ErrBadResponse],
//     or the request failure.
func (a *api) read(ctx context.Context, target *url.URL, access secrets.Secret, into any) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	resp, err := a.send(ctx, a.http, target, access)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return fmt.Errorf("read SoundCloud's answer: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK {
		return apiAnswer(resp.StatusCode, body)
	}

	err = json.Unmarshal(body, into)
	if err != nil {
		return fmt.Errorf("%w: %d bytes of JSON that do not decode", ErrBadResponse, len(body))
	}

	return nil
}

// redirect sends one GET for a stream link and reads the address it redirects to.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the stream link.
//   - access: the access token.
//
// Returns:
//   - *[url.URL]: the address, resolved against the link.
//   - error: a refused access token or request, [ErrNotFound],
//     [soundcloudkind.ErrRateLimited] or an [*APIError] for an error answer, [ErrBadResponse] for
//     an answer that is no redirect, or the request failure.
func (a *api) redirect(ctx context.Context, target *url.URL, access secrets.Secret) (*url.URL, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	resp, err := a.send(ctx, a.links, target, access)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusMultipleChoices || resp.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, bodyLimit)) //nolint:errcheck // The status says enough.
		if resp.StatusCode == http.StatusOK {
			return nil, fmt.Errorf("%w: a stream link answered without a redirect", ErrBadResponse)
		}

		return nil, apiAnswer(resp.StatusCode, body)
	}

	location, err := resp.Location()
	if err != nil {
		return nil, fmt.Errorf("%w: a stream link redirects nowhere (HTTP %s)", ErrBadResponse,
			strconv.Itoa(resp.StatusCode))
	}

	return location, nil
}

// send sends a GET with an access token.
//
// Parameters:
//   - ctx: bounds the request.
//   - client: the client to send it with.
//   - target: the address.
//   - access: the access token, which travels in the Authorization header alone.
//
// Returns:
//   - *[http.Response]: the answer, whose body the caller closes.
//   - error: the request failure, with its URL redacted.
func (a *api) send(
	ctx context.Context, client *http.Client, target *url.URL, access secrets.Secret,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("ask SoundCloud: %w", httpx.Redact(err))
	}

	req.Header.Set("Authorization", "OAuth "+access.Reveal())
	req.Header.Set("Accept", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach SoundCloud: %w", httpx.Redact(err))
	}

	return resp, nil
}

// collect reads every page of a listing and follows each page's next address on the API's host.
// It reads up to most entries or 25 pages.
//
// Parameters:
//   - ctx: bounds the calls.
//   - reader: the API.
//   - first: the first page's address, which asks for linked_partitioning.
//   - most: the most entries to read.
//
// Returns:
//   - []T: the entries, in order.
//   - error: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], [ErrNotFound], an [*APIError], [ErrBadResponse], or the
//     request failure with its URL redacted.
func collect[T any](ctx context.Context, reader *api, first *url.URL, most int) ([]T, error) {
	var all []T

	target := first

	for range maxPages {
		var next page[T]

		err := reader.get(ctx, target, &next)
		if err != nil {
			return nil, err
		}

		all = append(all, next.Collection...)

		if next.NextHref == "" || len(all) >= most {
			break
		}

		target, err = url.Parse(next.NextHref)
		if err != nil {
			return nil, fmt.Errorf("%w: a next page's address does not parse", ErrBadResponse)
		}
	}

	return all[:min(len(all), most)], nil
}

// listQuery returns the query of a listing's first page.
//
// Parameters:
//   - limit: the most entries a page holds.
//   - more: more parameters, in pairs, such as access and playable.
//
// Returns:
//   - [url.Values]: the query, with linked_partitioning on.
func listQuery(limit int, more ...string) url.Values {
	query := url.Values{"linked_partitioning": {"true"}, "limit": {strconv.Itoa(min(max(limit, 1), pageLimit))}}

	for i := 0; i+1 < len(more); i += 2 {
		query.Set(more[i], more[i+1])
	}

	return query
}
