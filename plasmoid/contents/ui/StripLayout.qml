// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Strip: the cover at the full height less the padding, the title over the artist, the controls
// centred under them, and a thin progress line along the bottom edge when the track has a length.
Item {
    id: strip

    required property PlayerModel player
    property color textColor: Kirigami.Theme.textColor
    property color softColor: Kirigami.Theme.disabledTextColor

    readonly property real padding: Kirigami.Units.largeSpacing + Kirigami.Units.smallSpacing

    Cover {
        id: cover
        x: strip.padding
        y: strip.padding
        width: strip.height - 2 * strip.padding
        height: width
        source: strip.player.artUrl
        clickable: strip.player.canOpen
        onClicked: strip.player.open()
    }

    ColumnLayout {
        anchors.left: cover.right
        anchors.leftMargin: strip.padding
        anchors.right: parent.right
        anchors.rightMargin: Kirigami.Units.largeSpacing * 2
        anchors.top: parent.top
        anchors.topMargin: strip.padding
        anchors.bottom: parent.bottom
        anchors.bottomMargin: strip.padding - Kirigami.Units.smallSpacing
        spacing: 0

        PlasmaComponents3.Label {
            color: strip.textColor
            Layout.fillWidth: true
            text: strip.player.track ? strip.player.track.title : ""
            textFormat: Text.PlainText
            font.weight: Font.Bold
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        PlasmaComponents3.Label {
            Layout.fillWidth: true
            visible: text !== ""
            text: strip.player.track ? strip.player.track.artist : ""
            textFormat: Text.PlainText
            font: Kirigami.Theme.smallFont
            color: strip.softColor
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        Item {
            Layout.fillHeight: true
        }
        Transport {
            Layout.alignment: Qt.AlignHCenter
            player: strip.player
            iconColor: strip.textColor
        }
    }

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 3
        visible: strip.player.timed
        color: Qt.alpha(Kirigami.Theme.textColor, 0.15)

        Rectangle {
            height: parent.height
            width: parent.width * Math.min(1, strip.player.positionMs / Math.max(1, strip.player.durationMs))
            color: Kirigami.Theme.highlightColor
        }
    }
}
