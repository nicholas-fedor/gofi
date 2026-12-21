// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dhowden/tag"
)

// The FLAC and Ogg structures that hold pictures, and limits on what a check reads of them.
const (
	// flacMagic starts a FLAC file.
	flacMagic = "fLaC"
	// oggMagic starts an Ogg page.
	oggMagic = "OggS"
	// flacBlockHead is the size of a FLAC metadata block's header, which is a flag and type byte
	// and then a 24-bit length.
	flacBlockHead = 4
	// flacLastBlock flags the last metadata block.
	flacLastBlock = 0x80
	// flacTypeMask takes the block type out of its first byte.
	flacTypeMask = 0x7f
	// flacComments is the type of a Vorbis comment block.
	flacComments = 4
	// flacPicture is the type of a picture block.
	flacPicture = 6
	// maxBlocks is the most FLAC metadata blocks a check walks.
	maxBlocks = 1024
	// oggPageHead is the size of an Ogg page's fixed header, before its segment table.
	oggPageHead = 27
	// oggSegmentsAt is the offset of an Ogg page's segment count.
	oggSegmentsAt = 26
	// maxLacing is the lacing value of a segment that a packet continues past.
	maxLacing = 255
	// oggCommentPacket is the place of the comment header among a stream's packets.
	oggCommentPacket = 1
	// maxCommentPacket is the most of an Ogg stream's headers a check reads to reach its comments,
	// far past a comment header with cover art.
	maxCommentPacket = 32 << 20
	// pictureKey names the Vorbis comment that holds a picture block, in base64.
	pictureKey = "metadata_block_picture"
	// pictureFields counts the 32-bit fields of a picture block after its description and before
	// its data length. They are width, height, color depth, and colors used.
	pictureFields = 4
	// fieldSize is the size of one 32-bit field.
	fieldSize = 4
)

// errPictureTooLong is the failure of a file whose picture declares more bytes than hold it, which
// the tag reader would allocate whole.
var errPictureTooLong = errors.New("a picture declares more bytes than the file holds")

// commentMagics start the comment header of each Ogg codec whose comments the tag reader reads.
var commentMagics = []string{"\x03vorbis", "OpusTags"}

// Read reads a file's tags, once its pictures are checked.
//
// The tag reader allocates the length a FLAC or Vorbis picture block declares before it reads the
// picture, so a small file that declares gigabytes would take that much memory. A file whose
// picture declares more than its block holds is refused.
//
// Parameters:
//   - file: the file, at any offset.
//
// Returns:
//   - [tag.Metadata]: the tags.
//   - error: the failure of a picture that declares more bytes than the file holds, or the read
//     failure.
//
//nolint:ireturn // The tag reader returns its tags as an interface.
func Read(file io.ReadSeeker) (tag.Metadata, error) {
	_, err := file.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	err = checkPictures(file)
	if err != nil {
		return nil, err
	}

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	meta, err := tag.ReadFrom(file)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	return meta, nil
}

// checkPictures checks the pictures of a FLAC file or an Ogg stream from its start. Other files
// pass, since the tag reader reads no more of their pictures than the file contains.
//
// Parameters:
//   - src: the file, at its start.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkPictures(src io.Reader) error {
	magic := make([]byte, len(flacMagic)) //nolint:makezero // Filled by io.ReadFull, not append.

	_, err := io.ReadFull(src, magic)
	if err != nil {
		return pictureErr(err)
	}

	switch string(magic) {
	case flacMagic:
		return checkFLACPictures(src)
	case oggMagic:
		return checkOggPictures(io.MultiReader(bytes.NewReader(magic), src))
	default:
		return nil
	}
}

// checkFLACPictures walks a FLAC file's metadata blocks and checks its picture blocks and the
// picture its Vorbis comments hold.
//
// Parameters:
//   - src: the file, after its magic.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkFLACPictures(src io.Reader) error {
	head := make([]byte, flacBlockHead) //nolint:makezero // Filled by io.ReadFull, not append.

	for range maxBlocks {
		_, err := io.ReadFull(src, head)
		if err != nil {
			return pictureErr(err)
		}

		length := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
		typ := head[0] & flacTypeMask

		if typ != flacPicture && typ != flacComments {
			_, err = io.CopyN(io.Discard, src, int64(length))
		} else {
			err = checkFLACBlock(src, typ, length)
		}

		if err != nil || head[0]&flacLastBlock != 0 {
			return pictureErr(err)
		}
	}

	return nil
}

// checkFLACBlock checks a picture block or a Vorbis comment block.
//
// Parameters:
//   - src: the file, at the block's body.
//   - typ: the block's type.
//   - length: the block's length.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or the read
//     failure.
func checkFLACBlock(src io.Reader, typ byte, length int) error {
	block := make([]byte, length) //nolint:makezero // Filled by io.ReadFull, not append.

	_, err := io.ReadFull(src, block)
	if err != nil {
		return fmt.Errorf("read metadata block: %w", err)
	}

	if typ == flacPicture {
		return checkPicture(block)
	}

	return checkComments(block)
}

