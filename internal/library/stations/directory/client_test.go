// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/directorytest"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/mocks"
)

// rewrite sends every request to one server, whatever host it names. It records the hosts in
// order, so a test of discovery reaches a fake under the names DNS gave.
type rewrite struct {
	// target is the server every request goes to.
	target *url.URL
	// hosts records the hosts the requests named.
	hosts *[]string
	// mu guards hosts.
	mu *sync.Mutex
}

// testAgent is the User-Agent of the clients the tests build.
const testAgent = "gofi/1.2.3"

// RoundTrip sends the request to the target.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the target's answer.
//   - error: the transport failure.
func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	*r.hosts = append(*r.hosts, req.URL.Host)
	r.mu.Unlock()

	sent := req.Clone(req.Context())
	sent.URL.Scheme, sent.URL.Host = r.target.Scheme, r.target.Host

	return http.DefaultTransport.RoundTrip(sent)
}

// keepOrder leaves the servers in the order they are given, so a test knows which is asked first.
//
// Parameters:
//   - servers: the servers.
func keepOrder([]string) {}

// newClient returns a client of fixed servers, asked in the order given.
//
// Parameters:
//   - t: the test.
//   - servers: the servers' base URLs.
//
// Returns:
//   - *Client: the client.
func newClient(t *testing.T, servers ...string) *Client {
	t.Helper()

	return New(Options{
		HTTP: &http.Client{}, Resolver: mocks.NewMockResolver(t), Shuffle: keepOrder, UserAgent: testAgent,
		Servers: servers,
	})
}

// failing starts a server that answers every request with status, and counts the requests.
//
// Parameters:
//   - t: the test.
//   - status: the HTTP status.
//
// Returns:
//   - string: the server's base URL.
//   - *atomic.Int32: the count of requests.
func failing(t *testing.T, status int) (string, *atomic.Int32) {
	t.Helper()

	var asked atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)

		http.Error(w, http.StatusText(status), status)
	}))
	t.Cleanup(server.Close)

	return server.URL, &asked
}

// unreachable returns the address of a server that drops every connection before it answers.
// It keeps its port for the whole test, so no other test's server can take the port and answer
// in its place, as one could for the port of a closed server.
func unreachable(t *testing.T) string {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	var wg sync.WaitGroup

	wg.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	})

	t.Cleanup(func() {
		_ = listener.Close()

		wg.Wait()
	})

	return "http://" + listener.Addr().String()
}

// TestClientFallsBack covers servers making way for the next: one that cannot be reached, one
// that fails and one whose answer does not decode. It also covers the next request going
// straight to the server that answered.
func TestClientFallsBack(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())

	gone := unreachable(t)

	broken, brokenAsked := failing(t, http.StatusServiceUnavailable)

	garbled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>maintenance</html>"))
	}))
	t.Cleanup(garbled.Close)

	client := newClient(t, gone, broken, garbled.URL, fake.URL())

	found, err := client.TopVoted(t.Context(), 2)
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, directorytest.GrooveSalad, found[0].UUID)
	assert.EqualValues(t, 1, brokenAsked.Load())

	_, err = client.TopClicked(t.Context(), 1)
	require.NoError(t, err)
	assert.EqualValues(t, 1, brokenAsked.Load(), "the server that answered is asked first")
	assert.Len(t, fake.Requests(), 2)
}

// TestClientStops covers a refusal of the request and a request to slow down. Each ends the turn
// without asking the other servers. A canceled context ends it too.
func TestClientStops(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// status is what the first server answers.
		status int
		// want is the failure the client returns.
		want error
	}{
		"refused":      {status: http.StatusBadRequest, want: nil},
		"rate limited": {status: http.StatusTooManyRequests, want: ErrRateLimited},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			first, _ := failing(t, tc.status)
			second, secondAsked := failing(t, http.StatusOK)

			_, err := newClient(t, first, second).TopVoted(t.Context(), 1)
			require.Error(t, err)

			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
			} else {
				var status *StatusError

				require.ErrorAs(t, err, &status)
				assert.Equal(t, tc.status, status.Code)
				assert.Equal(t, first+" answered HTTP 400", status.Error())
			}

			assert.Zero(t, secondAsked.Load(), "the other servers are left alone")
		})
	}

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		fake := directorytest.New(t, directorytest.Stations())

		_, err := newClient(t, fake.URL()).TopVoted(ctx, 1)
		require.ErrorIs(t, err, context.Canceled)
	})
}

