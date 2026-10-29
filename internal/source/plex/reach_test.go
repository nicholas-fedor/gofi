// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// sent is one request the recording transport saw.
type sent struct {
	// url is the request's address.
	url *url.URL
	// token is the X-Plex-Token header, or "".
	token string
}

// recorder is a transport that records every request and answers it in memory. So tests can
// list addresses anywhere, public ones included. They can check which of them saw a token. Every
// host answers /identity as the server, except the hosts in down, which fail to connect.
type recorder struct {
	// down lists the hosts that fail to connect.
	down map[string]bool
	// requests holds every request, in the order they arrived.
	requests []sent
	// mu guards requests.
	mu sync.Mutex
}

// errRefused stands in for a connection that fails.
var errRefused = errors.New("connection refused")

// newRecorder returns a recording transport whose down hosts fail to connect.
//
// Parameters:
//   - down: the hosts, with their ports, that fail to connect.
//
// Returns:
//   - *recorder: the transport.
func newRecorder(down ...string) *recorder {
	hosts := make(map[string]bool, len(down))
	for _, host := range down {
		hosts[host] = true
	}

	return &recorder{down: hosts, requests: nil, mu: sync.Mutex{}}
}

// client returns an HTTP client that sends every request through the recorder.
//
// Returns:
//   - *[http.Client]: the client.
func (r *recorder) client() *http.Client {
	return &http.Client{Transport: r, CheckRedirect: nil, Jar: nil, Timeout: 0}
}

// RoundTrip records a request and answers it as the server, or fails for a host that is down.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the answer.
//   - error: a refused connection for a host that is down.
func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.requests = append(r.requests, sent{url: req.URL, token: req.Header.Get("X-Plex-Token")})
	r.mu.Unlock()

	if r.down[req.URL.Host] {
		return nil, errRefused
	}

	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Type", "application/json")
	_, _ = recorder.WriteString(`{"MediaContainer":{"machineIdentifier":"` + testMachine + `"}}`)

	resp := recorder.Result()

	resp.Request = req

	return resp, nil
}

// sent returns every request so far.
//
// Returns:
//   - []sent: the requests.
func (r *recorder) sent() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.requests)
}

// assertNoPlainPublicToken fails the test for any request that carried a token over plain http
// to an address that is not a private network IP address.
//
// Parameters:
//   - t: the test.
//   - requests: the requests to check.
func assertNoPlainPublicToken(t *testing.T, requests []sent) {
	t.Helper()

	for _, req := range requests {
		if req.url.Scheme == schemeHTTP && req.token != "" {
			assert.True(t, httpx.PrivateIP(req.url.Hostname()), "a token went over http to %s", req.url)
		}
	}
}

// TestReach covers:
//   - The https relay winning over plain http on loopback while it answers.
//   - The best answering connection winning over a better one that is down or an impostor,
//     once the relay is gone.
//   - Nothing answering.
func TestReach(t *testing.T) {
	t.Parallel()

	ok := identityServer(t, testMachine)
	impostor := identityServer(t, "someone-else")
	relay := httptest.NewTLSServer(identityHandler(testMachine))
	t.Cleanup(relay.Close)

	ctx := t.Context()
	client := relay.Client()

	server := Resource{
		Name: "Den", ClientIdentifier: testMachine, AccessToken: testServerToken,
		Connections: []Connection{
			{URI: relay.URL, Protocol: "https", Relay: true},
			{URI: "http://127.0.0.1:1", Protocol: "http", Local: true},
			{URI: impostor, Protocol: "http", Local: true},
			{URI: ok, Protocol: "http", Local: true},
		},
	}

	best, err := Reach(ctx, client, testClient, &server)
	require.NoError(t, err)
	assert.Equal(t, relay.URL, best, "the https relay beats plain http")

	server.Connections = server.Connections[1:]
	best, err = Reach(ctx, client, testClient, &server)
	require.NoError(t, err)
	assert.Equal(t, ok, best, "the closed port and the impostor are passed over")

	server.Connections = server.Connections[:2]
	_, err = Reach(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)
	require.NotErrorIs(t, err, ErrInsecure, "no connection was left out")

	server.Connections = []Connection{{URI: "ftp://den", Protocol: "ftp"}}
	_, err = Reach(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)
	require.NotErrorIs(t, err, ErrInsecure, "ftp is not plain http")
}

