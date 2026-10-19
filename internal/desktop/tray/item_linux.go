// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// item is the StatusNotifierItem's methods, which the tray exports.
type item struct {
	// t is the tray.
	t *tray
}

// The StatusNotifierItem.
const (
	// itemPath is the item's object.
	itemPath dbus.ObjectPath = "/StatusNotifierItem"
	// itemInterface is the item's interface.
	itemInterface = "org.kde.StatusNotifierItem"
	// iconName names gofi's icon in the icon theme, which is gofi's own name.
	iconName = appCopy
	// wheelStep is how far one notch of the wheel turns, in the units the host reports.
	wheelStep = 120
	// volumeStep is how far one notch of the wheel changes the volume.
	volumeStep = 0.05
	// vertical is the orientation of the usual wheel.
	vertical = "vertical"
	// argbBytes is the size of one ARGB32 pixel.
	argbBytes = 4
)

// icons holds gofi's icon at the sizes a tray shows, for a host that cannot find it by name.
//
//go:embed icons/*.png
var icons embed.FS

// Activate opens the TUI, as a click on the icon asks.
//
// Returns:
//   - *dbus.Error: always nil.
func (i item) Activate(_, _ int32) *dbus.Error {
	i.t.run(actOpen)

	return nil
}

// ContextMenu does nothing, because the host shows the menu itself.
//
// Returns:
//   - *dbus.Error: always nil.
func (item) ContextMenu(_, _ int32) *dbus.Error {
	return nil
}

// Scroll changes the volume by a step for each notch of the wheel, up for louder.
//
// Parameters:
//   - delta: how far the wheel turned.
//   - orientation: vertical or horizontal.
//
// Returns:
//   - *dbus.Error: always nil.
func (i item) Scroll(delta int32, orientation string) *dbus.Error {
	if strings.EqualFold(orientation, vertical) && delta != 0 {
		i.t.scroll(delta)
	}

	return nil
}

// SecondaryActivate plays or pauses, as a middle click on the icon asks.
//
// Returns:
//   - *dbus.Error: always nil.
func (i item) SecondaryActivate(_, _ int32) *dbus.Error {
	i.t.run(actToggle)

	return nil
}

// itemProperties returns the item's properties, which only the tooltip changes later.
//
// Parameters:
//   - tip: the tooltip.
//   - pixmaps: gofi's icon.
//
// Returns:
//   - map[string]*prop.Prop: the properties by name.
func itemProperties(tip toolTip, pixmaps []pixmap) map[string]*prop.Prop {
	fixed := func(value any) *prop.Prop {
		return &prop.Prop{Value: value, Writable: false, Emit: prop.EmitFalse, Callback: nil}
	}

	return map[string]*prop.Prop{
		"Category":            fixed("ApplicationStatus"),
		"Id":                  fixed(appCopy),
		"Title":               fixed(appCopy),
		"Status":              fixed("Active"),
		"WindowId":            fixed(int32(0)),
		"IconName":            fixed(iconName),
		"IconPixmap":          fixed(pixmaps),
		"IconThemePath":       fixed(""),
		"OverlayIconName":     fixed(""),
		"OverlayIconPixmap":   fixed([]pixmap{}),
		"AttentionIconName":   fixed(""),
		"AttentionIconPixmap": fixed([]pixmap{}),
		"AttentionMovieName":  fixed(""),
		"ToolTip":             fixed(tip),
		"ItemIsMenu":          fixed(false),
		"Menu":                fixed(menuPath),
	}
}

// iconPixmaps returns gofi's icon at every size the package holds, as ARGB32 pictures.
//
// Returns:
//   - []pixmap: the pictures.
//   - error: a picture that does not decode.
func iconPixmaps() ([]pixmap, error) {
	files, err := icons.ReadDir("icons")
	if err != nil {
		return nil, fmt.Errorf("read the icons: %w", err)
	}

	pixmaps := make([]pixmap, 0, len(files))

	for _, file := range files {
		data, readErr := icons.ReadFile("icons/" + file.Name())
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file.Name(), readErr)
		}

		picture, decodeErr := png.Decode(bytes.NewReader(data))
		if decodeErr != nil {
			return nil, fmt.Errorf("decode %s: %w", file.Name(), decodeErr)
		}

		pixmaps = append(pixmaps, argb(picture))
	}

	return pixmaps, nil
}

// argb returns a picture's pixels as ARGB32 in network byte order, its colors not multiplied by
// alpha, as a tray takes them.
//
// Parameters:
//   - picture: the picture.
//
// Returns:
//   - pixmap: the pixels.
func argb(picture image.Image) pixmap {
	bounds := picture.Bounds()
	data := make([]byte, 0, bounds.Dx()*bounds.Dy()*argbBytes)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel, ok := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA)
			if !ok {
				pixel = color.NRGBA{R: 0, G: 0, B: 0, A: 0}
			}

			data = append(data, pixel.A, pixel.R, pixel.G, pixel.B)
		}
	}

	return pixmap{Width: int32(bounds.Dx()), Height: int32(bounds.Dy()), Data: data} //nolint:gosec // Icon sizes fit.
}
