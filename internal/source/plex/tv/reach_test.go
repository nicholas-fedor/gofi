// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// Fake Plex values.
const (
	// testClient is gofi's client identifier in the tests.
	testClient = "gofi-client-1"
	// testServerToken is the server's access token.
	testServerToken = "server-token-1"
	// testMachine is the server's machine identifier, which a [plextest.Recorder] answers with.
	testMachine = plextest.Machine
)

// identityHandler answers /identity as a server with machine.
//
// Parameters:
//   - machine: the machine identifier it reports.
//
// Returns:
//   - [http.Handler]: the handler.
func identityHandler(machine string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + machine + `"}}`))
	})
}

// identityServer answers /identity as a server with machine, over plain http on loopback.
//
// Parameters:
//   - t: the test.
//   - machine: the machine identifier it reports.
//
// Returns:
//   - string: the server's address.
func identityServer(t *testing.T, machine string) string {
	t.Helper()

	server := httptest.NewServer(identityHandler(machine))
	t.Cleanup(server.Close)

	return server.URL
}

// TestReach covers:
//   - The https relay chosen over plain http on loopback while it answers.
//   - The best answering connection chosen over a better one that is down or an impostor, once the
//     relay is gone.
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

	best, err := bestAddress(ctx, client, testClient, &server)
	require.NoError(t, err)
	assert.Equal(t, relay.URL, best, "the https relay beats plain http")

	server.Connections = server.Connections[1:]
	best, err = bestAddress(ctx, client, testClient, &server)
	require.NoError(t, err)
	assert.Equal(t, ok, best, "the closed port and the impostor are passed over")

	server.Connections = server.Connections[:2]
	_, err = bestAddress(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)
	require.NotErrorIs(t, err, pms.ErrInsecure, "no connection was left out")

	server.Connections = []Connection{{URI: "ftp://den", Protocol: "ftp"}}
	_, err = bestAddress(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)
	require.NotErrorIs(t, err, pms.ErrInsecure, "ftp is not plain http")
}

// TestReachSendsNoTokenOverPublicHTTP covers the token being sent only over the connections allowed
// to have it.
//
// Those are every https one and the private http one. It is never sent to the public http ones, the
// http relay, or the http host name.
//
// For a server that requires https, it is not sent to private http either. Local https is chosen
// over everything, and the https relay over private http. Private http is chosen once every https
// connection is down.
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

	// tests lists each case with the hosts that are down, whether the server requires https, and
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
			name: "nothing safe answers", want: "", wantErr: pms.ErrInsecure,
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

			rec := plextest.NewRecorder(test.down...)
			server := Resource{
				Name: "Den", ClientIdentifier: testMachine, AccessToken: testServerToken,
				Connections: slices.Clone(all), HTTPSRequired: flexBool(test.required),
			}

			best, err := bestAddress(t.Context(), rec.Client(), testClient, &server)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				require.ErrorIs(t, err, ErrUnreachable)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, test.want, best)

			requests := rec.Sent()
			plextest.AssertNoPlainPublicToken(t, requests)

			for _, req := range requests {
				assert.NotEqual(t, "203.0.113.7:32400", req.URL.Host, "the public http address is never tried")
				assert.NotEqual(t, "plex.example.com:32400", req.URL.Host, "the http host name is never tried")
				assert.NotEqual(t, "198.51.100.9:8443", req.URL.Host, "the http relay is never tried")

				if test.required {
					assert.Equal(t, pms.SchemeHTTPS, req.URL.Scheme, "a server that requires https gets no http")
				}
			}
		})
	}
}

// TestCandidates covers the order and filtering of a server's connections as plex.tv lists them,
// decoded from its resources format.
//
// Connections over https come first, with local before remote and the relay last among them. Then
// comes private http for a server that allows it, with each rank in plex.tv's order. The other
// connections are left out.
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

// TestRankOf covers the rank of each kind of connection, decided by its address's scheme and host
// rather than its protocol field.
func TestRankOf(t *testing.T) {
	t.Parallel()

	allows := &Resource{HTTPSRequired: false}
	requires := &Resource{HTTPSRequired: true}

	// tests lists each connection, the server it belongs to, and its rank.
	tests := []struct {
		// server is the server the connection leads to.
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

// TestErrorsSignIn covers which of Plex's failures a new sign-in fixes.
//
// It fixes a token that renewing could not fix and an address the token may not travel to. It does
// not fix a request refused for its token, which still works, an unreachable server, a missing
// item, or a response that is not Plex's.
func TestErrorsSignIn(t *testing.T) {
	t.Parallel()

	for err, signIn := range map[error]bool{
		pms.ErrExpired: true, pms.ErrInsecure: true, pms.ErrForbidden: false, ErrUnreachable: false,
		pms.ErrNotFound: false, pms.ErrBadResponse: false,
	} {
		assert.Equal(t, signIn, errors.Is(fmt.Errorf("sections: %w", err), source.ErrSignIn), "%v", err)
	}
}
