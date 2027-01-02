// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// artArtist is the album artist of each album indexed for the tests of cover art.
const artArtist = "Art"

// newArtLibrary copies the cover art fixtures to a temporary folder and indexes them as albums
// by the artist Art:
//   - Embedded holds the FLAC with a PNG picture.
//   - MP3 holds the MP3 with a JPEG picture.
//   - Folder holds a FLAC beside Front.JPG.
//   - None holds a FLAC with no cover anywhere.
//   - Missing holds a track whose file and folder are gone.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Catalog: the catalog of the indexed albums.
//   - string: the root of the copied fixtures.
func newArtLibrary(t *testing.T) (*Catalog, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "art")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("..", "testdata", "art"))))

	db := newStore(t)
	row := func(album, path string, trackNo int) indexRow {
		return indexRow{
			path: filepath.Join(root, path), title: filepath.Base(path), artist: artArtist, album: album,
			albumArtist: artArtist, discNo: 1, trackNo: trackNo,
		}
	}

	insertRows(t, db, []indexRow{
		row("Embedded", filepath.Join("Embedded", "01 Picture.flac"), 1),
		row("MP3", filepath.Join("Embedded", "02 Picture.mp3"), 1),
		row("Folder", filepath.Join("Folder", "01 Plain.flac"), 1),
		row("None", filepath.Join("None", "01 Plain.flac"), 1),
		row("Missing", filepath.Join("Missing", "01 Gone.flac"), 1),
	})

	return NewCatalog(db, testKey), root
}

// readArt fetches an album's cover and reads it whole.
//
// Parameters:
//   - t: the test.
//   - catalog: the catalog.
//   - album: the album's title, by the artist Art.
//
// Returns:
//   - []byte: the image.
//   - string: its media type.
func readArt(t *testing.T, catalog *Catalog, album string) ([]byte, string) {
	t.Helper()

	body, mediaType, err := catalog.Art(t.Context(), local.AlbumRef(artArtist, album))
	require.NoError(t, err)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())

	return data, mediaType
}

// TestArtEmbedded covers the picture in a FLAC's PICTURE block and in an MP3's APIC frame,
// each with the media type its tag names.
func TestArtEmbedded(t *testing.T) {
	t.Parallel()

	catalog, _ := newArtLibrary(t)

	// tests lists each album with an embedded picture and how to decode it.
	tests := []struct {
		// decode decodes the picture.
		decode func(r io.Reader) (image.Image, error)
		// album is the album's title.
		album string
		// wantType is the picture's media type.
		wantType string
	}{
		{album: "Embedded", wantType: "image/png", decode: png.Decode},
		{album: "MP3", wantType: "image/jpeg", decode: jpeg.Decode},
	}

	for _, tt := range tests {
		t.Run(tt.album, func(t *testing.T) {
			t.Parallel()

			data, mediaType := readArt(t, catalog, tt.album)
			assert.Equal(t, tt.wantType, mediaType)

			img, err := tt.decode(bytes.NewReader(data))
			require.NoError(t, err)
			assert.Equal(t, image.Rect(0, 0, 8, 8), img.Bounds())
		})
	}
}

// TestArtFolder covers a track without a picture beside an image whose name is in upper case.
func TestArtFolder(t *testing.T) {
	t.Parallel()

	catalog, root := newArtLibrary(t)

	body, mediaType, err := catalog.Art(t.Context(), local.AlbumRef(artArtist, "Folder"))
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	assert.IsType(t, (*os.File)(nil), body, "a folder image streams from its file")
	assert.Equal(t, "image/jpeg", mediaType)

	data, err := io.ReadAll(body)
	require.NoError(t, err)

	want, err := os.ReadFile(filepath.Join(root, "Folder", "Front.JPG"))
	require.NoError(t, err)
	assert.Equal(t, want, data)
}