// TestReachSendsNoTokenOverPublicHTTP covers the token reaching only the connections that may
// carry it: every https one and the private http one. It never reaches the public http ones,
// the http relay or the http host name. For a server that requires https, it does not reach
// private http either. Local https wins over everything, and the https relay wins over private
// http. Private http wins once every https connection is down.
func TestReachSendsNoTokenOverPublicHTTP(t *testing.T) {
	t.Parallel()

	const (
		localHTTPS  = "https://192-168-1-5.abc123.plex.direct:32400"
		remoteHTTPS = "https://203-0-113-7.abc123.plex.direct:32400"
		privateHTTP = "http://192.168.1.5:32400"
		publicHTTP  = "http://203.0.113.7:32400"
		namedHTTP   = "http://plex.example.com:32400"
		relayHTTPS  = "https://198-51-100-9.abc123.plex.direct:8443"
		relayHTTP   = "http://198.51.100.9:8443"
	)

	all := []Connection{
		{URI: publicHTTP, Protocol: "http"},
		{URI: namedHTTP, Protocol: "http"},
		{URI: relayHTTP, Protocol: "http", Relay: true},
		{URI: relayHTTPS, Protocol: "https", Relay: true},
		{URI: privateHTTP, Protocol: "http", Local: true},
		{URI: remoteHTTPS, Protocol: "https"},
		{URI: localHTTPS, Protocol: "https", Local: true},
	}

	// tests lists each case: the hosts that are down, whether the server requires https, and
	// what Reach should choose.
	tests := []struct {
		// name names the case.
		name string
		// want is the chosen address, or "" for none.
		want string
		// wantErr is the failure, or nil.
		wantErr error
		// down lists the hosts that fail to connect.
		down []string
		// required reports a server that requires https.
		required bool
	}{
		{name: "local https wins", want: localHTTPS, wantErr: nil, down: nil, required: false},
		{
			name: "remote https next", want: remoteHTTPS, wantErr: nil,
			down: []string{"192-168-1-5.abc123.plex.direct:32400"}, required: false,
		},
		{
			name: "the relay beats private http", want: relayHTTPS, wantErr: nil,
			down:     []string{"192-168-1-5.abc123.plex.direct:32400", "203-0-113-7.abc123.plex.direct:32400"},
			required: false,
		},
		{
			name: "private http once https is down", want: privateHTTP, wantErr: nil,
			down: []string{
				"192-168-1-5.abc123.plex.direct:32400", "203-0-113-7.abc123.plex.direct:32400",
				"198-51-100-9.abc123.plex.direct:8443",
			},
			required: false,
		},
		{
			name: "no http when https is required", want: "", wantErr: ErrUnreachable,
			down: []string{
				"192-168-1-5.abc123.plex.direct:32400", "203-0-113-7.abc123.plex.direct:32400",
				"198-51-100-9.abc123.plex.direct:8443",
			},
			required: true,
		},
		{
			name: "nothing safe answers", want: "", wantErr: ErrInsecure,
			down: []string{
				"192-168-1-5.abc123.plex.direct:32400", "203-0-113-7.abc123.plex.direct:32400",
				"192.168.1.5:32400", "198-51-100-9.abc123.plex.direct:8443",
			},
			required: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := newRecorder(test.down...)
			server := Resource{
				Name: "Den", ClientIdentifier: testMachine, AccessToken: testServerToken,
				Connections: slices.Clone(all), HTTPSRequired: flexBool(test.required),
			}

			best, err := Reach(t.Context(), rec.client(), testClient, &server)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				require.ErrorIs(t, err, ErrUnreachable)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, test.want, best)

			requests := rec.sent()
			assertNoPlainPublicToken(t, requests)

			for _, req := range requests {
				assert.NotEqual(t, "203.0.113.7:32400", req.url.Host, "the public http address is never tried")
				assert.NotEqual(t, "plex.example.com:32400", req.url.Host, "the http host name is never tried")
				assert.NotEqual(t, "198.51.100.9:8443", req.url.Host, "the http relay is never tried")

				if test.required {
					assert.Equal(t, schemeHTTPS, req.url.Scheme, "a server that requires https gets no http")
				}
			}
		})
	}
}

