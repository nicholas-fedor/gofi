// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/internal/cause"
)

// testVideo is the ID of the fixtures' first video.
const testVideo = "fakeVideo01"

// fixture reads an answer of testdata, whose fields are those YouTube sends.
//
// Parameters:
//   - t: the test.
//   - name: the file name, such as search.json.
//
// Returns:
//   - json.RawMessage: the answer.
func fixture(t *testing.T, name string) json.RawMessage {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return data
}

// newTestClient returns a client of a fake API.
//
// Parameters:
//   - t: the test.
//   - answer: returns the answer to a request, or nil to refuse it.
//
// Returns:
//   - *Client: the client.
//   - *youtubetest.API: the fake, which records the requests.
func newTestClient(t *testing.T, answer func(asked *youtubetest.Request) any) (*Client, *youtubetest.API) {
	t.Helper()

	api := youtubetest.NewAPI(t, answer)

	return NewClient(&http.Client{}, api.URL()), api
}

// refuseAll refuses every request.
//
// Returns:
//   - any: nil.
func refuseAll(*youtubetest.Request) any {
	return nil
}

// TestPostHeaders covers what a request sends. Its headers have the app and the viewer's ID, and no
// cookie. It asks for JSON without spaces.
func TestPostHeaders(t *testing.T) {
	t.Parallel()

	var (
		sent http.Header
		uri  string
	)

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		sent, uri = req.Header.Clone(), req.URL.RequestURI()

		_, _ = resp.Write([]byte("{}"))
	}))
	defer server.Close()

	from := headset

	from.Visitor = "fake-visitor"

	var into visitorAnswer

	require.NoError(t, NewClient(server.Client(), server.URL).post(t.Context(), &from, endpointPlayer, &request{}, &into))

	assert.Equal(t, "/youtubei/v1/player?prettyPrint=false", uri)
	assert.Equal(t, headset.agent, sent.Get("User-Agent"))
	assert.Equal(t, "101", sent.Get("X-Youtube-Client-Name"))
	assert.Equal(t, headset.Version, sent.Get("X-Youtube-Client-Version"))
	assert.Equal(t, "fake-visitor", sent.Get("X-Goog-Visitor-Id"))
	assert.Empty(t, sent.Get("Cookie"))
}

// TestPostFailures covers the requests that get no answer gofi reads. A failing server matches its cause,
// a refusal of gofi's request matches none, and an address in the answer is in no error.
func TestPostFailures(t *testing.T) {
	t.Parallel()

	const signed = "https://rr1---sn-fake.googlevideo.com/videoplayback?sig=secret"

	for name, tt := range map[string]struct {
		body   string
		status int
		want   cause.Kind
	}{
		"refused":       {body: signed, status: http.StatusForbidden, want: cause.Unknown},
		"broken":        {body: signed, status: http.StatusBadGateway, want: cause.ServerError},
		"no JSON":       {body: "<html>" + signed, status: http.StatusOK, want: cause.Unknown},
		"another shape": {body: `{"responseContext":"` + signed + `"}`, status: http.StatusOK, want: cause.Unknown},
		"too many values": {
			body: `{"x":[` + strings.Repeat("{},", maxValues) + `{}]}`, status: http.StatusOK, want: cause.Unknown,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, _ *http.Request) {
				resp.WriteHeader(tt.status)

				_, _ = resp.Write([]byte(tt.body))
			}))
			defer server.Close()

			_, err := NewClient(server.Client(), server.URL).visitorID(t.Context())
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "secret")
			assert.Equal(t, tt.want, cause.Of(err))
		})
	}
}

// TestClientPinned covers a server that sends the client elsewhere, which it does not follow.
func TestClientPinned(t *testing.T) {
	t.Parallel()

	other := youtubetest.NewAPI(t, refuseAll)

	server := httptest.NewServer(http.RedirectHandler(other.URL()+youtubetest.APIPath+"search", http.StatusTemporaryRedirect))
	defer server.Close()

	_, err := NewClient(server.Client(), server.URL).SearchVideos(t.Context(), "night drive", 10)
	require.Error(t, err)
	assert.Empty(t, other.Requests())
}

// TestClientCanceled covers a caller that stops waiting, whose failure matches its context's.
func TestClientCanceled(t *testing.T) {
	t.Parallel()

	client, _ := newTestClient(t, refuseAll)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := client.SearchVideos(ctx, "night drive", 10)
	require.ErrorIs(t, err, context.Canceled)
}

// TestVisitorID covers the viewer's ID. The client asks for it once and sends it from then on, as the
// one app that needs it.
func TestVisitorID(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, func(asked *youtubetest.Request) any {
		if asked.Endpoint == youtubetest.EndpointPlayer {
			return youtubetest.PlayerPage(&youtubetest.Video{ID: asked.VideoID, Title: "Night Drive"})
		}

		return nil
	})

	for range 2 {
		_, err := client.Video(t.Context(), testVideo)
		require.NoError(t, err)
	}

	assert.Equal(t, "fake-visitor", client.visitor)

	for _, asked := range api.Requests() {
		if asked.Context.Client.Name == youtubetest.OpusApp {
			assert.Equal(t, "fake-visitor", asked.Context.Client.Visitor)
		} else {
			assert.Empty(t, asked.Context.Client.Visitor)
		}
	}

	nameless, _ := newTestClient(t, func(*youtubetest.Request) any { return map[string]any{} })

	_, err := nameless.visitorID(t.Context())
	require.ErrorIs(t, err, errUnreadable)
}
