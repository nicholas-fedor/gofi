// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.extras as PlasmaExtras
import org.kde.plasma.plasmoid

// The widget on the desktop at any size, and the popup over the panel. It picks a layout by its
// shape, then its size: a strip from 2.4 times as wide as tall and 4.5 grid units tall, tiny under
// 7 grid units on the shorter side otherwise, landscape from 1.25 times as wide as tall, and
// portrait under that. Near a boundary it keeps the layout
// it has, so resizing across one doesn't flicker. The blurred cover fills it behind the layout,
// whose text and icons turn white over it, as in Plasma's own media widget.
PlasmaExtras.Representation {
    id: full

    required property PlayerModel player

    readonly property bool onDesktop: Plasmoid.formFactor === PlasmaCore.Types.Planar
        || Plasmoid.formFactor === PlasmaCore.Types.MediaCenter
    // How far past a boundary the aspect ratio must go before the layout changes.
    readonly property real band: 0.08
    readonly property real stripHeight: Kirigami.Units.gridUnit * 4.5
    readonly property real tinySide: Kirigami.Units.gridUnit * 7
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
        const strip = aspect >= 2.4 && height >= stripHeight;
        if (!strip && Math.min(width, height) < tinySide) {
            layout = "tiny";
            return;
        }
        const next = strip ? "strip" : aspect >= 1.25 ? "landscape" : "portrait";
        const near = Math.abs(aspect - 2.4) < band || Math.abs(aspect - 1.25) < band;
        if (layout === "" || layout === "tiny" || !near) {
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