// TestCandidates covers the order and filtering of a server's connections as plex.tv lists
// them, decoded from its resources format. Https comes first, with local before remote and the
// relay last among them. Then comes private http for a server that allows it. Each rank keeps
// plex.tv's order, and nothing else is listed.
func TestCandidates(t *testing.T) {
	t.Parallel()

	const resource = `{"name":"Den","clientIdentifier":"machine-1","provides":"server","owned":true,
		"accessToken":"server-token-1","httpsRequired":false,"connections":[
		{"protocol":"http","address":"203.0.113.7","port":32400,"uri":"http://203.0.113.7:32400",
		 "local":false,"relay":false},
		{"protocol":"https","address":"198.51.100.9","port":8443,
		 "uri":"https://198-51-100-9.abc123.plex.direct:8443","local":false,"relay":true},
		{"protocol":"http","address":"10.0.0.5","port":32400,"uri":"http://10.0.0.5:32400","local":true,
		 "relay":false},
		{"protocol":"https","address":"203.0.113.7","port":32400,
		 "uri":"https://203-0-113-7.abc123.plex.direct:32400","local":false,"relay":false},
		{"protocol":"https","address":"10.0.0.5","port":32400,"uri":"https://10-0-0-5.abc123.plex.direct:32400",
		 "local":true,"relay":false},
		{"protocol":"http","address":"fd00::5","port":32400,"uri":"http://[fd00::5]:32400","local":true,
		 "relay":false},
		{"protocol":"https","address":"192.168.1.5","port":32400,
		 "uri":"https://192-168-1-5.abc123.plex.direct:32400","local":true,"relay":false},
		{"protocol":"http","address":"","port":32400,"uri":"http://den.local:32400","local":true,"relay":false},
		{"protocol":"https","address":"","port":0,"uri":"https://","local":true,"relay":false},
		{"protocol":"http","address":"","port":0,"uri":"%zz","local":true,"relay":false}]}`

	var server Resource

	require.NoError(t, json.Unmarshal([]byte(resource), &server))

	uris := func() []string {
		tried := candidates(&server)

		out := make([]string, 0, len(tried))
		for _, conn := range tried {
			out = append(out, conn.URI)
		}

		return out
	}

	assert.Equal(t, []string{
		"https://10-0-0-5.abc123.plex.direct:32400",
		"https://192-168-1-5.abc123.plex.direct:32400",
		"https://203-0-113-7.abc123.plex.direct:32400",
		"https://198-51-100-9.abc123.plex.direct:8443",
		"http://10.0.0.5:32400",
		"http://[fd00::5]:32400",
	}, uris())

	server.HTTPSRequired = true

	assert.Equal(t, []string{
		"https://10-0-0-5.abc123.plex.direct:32400",
		"https://192-168-1-5.abc123.plex.direct:32400",
		"https://203-0-113-7.abc123.plex.direct:32400",
		"https://198-51-100-9.abc123.plex.direct:8443",
	}, uris(), "a server that requires https gets no plain http")
}

// TestRankOf covers the rank of each kind of connection, decided by its address's scheme and
// host rather than its protocol field.
func TestRankOf(t *testing.T) {
	t.Parallel()

	allows := &Resource{HTTPSRequired: false}
	requires := &Resource{HTTPSRequired: true}

	// tests lists each connection, the server it belongs to, and its rank.
	tests := []struct {
		// server is the server.
		server *Resource
		// name names the case.
		name string
		// conn is the connection.
		conn Connection
		// want is the rank.
		want int
	}{
		{server: allows, name: "local https", conn: Connection{URI: "https://10-0-0-5.x.plex.direct:32400", Local: true}, want: rankLocal},
		{server: allows, name: "remote https", conn: Connection{URI: "https://203-0-113-7.x.plex.direct:32400"}, want: rankSecure},
		{server: allows, name: "private http", conn: Connection{URI: "http://192.168.1.5:32400", Local: true}, want: rankPlain},
		{server: allows, name: "remote private http", conn: Connection{URI: "http://172.16.0.5:32400"}, want: rankPlain},
		{server: allows, name: "loopback http", conn: Connection{URI: "http://127.0.0.1:32400"}, want: rankPlain},
		{server: allows, name: "link-local http", conn: Connection{URI: "http://169.254.1.5:32400"}, want: rankPlain},
		{server: allows, name: "tailscale http", conn: Connection{URI: "http://100.101.102.103:32400"}, want: rankPlain},
		{server: allows, name: "past tailscale http", conn: Connection{URI: "http://100.128.0.1:32400"}, want: rankNever},
		{server: allows, name: "https relay", conn: Connection{URI: "https://1-2-3-4.x.plex.direct:8443", Relay: true}, want: rankRelay},
		{server: allows, name: "local https relay", conn: Connection{URI: "https://r.plex.direct:8443", Local: true, Relay: true}, want: rankRelay},
		{server: allows, name: "public http", conn: Connection{URI: "http://203.0.113.7:32400"}, want: rankNever},
		{server: allows, name: "public http marked local", conn: Connection{URI: "http://203.0.113.7:32400", Local: true}, want: rankNever},
		{server: allows, name: "http host name", conn: Connection{URI: "http://den.local:32400", Local: true}, want: rankNever},
		{server: allows, name: "http relay", conn: Connection{URI: "http://10.0.0.5:8443", Relay: true}, want: rankNever},
		{server: allows, name: "http claiming https", conn: Connection{URI: "http://203.0.113.7:32400", Protocol: "https"}, want: rankNever},
		{server: requires, name: "private http, https required", conn: Connection{URI: "http://192.168.1.5:32400"}, want: rankNever},
		{server: requires, name: "local https, https required", conn: Connection{URI: "https://a.plex.direct", Local: true}, want: rankLocal},
		{server: allows, name: "ftp", conn: Connection{URI: "ftp://den"}, want: rankNever},
		{server: allows, name: "no host", conn: Connection{URI: "https://"}, want: rankNever},
		{server: allows, name: "no address", conn: Connection{URI: "%zz"}, want: rankNever},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, rankOf(test.server, &test.conn))
		})
	}
}
