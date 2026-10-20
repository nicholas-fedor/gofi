// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Client asks radio-browser.info for stations. It finds the servers once, when it first needs
// them, and keeps going to the one that answered last. Its methods are safe to call from several
// goroutines.
type Client struct {
	// http sends the requests.
	http *http.Client
	// resolver finds the servers through DNS, unless fixed names them.
	resolver Resolver
	// shuffle puts the servers in random order.
	shuffle func(servers []string)
	// lists holds the tag, country and language lists fetched so far, by path.
	lists map[string][]Count
	// userAgent names gofi and its version in every request.
	userAgent string
	// fixed are the servers to use in place of the ones DNS names, or nil.
	fixed []string
	// servers are the base URLs of the servers to try, in order, or nil until they are found.
	servers []string
	// mu guards servers and lists.
	mu sync.Mutex
}

// Options configures [New].
type Options struct {
	// HTTP sends the requests, usually [httpx.NewClient].
	HTTP *http.Client
	// Resolver finds the servers through DNS, usually [net.DefaultResolver].
	Resolver Resolver
	// Shuffle puts the servers in random order, or is nil for a random shuffle.
	Shuffle func(servers []string)
	// UserAgent names the app and its version, such as gofi/0.1.0, as [UserAgent] gives it.
	UserAgent string
	// Servers are the base URLs of the servers to use in place of the ones DNS names, such as a
	// fake's, or nil to find the servers through DNS.
	Servers []string
}

// StatusError is a server's answer with an HTTP status other than 200 OK.
type StatusError struct {
	// Server is the server's base URL.
	Server string
	// Code is the HTTP status.
	Code int
}

// retryError marks a failure of one server, after which the next one is asked.
type retryError struct {
	// err is the failure.
	err error
}

// Request limits.
const (
	// attemptTimeout bounds one request to one server, so a server that hangs leaves time to
	// ask the next.
	attemptTimeout = 15 * time.Second
	// maxBody is the most bytes read of one answer.
	maxBody = 16 << 20
	// maxValues bounds the objects and arrays one answer may open. A station takes far more
	// than 64 bytes, while a list of empty objects would decode each 3 bytes into a whole
	// station.
	maxValues = maxBody / 64
	// appName starts the User-Agent.
	appName = "gofi"
	// trueText is how radio-browser's queries and answers say true.
	trueText = "true"
)

var (
	// ErrNoServers is returned when DNS names no radio-browser server.
	ErrNoServers = errors.New("found no radio-browser servers")
	// ErrUnavailable is returned when every server failed.
	ErrUnavailable = errors.New("no radio-browser server answered")
	// ErrRateLimited is returned when a server asks gofi to slow down. The other servers are left
	// alone too.
	ErrRateLimited = errors.New("radio-browser asked gofi to slow down, try again later")
)

// New returns a client.
//
// Parameters:
//   - opts: the HTTP client, the resolver, the shuffle, the User-Agent and any fixed servers.
//
// Returns:
//   - *Client: the client, which finds the servers when it first needs them.
func New(opts Options) *Client {
	client := &Client{
		http: opts.HTTP, resolver: opts.Resolver, shuffle: opts.Shuffle, lists: map[string][]Count{},
		userAgent: opts.UserAgent, fixed: slices.Clone(opts.Servers), servers: nil, mu: sync.Mutex{},
	}

	if client.http == nil {
		client.http = httpx.NewClient()
	}

	if client.resolver == nil {
		client.resolver = net.DefaultResolver
	}

	if client.shuffle == nil {
		client.shuffle = func(servers []string) {
			//nolint:gosec // The order only spreads the requests over the servers, so it needs no secret.
			rand.Shuffle(len(servers), func(i, j int) { servers[i], servers[j] = servers[j], servers[i] })
		}
	}

	if client.userAgent == "" {
		client.userAgent = appName
	}

	return client
}

// NewDefault returns the client gofi uses: the shared HTTP client, the system's resolver, and
// the servers the end-to-end build names, if any.
//
// Parameters:
//   - version: gofi's version, for the User-Agent.
//
// Returns:
//   - *Client: the client.
func NewDefault(version string) *Client {
	return New(Options{
		HTTP: httpx.NewClient(), Resolver: net.DefaultResolver, Shuffle: nil, UserAgent: UserAgent(version),
		Servers: defaultServers(),
	})
}

// UserAgent returns the User-Agent that names gofi and its version, as radio-browser asks of
// every client.
//
// Parameters:
//   - version: gofi's version, such as 0.1.0.
//
// Returns:
//   - string: the User-Agent, such as gofi/0.1.0.
func UserAgent(version string) string {
	if version == "" {
		return appName
	}

	return appName + "/" + version
}

// Error describes the status.
//
// Returns:
//   - string: the server and the status.
func (e *StatusError) Error() string {
	return e.Server + " answered HTTP " + strconv.Itoa(e.Code)
}