// TestArtLaterTrack covers the albums whose first track has no cover:
//   - a later track in the same folder has a picture.
//   - the folder of the second disc has an image.
//   - a picture is found in track 25 but not in track 26.
func TestArtLaterTrack(t *testing.T) {
	t.Parallel()

	art := filepath.Join("..", "testdata", "art")
	plain := filepath.Join(art, "None", "01 Plain.flac")
	pictured := filepath.Join(art, "Embedded", "01 Picture.flac")
	front := filepath.Join(art, "Folder", "Front.JPG")

	// tests lists each album's files in track order and the media type of the cover found.
	tests := []struct {
		// name names the case.
		name string
		// wantType is the cover's media type, or "" for an album without one.
		wantType string
		// tracks are the fixtures the tracks are copies of.
		tracks []string
		// images are the fixtures copied beside the last track.
		images []string
	}{
		{name: "picture", wantType: "image/png", tracks: []string{plain, plain, pictured}, images: nil},
		{name: "folder", wantType: "image/jpeg", tracks: []string{plain, plain}, images: []string{front}},
		{name: "last looked at", wantType: "image/png", tracks: append(slices.Repeat([]string{plain}, 24), pictured), images: nil},
		{name: "too far", wantType: "", tracks: append(slices.Repeat([]string{plain}, 25), pictured), images: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root, db := t.TempDir(), newStore(t)
			rows := make([]indexRow, 0, len(tt.tracks))

			for i, fixture := range tt.tracks {
				// Each track is in the folder of its own disc when the album has folder images.
				dir := root
				if tt.images != nil {
					dir = filepath.Join(root, fmt.Sprintf("CD%d", i+1))
				}

				path := filepath.Join(dir, fmt.Sprintf("%02d.flac", i+1))
				copyFixture(t, fixture, path)

				rows = append(rows, indexRow{
					path: path, title: "Track", artist: artArtist, album: "Album", albumArtist: artArtist,
					discNo: 1, trackNo: i + 1,
				})
			}

			for _, fixture := range tt.images {
				copyFixture(t, fixture, filepath.Join(filepath.Dir(rows[len(rows)-1].path), filepath.Base(fixture)))
			}

			insertRows(t, db, rows)
			catalog := NewCatalog(db, testKey)

			if tt.wantType == "" {
				_, _, err := catalog.Art(t.Context(), local.AlbumRef(artArtist, "Album"))
				require.ErrorIs(t, err, source.ErrNoArt)

				return
			}

			data, mediaType := readArt(t, catalog, "Album")
			assert.Equal(t, tt.wantType, mediaType)
			assert.NotEmpty(t, data)
		})
	}
}

