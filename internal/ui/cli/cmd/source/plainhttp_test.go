// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
)

// reroute is a transport that sends every request to one test server, whatever its address.
// So an add can name a public host without leaving the machine.
type reroute struct {
	// to is the test server's address.
	to *url.URL
	// next sends the rerouted request.
	next http.RoundTripper
}

// failingWriter refuses every write.
type failingWriter struct{}

// errWrite stands in for output that cannot be written.
var errWrite = errors.New("closed")

// RoundTrip sends the request to the test server.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the test server's answer.
//   - error: the transport failure.
func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	rerouted := req.Clone(req.Context())
	rerouted.URL.Scheme, rerouted.URL.Host, rerouted.Host = r.to.Scheme, r.to.Host, r.to.Host

	return r.next.RoundTrip(rerouted)
}

// Write refuses the write.
//
// Returns:
//   - int: always 0.
//   - error: always the failure of output that cannot be written.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// rerouted returns an HTTP client that sends every request to server.
//
// Parameters:
//   - t: the test.
//   - server: the test server's address.
//
// Returns:
//   - *http.Client: the client.
func rerouted(t *testing.T, server string) *http.Client {
	t.Helper()

	to, err := url.Parse(server)
	require.NoError(t, err)

	return &http.Client{Transport: reroute{to: to, next: http.DefaultTransport}, CheckRedirect: nil, Jar: nil, Timeout: 0}
}

// TestWarnPlain covers the warning showing for plain http to a public address or name. It does
// not show for https, a private address or a local name. A write failure is reported.
func TestWarnPlain(t *testing.T) {
	t.Parallel()

	for rawURL, want := range map[string]string{
		"http://music.example.com:4533": plainWarning,
		"http://203.0.113.7:8096":       plainWarning,
		"https://music.example.com":     "",
		"http://192.168.1.5:4533":       "",
		"http://nas.local:8096":         "",
	} {
		var out bytes.Buffer

		require.NoError(t, warnPlain(&out, rawURL))
		assert.Equal(t, want, out.String(), rawURL)
	}

	require.ErrorIs(t, warnPlain(failingWriter{}, "http://music.example.com"), errWrite)
	require.NoError(t, warnPlain(failingWriter{}, "https://music.example.com"))
}

// TestAddWarnsAboutPlainHTTP covers adding a Subsonic and a Jellyfin server at plain http on a
// public name. The warning comes before the login, on one line. The add still works, since some
// servers have no TLS.
func TestAddWarnsAboutPlainHTTP(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	sess, _, opts := fixture(t, password, password)

	var out bytes.Buffer

	opts.HTTP = rerouted(t, navidrome(t).URL)
	require.NoError(t, addSubsonic(ctx, &out, sess, "home", "http://music.example.com:4533",
		sourceflags.AddFlags{User: "nick", APIKey: false}, opts))
	assert.Equal(t, plainWarning+"Added home (Navidrome 0.53.3).\n", out.String())

	out.Reset()

	opts.HTTP = rerouted(t, fakeJellyfin(t, true).URL)
	require.NoError(t, addJellyfin(ctx, &out, sess, "den", "http://jellyfin.example.com:8096", nickLogin(), opts))
	assert.Equal(t, plainWarning+"Added den (Jellyfin 10.11.0).\n", out.String())

	require.ErrorIs(t, addSubsonic(ctx, failingWriter{}, sess, "again", "http://music.example.com",
		sourceflags.AddFlags{User: "nick", APIKey: false}, opts), errWrite, "a warning that cannot be shown stops the add")
	require.ErrorIs(t, addJellyfin(ctx, failingWriter{}, sess, "again", "http://jellyfin.example.com",
		nickLogin(), opts), errWrite)
}
