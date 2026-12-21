// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package favorites keeps the tracks, albums, artists, and radio stations the user marked as
// favorites in gofi's database.
//
// They come from any source.
//
// A favorite is identified by its [Kind], the key of its source, and its opaque ref there. It keeps
// a snapshot of what gofi shows of it. The snapshot lets the favorites list without a request to
// their sources.
//
// A ref never contains an address or a credential. A station's ref is its ID in gofi's database and
// never its stream's address.
//
// A favorite stays when its source goes, such as a removed server, a moved file, or a removed
// station, and is listed with its [availability.Availability].
package favorites
