// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

// fakeMedia is one encoding of a generated track.
type fakeMedia struct {
	// Part holds the file.
	Part []fakePart `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// fakePart is the file of a generated track.
type fakePart struct {
	// Key streams the file.
	Key string `json:"key"`
	// Container is the format.
	Container string `json:"container"`
	// Size is the file size.
	Size int `json:"size"`
}

// filePart returns the file of a generated track.
//
// Parameters:
//   - id: the track's ID.
//
// Returns:
//   - fakePart: the file, which streams from a part key made from id.
func filePart(id string) fakePart {
	return fakePart{Key: "/library/parts/" + id + "/1/file.flac", Container: "flac", Size: trackSize}
}
