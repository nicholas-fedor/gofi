// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"iter"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// boxReader reads the boxes of an MP4 file.
type boxReader struct {
	// src is the file.
	src *watchedFile
	// left is how many more box headers it reads.
	left int
}

// maxBoxes is the most box headers read of one file, far above the boxes and items in front of the last item.
const maxBoxes = 10_000

// metaType is the type of the metadata box, which starts with its version and flags.
const metaType = "meta"

// itemPath is the boxes of the movie box that the tag items lie in, from the outside in.
var itemPath = []string{"udta", metaType, "ilst"}

// mp4Fields reads the tag items of an MP4 file. Of items with the same meaning, the first one counts.
//
// Parameters:
//   - src: the file.
//   - found: takes the tags.
func mp4Fields(src *watchedFile, found fields) {
	for item := range items(src) {
		field, ok := itemFields[item.Type]
		if !ok && item.Type != freeformItem || item.Size() > maxText {
			continue
		}

		body := src.readAt(item.Start, make([]byte, item.Size()))

		if item.Type == freeformItem {
			found.addGain(freeform(body))
		} else {
			found.add(field.name, firstValue(body, field.decode))
		}
	}
}

// mp4Cover reads the pictures of an MP4 file, up to the first cover item that has one.
//
// Parameters:
//   - src: the file.
//   - choice: takes the pictures.
func mp4Cover(src *watchedFile, choice *coverChoice) {
	for item := range items(src) {
		if item.Type != coverItem || item.Size() > maxCover {
			continue
		}

		for kind, data := range values(src.readAt(item.Start, make([]byte, item.Size()))) {
			choice.add(metadata.PictureOther, Picture{MediaType: pictureType(kind), Data: data})
		}

		if choice.cover.Data != nil {
			return
		}
	}
}

// items yields the tag items of an MP4 file, up to the first malformed one. It reads nothing after them.
//
// Parameters:
//   - src: the file.
//
// Returns:
//   - [iter.Seq][mp4.Box]: the items, whose boxes lie within the file.
func items(src *watchedFile) iter.Seq[mp4.Box] {
	reader := boxReader{src: src, left: maxBoxes}

	// A file has one movie box. The fragments of a long file can follow it.
	movie, _ := reader.find(mp4.Box{Type: "", Start: 0, End: src.size()}, "moov")
	list, _ := reader.find(movie, itemPath...)

	// Some files have the metadata box in the movie box itself.
	if list.Size() == 0 {
		list, _ = reader.find(movie, itemPath[1:]...)
	}

	return reader.children(list)
}

// children yields the boxes inside a box, up to the first malformed one.
//
// Parameters:
//   - parent: the box.
//
// Returns:
//   - [iter.Seq][mp4.Box]: the boxes.
func (r *boxReader) children(parent mp4.Box) iter.Seq[mp4.Box] {
	return func(yield func(mp4.Box) bool) {
		head := make([]byte, mp4.HeaderSize) //nolint:makezero // Filled by io.ReadFull, not append.

		for pos := parent.Start; pos < parent.End && r.left > 0; {
			r.left--

			found, ok := mp4.ParseBox(r.src.readAt(pos, head), pos, parent.End)
			if !ok || !yield(found) {
				return
			}

			pos = found.End
		}
	}
}

// find finds the first box that lies at a path inside a box. It goes no deeper than the path, whatever the
// boxes hold.
//
// Parameters:
//   - parent: the box to look in.
//   - path: the types of the boxes from the outside in.
//
// Returns:
//   - mp4.Box: the box, or an empty box when there is none.
//   - bool: whether there is one.
func (r *boxReader) find(parent mp4.Box, path ...string) (mp4.Box, bool) {
	if len(path) == 0 {
		return parent, true
	}

	for next := range r.children(parent) {
		if next.Type != path[0] {
			continue
		}

		if next.Type == metaType {
			next.Start += r.versionSize(next)
		}

		found, ok := r.find(next, path[1:]...)
		if ok {
			return found, true
		}
	}

	return mp4.Box{}, false
}

// versionSize returns the size of the version in front of the boxes of a metadata box, which QuickTime leaves
// out.
//
// Parameters:
//   - meta: the metadata box.
//
// Returns:
//   - int64: the size, or 0 without a version.
func (r *boxReader) versionSize(meta mp4.Box) int64 {
	head := r.src.readAt(meta.Start, make([]byte, mp4.HeaderSize))

	// The handler box comes first. Its type is in place only without a version in front of it.
	if mp4.TypeOf(head) == "hdlr" {
		return 0
	}

	return versionSize
}
