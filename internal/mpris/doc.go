// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mpris puts gofi in the desktop's media controls through MPRIS 2 on the D-Bus session
// bus, so media keys, playerctl and the shell's player widget can see and drive playback.
//
// It is a subscriber of the playback controller. Every property is read from the latest
// snapshot, every method and property change is a controller command, and PropertiesChanged and
// Seeked follow the snapshots. Properties never carry a stream URL or a credential, and a file
// path only as the file URL of a local track or of the cover the art cache keeps on disk.
//
// MPRIS is a Linux desktop interface. On other systems [Run] returns at once.
package mpris