// TestClientUnavailable covers every server failing, which returns each failure. It also covers
// the servers being shuffled again on the next request.
func TestClientUnavailable(t *testing.T) {
	t.Parallel()

	first, _ := failing(t, http.StatusInternalServerError)
	second, _ := failing(t, http.StatusBadGateway)

	shuffles := 0
	client := New(Options{
		HTTP: &http.Client{}, Resolver: nil, Shuffle: func([]string) { shuffles++ }, UserAgent: "",
		Servers: []string{first, second},
	})

	_, err := client.Search(t.Context(), &Query{Name: "jazz"})
	require.ErrorIs(t, err, ErrUnavailable)

	var status *StatusError

	require.ErrorAs(t, err, &status)
	assert.Equal(t, http.StatusInternalServerError, status.Code)

	_, err = client.Tags(t.Context())
	require.ErrorIs(t, err, ErrUnavailable)
	assert.Equal(t, 2, shuffles, "the servers are found again after every one failed")
}

// TestClientDiscovers covers a client finding the servers through DNS once, and asking them
// over https with gofi's User-Agent.
func TestClientDiscovers(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	target, err := url.Parse(fake.URL())
	require.NoError(t, err)

	var (
		hosts []string
		mu    sync.Mutex
	)

	resolver := mocks.NewMockResolver(t)
	resolver.EXPECT().LookupSRV(mock.Anything, "api", "tcp", "radio-browser.info").
		Return("", []*net.SRV{{Target: "de1.api.radio-browser.info.", Port: 443, Priority: 1, Weight: 1}}, nil).
		Once()

	client := New(Options{
		HTTP:     &http.Client{Transport: rewrite{target: target, hosts: &hosts, mu: &mu}},
		Resolver: resolver, Shuffle: keepOrder, UserAgent: testAgent, Servers: nil,
	})

	_, err = client.TopVoted(t.Context(), 1)
	require.NoError(t, err)

	_, err = client.Countries(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []string{"de1.api.radio-browser.info", "de1.api.radio-browser.info"}, hosts)

	for _, req := range fake.Requests() {
		assert.Equal(t, testAgent, req.UserAgent)
	}
}

// TestClientNoServers covers a client that DNS names no server for failing without a request.
func TestClientNoServers(t *testing.T) {
	t.Parallel()

	errLookup := errors.New("no such host")
	resolver := mocks.NewMockResolver(t)
	resolver.EXPECT().LookupSRV(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return("", nil, errLookup).Once()
	resolver.EXPECT().LookupHost(mock.Anything, "all.api.radio-browser.info").Return(nil, errLookup).Once()

	client := New(Options{HTTP: nil, Resolver: resolver, Shuffle: nil, UserAgent: "", Servers: nil})

	err := client.Click(t.Context(), directorytest.FIP)
	require.ErrorIs(t, err, ErrNoServers)
	require.ErrorIs(t, err, errLookup)
}

// TestNew covers the defaults of a client built without options, and the User-Agent.
func TestNew(t *testing.T) {
	t.Parallel()

	client := New(Options{HTTP: nil, Resolver: nil, Shuffle: nil, UserAgent: "", Servers: nil})
	assert.NotNil(t, client.http)
	assert.Equal(t, net.DefaultResolver, client.resolver)
	assert.Equal(t, "gofi", client.userAgent)

	servers := []string{"a", "b", "c"}
	client.shuffle(servers)
	assert.ElementsMatch(t, []string{"a", "b", "c"}, servers)

	def := NewDefault("gofi/0.1.0", "")
	assert.Equal(t, "gofi/0.1.0", def.userAgent)
	assert.Empty(t, def.fixed, "the default client finds the servers through DNS")

	fixed := NewDefault("gofi/0.1.0", "http://127.0.0.1:9")
	assert.Equal(t, []string{"http://127.0.0.1:9"}, fixed.fixed, "a named server replaces DNS")
}

// TestClientBadServer covers a server address that does not make a request failing that server.
func TestClientBadServer(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())

	found, err := newClient(t, "http://bad host", fake.URL()).TopVoted(t.Context(), 1)
	require.NoError(t, err)
	assert.Len(t, found, 1)
}
