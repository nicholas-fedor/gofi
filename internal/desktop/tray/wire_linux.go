// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

// The types below are the structs of the StatusNotifierItem and dbusmenu interfaces. godbus
// builds a struct's D-Bus signature from the order of its fields, so their order is the
// signature's and must not change. Each struct carries betteralign's ignore marker, so
// betteralign never reorders its fields.

import "github.com/godbus/dbus/v5"

// pixmap is an icon picture: its width and height, and its pixels as ARGB32 in network byte
// order, (iiay).
type pixmap struct { // betteralign:ignore
	// Width is the picture's width in pixels.
	Width int32
	// Height is the picture's height in pixels.
	Height int32
	// Data is the pixels, four bytes each.
	Data []byte
}

// toolTip is the item's tooltip: an icon, a title and a description, (sa(iiay)ss).
type toolTip struct { // betteralign:ignore
	// IconName names the icon in the icon theme.
	IconName string
	// IconPixmap holds the icon's pictures, for a host that cannot find it by name.
	IconPixmap []pixmap
	// Title is the tooltip's first line.
	Title string
	// Description is the tooltip's text below the title.
	Description string
}

// menuLayout is a menu item and the items below it, (ia{sv}av).
type menuLayout struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// Properties are the item's properties.
	Properties map[string]dbus.Variant
	// Children are the items below it, each a menuLayout in a variant.
	Children []dbus.Variant
}

// menuProperties is a menu item's properties, (ia{sv}).
type menuProperties struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// Properties are the item's properties.
	Properties map[string]dbus.Variant
}

// menuEvent is an event on a menu item, (isvu).
type menuEvent struct { // betteralign:ignore
	// ID is the item's id.
	ID int32
	// EventID is the event, such as clicked.
	EventID string
	// Data is the event's data.
	Data dbus.Variant
	// Timestamp is when it happened.
	Timestamp uint32
}
