// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playlists keeps gofi's own playlists: lists the user names and keeps in gofi's database,
// which mix tracks and podcast episodes from any source.
//
// Each entry is stored as the queue stores one: the key of the source that plays it, its opaque ref
// there, and a snapshot of the metadata the player shows and applies. That is enough for a playlist
// to list and play without a request to its sources.
//
// A ref is never an address or a value with a credential in it.
//
// Radio stations are not kept because their refs are stream addresses.
//
// Entries keep their place when their source goes, such as a removed server or a moved file. Such
// an entry is listed with its [availability.Availability], and playing the playlist skips it. Every
// change is one transaction, which leaves the positions of a playlist's entries dense from 0.
package playlists