// copyFixture copies a fixture to a path, whose folder it makes.
//
// Parameters:
//   - t: the test.
//   - fixture: the fixture's path.
//   - path: the copy's path.
func copyFixture(t *testing.T, fixture, path string) {
	t.Helper()

	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

// TestArtMissing covers the albums without a cover, which all match [source.ErrNoArt]:
//   - no picture and no folder image.
//   - an album that is not in the index.
//
// A malformed ref and an ended context are other failures.
func TestArtMissing(t *testing.T) {
	t.Parallel()

	catalog, _ := newArtLibrary(t)

	for _, album := range []string{"None", "Unknown"} {
		_, _, err := catalog.Art(t.Context(), local.AlbumRef(artArtist, album))
		require.ErrorIs(t, err, source.ErrNoArt, album)
	}

	_, _, err := catalog.Art(t.Context(), "no separator")
	require.ErrorIs(t, err, errBadAlbumRef)
	require.NotErrorIs(t, err, source.ErrNoArt)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, err = catalog.Art(ctx, local.AlbumRef(artArtist, "Embedded"))
	require.ErrorIs(t, err, context.Canceled)
}

// TestArtUnreadable covers the albums with a file that cannot be read. One without another cover
// fails with the reason and not with [source.ErrNoArt], which would be remembered:
//   - the only file and its folder are gone.
//   - the first file is gone, and the second has no picture.
//
// Another cover is still found, in the folder or in a later track.
func TestArtUnreadable(t *testing.T) {
	t.Parallel()

	catalog, _ := newArtLibrary(t)

	_, _, err := catalog.Art(t.Context(), local.AlbumRef(artArtist, "Missing"))
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.NotErrorIs(t, err, source.ErrNoArt)

	art := filepath.Join("..", "testdata", "art")

	// tests lists what each album has beside its first track, whose file is gone.
	tests := []struct {
		// name names the case.
		name string
		// fixture is copied into the album's folder.
		fixture string
		// file is the copy's name. The second track is the file 02.flac.
		file string
		// wantType is the cover's media type, or "" for a failure.
		wantType string
	}{
		{name: "nothing", fixture: filepath.Join("None", "01 Plain.flac"), file: "02.flac", wantType: ""},
		{name: "later track", fixture: filepath.Join("Embedded", "01 Picture.flac"), file: "02.flac", wantType: "image/png"},
		{name: "folder image", fixture: filepath.Join("Folder", "Front.JPG"), file: "Front.JPG", wantType: "image/jpeg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir, db := t.TempDir(), newStore(t)
			copyFixture(t, filepath.Join(art, tt.fixture), filepath.Join(dir, tt.file))

			row := func(file string, trackNo int) indexRow {
				return indexRow{
					path: filepath.Join(dir, file), title: "Track", artist: artArtist, album: "Album",
					albumArtist: artArtist, discNo: 1, trackNo: trackNo,
				}
			}

			insertRows(t, db, []indexRow{row("01.flac", 1), row("02.flac", 2)})
			catalog := NewCatalog(db, testKey)

			if tt.wantType == "" {
				_, _, artErr := catalog.Art(t.Context(), local.AlbumRef(artArtist, "Album"))
				require.ErrorIs(t, artErr, fs.ErrNotExist)
				require.NotErrorIs(t, artErr, source.ErrNoArt)

				return
			}

			data, mediaType := readArt(t, catalog, "Album")
			assert.Equal(t, tt.wantType, mediaType)
			assert.NotEmpty(t, data)
		})
	}
}

// TestFolderCover covers choosing the cover in a folder:
//   - cover before folder before front, in any case and with any image extension.
//   - skipping other names, other extensions, and folders named like images.
//   - a folder that cannot be read, which fails.
func TestFolderCover(t *testing.T) {
	t.Parallel()

	// tests lists each folder's files and directories and the image chosen.
	tests := []struct {
		// name names the case.
		name string
		// files are the regular files in the folder.
		files []string
		// dirs are the folders in the folder.
		dirs []string
		// want is the chosen file, or "" for none.
		want string
	}{
		{
			name:  "cover first",
			files: []string{"front.png", "Folder.jpg", "COVER.jpeg", "cover.txt"},
			dirs:  []string{"cover.jpg"}, want: "COVER.jpeg",
		},
		{name: "folder before front", files: []string{"front.gif", "folder.webp"}, dirs: nil, want: "folder.webp"},
		{name: "first by name", files: []string{"Front.png", "front.jpg"}, dirs: nil, want: "Front.png"},
		{name: "none", files: []string{"back.jpg", "booklet.pdf"}, dirs: []string{"front.png"}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()

			for _, name := range tt.files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600))
			}

			for _, name := range tt.dirs {
				require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o700))
			}

			path, err := folderCover(dir)
			require.NoError(t, err)

			if tt.want == "" {
				assert.Empty(t, path)

				return
			}

			assert.Equal(t, filepath.Join(dir, tt.want), path)
		})
	}

	_, err := folderCover(filepath.Join(t.TempDir(), "gone"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

// TestEmbeddedCover covers files without a picture. The tags of one have none, and the tags of
// another cannot be understood. A file that does not exist fails.
func TestEmbeddedCover(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		filepath.Join("..", "testdata", "art", "None", "01 Plain.flac"),
		filepath.Join("..", "scan", "testdata", "music", "Loose", "notes.txt"),
	} {
		data, _, err := embeddedCover(t.Context(), path)
		require.NoError(t, err, path)
		assert.Empty(t, data, path)
	}

	_, _, err := embeddedCover(t.Context(), filepath.Join("..", "testdata", "art", "gone.flac"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}