// Error describes the failure.
//
// Returns:
//   - string: the failure's message.
func (e *retryError) Error() string {
	return e.err.Error()
}

// Unwrap returns the failure.
//
// Returns:
//   - error: the failure.
func (e *retryError) Unwrap() error {
	return e.err
}

// attempt asks one server for path with query, within [attemptTimeout].
//
// Parameters:
//   - ctx: bounds the request.
//   - server: the server's base URL.
//   - path: the path.
//   - query: the query, or nil.
//   - out: receives the decoded answer, or nil to read and drop it.
//
// Returns:
//   - error: [ErrRateLimited], a [*StatusError] for a refusal, or a *retryError for a failure of
//     the server.
func (c *Client) attempt(ctx context.Context, server, path string, query url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()

	target := server + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return &retryError{err: fmt.Errorf("ask %s: %w", server, httpx.Redact(err))}
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return &retryError{err: fmt.Errorf("ask %s: %w", server, httpx.Redact(err))}
	}

	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusOK:
		return decode(server, io.LimitReader(resp.Body, maxBody), out)
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%w: %s", ErrRateLimited, server)
	case resp.StatusCode >= http.StatusInternalServerError:
		return &retryError{err: &StatusError{Server: server, Code: resp.StatusCode}}
	default:
		return &StatusError{Server: server, Code: resp.StatusCode}
	}
}

// forget drops the servers, so the next request finds them again.
func (c *Client) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.servers = nil
}

// getJSON asks the servers in turn for path with query, until one answers, and decodes its JSON
// answer into out. A server that cannot be reached, fails, or sends what does not decode makes
// way for the next. A refusal of the request itself ends the turn, since every server would
// refuse it, and so does a server that asks gofi to slow down. Once every server has failed,
// the servers are found again on the next call.
//
// Parameters:
//   - ctx: bounds the requests.
//   - path: the path, such as /json/stations/search.
//   - query: the query, or nil.
//   - out: receives the decoded answer, or nil to read and drop it.
//
// Returns:
//   - error: [ErrNoServers], [ErrRateLimited], a [*StatusError], or [ErrUnavailable] with each
//     server's failure.
func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	servers, err := c.serverList(ctx)
	if err != nil {
		return err
	}

	failures := make([]error, 0, len(servers))

	for _, server := range servers {
		err = c.attempt(ctx, server, path, query, out)

		var retry *retryError

		switch {
		case err == nil:
			c.prefer(server)

			return nil
		case ctx.Err() != nil:
			return fmt.Errorf("ask radio-browser: %w", ctx.Err())
		case !errors.As(err, &retry):
			return err
		default:
			failures = append(failures, err)
		}
	}

	c.forget()

	return fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(failures...))
}

// known returns the servers found so far.
//
// Returns:
//   - []string: a copy of the servers, in order, or nil before they are found.
func (c *Client) known() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.servers)
}

// prefer moves server to the front of the servers, so the next request goes to it first.
//
// Parameters:
//   - server: the server that answered.
func (c *Client) prefer(server string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	i := slices.Index(c.servers, server)
	if i > 0 {
		c.servers = slices.Insert(slices.Delete(c.servers, i, i+1), 0, server)
	}
}

// serverList returns the servers to try, in order, finding them first when none are known.
//
// Parameters:
//   - ctx: bounds finding the servers.
//
// Returns:
//   - []string: the servers' base URLs.
//   - error: [ErrNoServers] with the lookup failures.
func (c *Client) serverList(ctx context.Context) ([]string, error) {
	known := c.known()
	if len(known) > 0 {
		return known, nil
	}

	found := slices.Clone(c.fixed)
	if len(found) == 0 {
		var err error

		found, err = discover(ctx, c.resolver)
		if err != nil {
			return nil, err
		}
	}

	c.shuffle(found)

	return c.settle(found), nil
}

// settle keeps found as the servers, unless another request found them first.
//
// Parameters:
//   - found: the servers found, in the order to try them.
//
// Returns:
//   - []string: a copy of the servers kept.
func (c *Client) settle(found []string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.servers) == 0 {
		c.servers = found
	}

	return slices.Clone(c.servers)
}

// decode reads a server's JSON answer into out, or reads and drops it when out is nil.
//
// Parameters:
//   - server: the server's base URL.
//   - body: the answer, limited to [maxBody].
//   - out: receives the answer, or nil.
//
// Returns:
//   - error: a *retryError for an answer that does not decode.
func decode(server string, body io.Reader, out any) error {
	if out == nil {
		_, err := io.Copy(io.Discard, body)
		if err != nil {
			return &retryError{err: fmt.Errorf("read %s: %w", server, err)}
		}

		return nil
	}

	err := json.NewDecoder(httpx.LimitJSON(body, maxValues)).Decode(out)
	if err != nil {
		return &retryError{err: fmt.Errorf("read %s: %w", server, err)}
	}

	return nil
}
