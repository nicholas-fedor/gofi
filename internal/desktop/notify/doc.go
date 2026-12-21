// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package notify shows a desktop notification when the track changes, through the
// org.freedesktop.Notifications service on the D-Bus session bus.
//
// It is a subscriber of the playback controller. The first snapshot only sets what is on, so
// starting gofi shows nothing. After that, each new track or live stream title shows once.
//
// It shows only while playing and while the notifications.enabled setting is on, and at most once
// every two seconds. When tracks change faster, the one playing when the wait ends shows.
//
// Notifications are a Linux desktop service, so on other systems [Run] returns at once.
package notify
