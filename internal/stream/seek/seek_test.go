// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// errTranscode is what the transcode of TestOpenAt fails with when a case has it fail.
var errTranscode = errors.New("transcode refused")

// TestOpenAt covers opening a file partway through, with a transcode for the files byte ranges
// cannot open:
//   - a WAV file opens by byte ranges, and nothing is transcoded.
//   - a file that byte ranges cannot open is transcoded from the offset, and its stream or its
//     failure is what OpenAt returns.
//   - a server that sends no byte ranges is not seekable.
//   - any other failure is wrapped with the offset.
func TestOpenAt(t *testing.T) {
	t.Parallel()

	wav, _ := makeWAV(4 * wavRate)
	transcoded := &audio.Stream{
		Body: io.NopCloser(strings.NewReader("")), Redial: nil, Live: nil, Codec: audio.CodecMP3, Path: "",
		Start: 2 * time.Second, Length: 0,
	}

	tests := []struct {
		// fake serves the file.
		fake *fakeFile
		// transcodeErr is what the transcode fails with, or nil for the transcoded stream.
		transcodeErr error
		// want is the stream OpenAt returns, or nil to check only the codec and the start.
		want *audio.Stream
		// wantErr lists the errors the failure wraps, or is nil for none.
		wantErr []error
		// name names the case.
		name string
		// wantMessage is the failure's text, or "" for no failure.
		wantMessage string
		// wantCodec is the codec of the stream, for a stream opened by byte ranges.
		wantCodec audio.Codec
		// transcodes reports whether the transcode is asked.
		transcodes bool
	}{
		{
			name: "byte ranges", fake: &fakeFile{contentType: "audio/wav", data: wav},
			wantCodec: audio.CodecWAV,
		},
		{
			name: "transcoded", fake: &fakeFile{contentType: "audio/ogg", data: []byte("OggS\x00\x02rest of the page")},
			want: transcoded, transcodes: true,
		},
		{
			name: "transcode fails", fake: &fakeFile{contentType: "audio/ogg", data: []byte("OggS\x00\x02rest")},
			transcodeErr: errTranscode, transcodes: true, wantErr: []error{errTranscode},
			wantMessage: errTranscode.Error(),
		},
		{
			name: "no ranges", fake: &fakeFile{contentType: "audio/wav", data: wav, whole: true},
			wantErr:     []error{audio.ErrNotSeekable, httpx.ErrNoRanges},
			wantMessage: "track is not seekable: fetch header: the server does not send byte ranges: HTTP 200",
		},
		{
			name: "fetch fails", fake: &fakeFile{contentType: "audio/wav", data: nil},
			wantErr: []error{errUnsatisfiable}, wantMessage: "open at 2s: fetch header: range not satisfiable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			asked := []time.Duration(nil)
			transcode := func(_ context.Context, offset time.Duration) (*audio.Stream, error) {
				asked = append(asked, offset)
				if tt.transcodeErr != nil {
					return nil, tt.transcodeErr
				}

				return transcoded, nil
			}

			stream, err := OpenAt(t.Context(), tt.fake, 2*time.Second, transcode)

			if tt.transcodes {
				assert.Equal(t, []time.Duration{2 * time.Second}, asked, "the transcode starts at the offset")
			} else {
				assert.Empty(t, asked, "nothing is transcoded")
			}

			if tt.wantErr != nil {
				for _, want := range tt.wantErr {
					require.ErrorIs(t, err, want)
				}

				assert.Nil(t, stream)

				if tt.wantMessage != "" {
					require.EqualError(t, err, tt.wantMessage)
				}

				return
			}

			require.NoError(t, err)

			if tt.want != nil {
				assert.Same(t, tt.want, stream)

				return
			}

			t.Cleanup(func() { _ = stream.Body.Close() })

			assert.Equal(t, tt.wantCodec, stream.Codec)
			assert.Equal(t, 2*time.Second, stream.Start)
		})
	}
}

// TestOpenNotSeekable covers the failures that keep a file from opening partway through by byte
// ranges. A file byte ranges cannot splice and a server that sends no ranges are not seekable,
// and each still matches its own failure. A failed fetch is no such failure.
func TestOpenNotSeekable(t *testing.T) {
	t.Parallel()

	wav, _ := makeWAV(wavRate)

	tests := []struct {
		// fake serves the file.
		fake *fakeFile
		// want is the failure the open matches beside audio.ErrNotSeekable, or the failure it
		// matches alone.
		want error
		// name names the case.
		name string
		// seekable reports whether the failure is not audio.ErrNotSeekable.
		seekable bool
	}{
		{
			name: "unspliceable", fake: &fakeFile{contentType: "audio/ogg", data: []byte("OggS\x00\x02rest")},
			want: ErrUnspliceable, seekable: false,
		},
		{
			name: "no ranges", fake: &fakeFile{contentType: "audio/wav", data: wav, whole: true},
			want: httpx.ErrNoRanges, seekable: false,
		},
		{name: "fetch fails", fake: &fakeFile{contentType: "audio/wav", data: nil}, want: errUnsatisfiable, seekable: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stream, err := Open(t.Context(), tt.fake, time.Second)
			require.ErrorIs(t, err, tt.want)
			assert.Nil(t, stream)

			if tt.seekable {
				require.NotErrorIs(t, err, audio.ErrNotSeekable)

				return
			}

			require.ErrorIs(t, err, audio.ErrNotSeekable)
		})
	}
}
