// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package roster assembles the sources gofi lists, in display order. The local files' index comes
// first. The music server connections, the YouTube sources and the SoundCloud sources follow by
// name. Each [Source] carries its browser, its searcher and its art fetcher. A source that could
// not be connected still lists, and every call to it fails with the reason.
package roster
