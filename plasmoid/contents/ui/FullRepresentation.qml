// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.extras as PlasmaExtras
import org.kde.plasma.plasmoid

// The widget on the desktop at any size, and the popup over the panel. It picks a layout by what
// fits, then by its shape:
//   - A short widget is under 5 grid units tall, or under 7 on the shorter side. It takes a strip
//     when 5 grid units tall and 9 wider than tall, a bar when twice as wide as tall and 2 grid
//     units tall, and tiny otherwise.
//   - A larger widget takes a strip from 2.4 times as wide as tall, landscape from 1.25 while its
//     details keep 7 grid units, portrait while 10 grid units tall, and tiny otherwise.
// Near a boundary it keeps the layout it has, so resizing across one doesn't flicker. The blurred
// cover fills it behind the layout. The layout's text and icons turn white over it, as in Plasma's
// own media widget.
PlasmaExtras.Representation {
    id: full

    required property PlayerModel player

    readonly property bool onDesktop: Plasmoid.formFactor === PlasmaCore.Types.Planar
        || Plasmoid.formFactor === PlasmaCore.Types.MediaCenter
    // How far past a boundary the aspect ratio must go before the layout changes.
    readonly property real band: 0.08
    readonly property real stripHeight: Kirigami.Units.gridUnit * 5
    readonly property real barHeight: Kirigami.Units.gridUnit * 2
    readonly property real smallSide: Kirigami.Units.gridUnit * 7
    property string layout: ""

    // The size hints never ask for more than the size the widget has, so the desktop keeps the
    // size the user gives it. Before it has one, they ask for a strip on the desktop and a
    // landscape popup.
    Layout.minimumWidth: Kirigami.Units.gridUnit * 3
    Layout.minimumHeight: Kirigami.Units.gridUnit * 3
    Layout.preferredWidth: width > 0 ? width : Kirigami.Units.gridUnit * (onDesktop ? 23 : 22)
    Layout.preferredHeight: height > 0 ? height : Kirigami.Units.gridUnit * (onDesktop ? 6 : 12)

    collapseMarginsHint: true

    onWidthChanged: choose()
    onHeightChanged: choose()
    Component.onCompleted: choose()

    function choose() {
        if (width <= 0 || height <= 0) {
            return;
        }
        const aspect = width / height;
        const unit = Kirigami.Units.gridUnit;
        if (height < stripHeight || Math.min(width, height) < smallSide) {
            layout = height >= stripHeight && width >= height + unit * 9 ? "strip"
                : aspect >= 2 && height >= barHeight ? "bar" : "tiny";
            return;
        }
        // Landscape's details sit beside a cover of the height less the padding, at most 45% of
        // the width.
        const details = width - Math.min(height - unit * 1.5, width * 0.45) - unit * 2.5;
        const next = aspect >= 2.4 ? "strip"
            : aspect >= 1.25 && details >= unit * 7 ? "landscape"
            : height >= unit * 10 ? "portrait" : "tiny";
        const near = Math.abs(aspect - 2.4) < band || Math.abs(aspect - 1.25) < band;
        if (layout === "" || layout === "tiny" || layout === "bar" || !near) {
            layout = next;
        }
    }

    contentItem: Item {
        id: area

        // The text and icons turn white over the blurred cover.
        readonly property bool overCover: backdrop.shown && full.layout !== "tiny" && full.player.hasTrack
        readonly property color ink: overCover ? "white" : Kirigami.Theme.textColor
        readonly property color soft: Qt.alpha(ink, 0.75)

        Backdrop {
            id: backdrop
            anchors.fill: parent
            source: full.player.artUrl
        }

        // Middle click plays or pauses and the wheel changes the volume, anywhere on the widget.
        MouseArea {
            anchors.fill: parent
            acceptedButtons: Qt.MiddleButton
            onClicked: full.player.toggle()
            onWheel: wheel => full.player.wheel(wheel)
        }

        Loader {
            anchors.fill: parent
            sourceComponent: !full.player.hasTrack ? idleView
                : full.layout === "tiny" ? tinyView
                : full.layout === "bar" ? barView
                : full.layout === "strip" ? stripView
                : full.layout === "landscape" ? landscapeView : portraitView
        }

        Component {
            id: idleView
            IdleLayout {
                player: full.player
                tiny: full.layout === "tiny"
                stacked: full.layout === "portrait"
            }
        }
        Component {
            id: tinyView
            TinyLayout {
                player: full.player
            }
        }
        Component {
            id: barView
            BarLayout {
                player: full.player
                textColor: area.ink
                softColor: area.soft
            }
        }
        Component {
            id: stripView
            StripLayout {
                player: full.player
                textColor: area.ink
                softColor: area.soft
            }
        }
        Component {
            id: landscapeView
            LandscapeLayout {
                player: full.player
                large: full.width >= Kirigami.Units.gridUnit * 36 && full.height >= Kirigami.Units.gridUnit * 20
                textColor: area.ink
                softColor: area.soft
            }
        }
        Component {
            id: portraitView
            PortraitLayout {
                player: full.player
                textColor: area.ink
                softColor: area.soft
            }
        }
    }
}
