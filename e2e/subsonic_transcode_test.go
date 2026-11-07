// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// TestSubsonicTranscode covers the fake's transcodes from a time offset through gofi's own
// Subsonic client:
//   - the server lists the transcodeOffset extension.
//   - a song is a WAV file until ServeFLAC, then a FLAC file.
//   - a transcode from 300 seconds into a song of 5:21 sends MP3 for the 21 seconds left, and
//     its offset is recorded.
func TestSubsonicTranscode(t *testing.T) {
	t.Parallel()

	server := NewSubsonic(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	client := fakeClient(t, server)

	extensions, err := client.Extensions(t.Context())
	require.NoError(t, err)
	assert.Contains(t, extensions, "transcodeOffset")

	kind, _ := readStream(t, func(ctx context.Context) (*http.Response, error) {
		return client.FileRange(ctx, "so-0-0", 0, -1)
	})
	assert.Equal(t, wavType, kind)

	server.ServeFLAC()

	kind, body := readStream(t, func(ctx context.Context) (*http.Response, error) {
		return client.FileRange(ctx, "so-0-0", 0, -1)
	})
	assert.Equal(t, fixture.FLACType, kind)
	assert.Equal(t, fixture.FLACFile(5*time.Minute+21*time.Second), body)

	kind, body = readStream(t, func(ctx context.Context) (*http.Response, error) {
		return client.StreamAt(ctx, "so-0-0", 300, 0)
	})
	assert.Equal(t, fixture.MPEGType, kind)
	assert.Equal(t, fixture.Silence(21*time.Second), body)
	assert.Equal(t, []int{300}, server.Transcodes())
}

// readStream sends a stream call, and reads the whole of its response and closes it.
//
// Parameters:
//   - t: the test.
//   - call: sends the call.
//
// Returns:
//   - string: the response's media type.
//   - []byte: its body.
func readStream(t *testing.T, call func(ctx context.Context) (*http.Response, error)) (string, []byte) {
	t.Helper()

	resp, err := call(t.Context())
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.Header.Get("Content-Type"), body
}
