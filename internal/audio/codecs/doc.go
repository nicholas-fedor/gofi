// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package codecs is gofi's one table of audio formats. It names the [media.Codec] of a file
// extension, of a label such as a server reports, and of a media type a server sends, and it
// tells the codec inside an Ogg stream from its first page. It imports nothing of gofi's own but
// media.
package codecs