// checkOggPictures puts an Ogg stream's first packets together up to its comment header and
// checks the picture its comments hold.
//
// Parameters:
//   - src: the stream, from its first page.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkOggPictures(src io.Reader) error {
	var (
		packet []byte
		done   int
	)

	head := make([]byte, oggPageHead) //nolint:makezero // Filled by io.ReadFull, not append.

	for read := 0; read < maxCommentPacket; {
		_, err := io.ReadFull(src, head)
		if err != nil || string(head[:len(oggMagic)]) != oggMagic {
			return pictureErr(err)
		}

		table := make([]byte, head[oggSegmentsAt]) //nolint:makezero // Filled by io.ReadFull, not append.

		_, err = io.ReadFull(src, table)
		if err != nil {
			return pictureErr(err)
		}

		for _, lacing := range table {
			segment := make([]byte, lacing) //nolint:makezero // Filled by io.ReadFull, not append.

			_, err = io.ReadFull(src, segment)
			if err != nil {
				return pictureErr(err)
			}

			packet, read = append(packet, segment...), read+int(lacing)

			if lacing == maxLacing {
				continue
			}

			if done == oggCommentPacket {
				return checkOggComments(packet)
			}

			packet, done = nil, done+1
		}
	}

	// A comment header past the cap could contain a picture of any declared length.
	return errPictureTooLong
}

// checkOggComments checks the picture in a comment header, after its codec's magic.
//
// Parameters:
//   - packet: the comment header.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkOggComments(packet []byte) error {
	for _, magic := range commentMagics {
		if body, ok := bytes.CutPrefix(packet, []byte(magic)); ok {
			return checkComments(body)
		}
	}

	return nil
}

// checkComments checks the picture in a list of Vorbis comments. A list cut short has no picture
// the tag reader reaches.
//
// Parameters:
//   - list: the comments, which are the vendor, the count, and each comment, all with their
//     lengths.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkComments(list []byte) error {
	_, rest, ok := lengthPrefixed(list)
	if !ok || len(rest) < fieldSize {
		return nil
	}

	count := binary.LittleEndian.Uint32(rest)

	rest = rest[fieldSize:]

	for range count {
		var comment []byte

		comment, rest, ok = lengthPrefixed(rest)
		if !ok {
			return nil
		}

		key, value, found := strings.Cut(string(comment), "=")
		if !found || !strings.EqualFold(key, pictureKey) {
			continue
		}

		block, err := base64.StdEncoding.DecodeString(value)
		if err == nil {
			err = checkPicture(block)
		}

		if err != nil {
			return pictureErr(err)
		}
	}

	return nil
}

// checkPicture checks that a picture block's data length fits in the block. A block cut short
// before its data length has no picture the tag reader reaches.
//
// Parameters:
//   - block: the picture block.
//
// Returns:
//   - error: the failure of a picture that declares more bytes than the file holds, or nil.
func checkPicture(block []byte) error {
	// The picture type comes first, and then the media type and the description, each with its
	// length.
	if len(block) < fieldSize {
		return nil
	}

	rest := block[fieldSize:]

	for range 2 {
		if len(rest) < fieldSize {
			return nil
		}

		length := binary.BigEndian.Uint32(rest)
		if int64(length) > int64(len(rest)-fieldSize) {
			return nil
		}

		rest = rest[fieldSize+int(length):]
	}

	if len(rest) < (pictureFields+1)*fieldSize {
		return nil
	}

	declared := binary.BigEndian.Uint32(rest[pictureFields*fieldSize:])
	if int64(declared) > int64(len(rest)-(pictureFields+1)*fieldSize) {
		return fmt.Errorf("%w: %d bytes", errPictureTooLong, declared)
	}

	return nil
}

// lengthPrefixed takes a Vorbis comment field off the front of data. The field is a little-endian
// 32-bit length and then that many bytes.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - field: the field.
//   - rest: what follows it.
//   - ok: whether data holds the whole field.
//
//nolint:nonamedreturns // Same-type returns need names.
func lengthPrefixed(data []byte) (field, rest []byte, ok bool) {
	if len(data) < fieldSize {
		return nil, nil, false
	}

	length := binary.LittleEndian.Uint32(data)
	if int64(length) > int64(len(data)-fieldSize) {
		return nil, nil, false
	}

	end := fieldSize + int(length)

	return data[fieldSize:end], data[end:], true
}

// pictureErr keeps a picture that is too long and drops any other failure, such as a file cut
// short. The tag reader fails on those without allocating.
//
// Parameters:
//   - err: the check's failure, or nil.
//
// Returns:
//   - error: err when it wraps the failure of a picture that declares more bytes than the file
//     holds, or nil.
func pictureErr(err error) error {
	if errors.Is(err, errPictureTooLong) {
		return err
	}

	return nil
}
