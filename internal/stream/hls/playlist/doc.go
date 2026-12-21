// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlist parses HTTP Live Streaming playlists (RFC 8216).
//
// Parse reads a master playlist, which lists the variants of a stream, or a media playlist, which
// lists its segments. [Master.Choose] picks the variant whose audio plays best.
//
// The parser does no I/O. It resolves each address against the playlist's own and accepts only http
// and https ones. It refuses a stream that encrypts its segments with [ErrEncrypted], and one whose
// key is for a DRM system also matches [ErrDRM].
package playlist
