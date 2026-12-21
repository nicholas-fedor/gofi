// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// The bar is for a widget that is wide but too short for the strip. One row holds the cover, the title with the
// artist under it when the height allows, and the controls at the right end. A thin progress line
// runs along the bottom edge when the track has a length. A narrow bar keeps play or pause alone.
Item {
    id: bar

    required property PlayerModel player
    property color textColor: Kirigami.Theme.textColor
    property color softColor: Kirigami.Theme.disabledTextColor

    readonly property real padding: Kirigami.Units.largeSpacing
    readonly property bool twoLines: height >= Kirigami.Units.gridUnit * 3
    readonly property bool skips: width >= Kirigami.Units.gridUnit * 14

    RowLayout {
        anchors.fill: parent
        anchors.margins: bar.padding
        spacing: bar.padding

        Cover {
            Layout.preferredWidth: bar.height - 2 * bar.padding
            Layout.preferredHeight: Layout.preferredWidth
            source: bar.player.artUrl
        }
        ColumnLayout {
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignVCenter
            spacing: 0

            PlasmaComponents3.Label {
                Layout.fillWidth: true
                text: bar.player.track ? bar.player.track.title : ""
                textFormat: Text.PlainText
                font.weight: Font.Bold
                color: bar.textColor
                elide: Text.ElideRight
                maximumLineCount: 1
            }
            PlasmaComponents3.Label {
                Layout.fillWidth: true
                visible: bar.twoLines && text !== ""
                text: bar.player.track ? bar.player.track.artist : ""
                textFormat: Text.PlainText
                font: Kirigami.Theme.smallFont
                color: bar.softColor
                elide: Text.ElideRight
                maximumLineCount: 1
            }
        }
        Transport {
            Layout.alignment: Qt.AlignVCenter
            player: bar.player
            iconColor: bar.textColor
            skips: bar.skips
        }
    }

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 2
        visible: bar.player.timed
        color: Qt.alpha(Kirigami.Theme.textColor, 0.15)

        Rectangle {
            height: parent.height
            width: parent.width * Math.min(1, bar.player.positionMs / Math.max(1, bar.player.durationMs))
            color: Kirigami.Theme.highlightColor
        }
    }
}
