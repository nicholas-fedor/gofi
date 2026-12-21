// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mpris puts gofi in the desktop's media controls through MPRIS 2 on the D-Bus session bus,
// so media keys, playerctl, and the shell's player widget can see and drive playback.
//
// It is a subscriber of the playback controller. Every property is read from the latest snapshot,
// which PropertiesChanged and Seeked follow, and every method and property change is a controller
// command.
//
// Properties never contain a stream URL or a credential. They contain a file path only as the file
// URL of a local track or of the cover the art cache keeps on disk.
//
// MPRIS is a Linux desktop interface, so on other systems [Run] returns at once.
package mpris
