// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Portrait: the cover centred on top, the title and artist centred under it, Up next where it
// fits, then the seek and transport rows.
Item {
    id: tall

    required property PlayerModel player
    property color textColor: Kirigami.Theme.textColor
    property color softColor: Kirigami.Theme.disabledTextColor

    readonly property real padding: Kirigami.Units.largeSpacing * 2
    // What the rows under the cover take: the title and artist, the seek row and the transport.
    readonly property real below: Kirigami.Units.gridUnit * 2.6 + (player.timed ? Kirigami.Units.gridUnit * 1.5 : 0)
        + Kirigami.Units.gridUnit * 2.4
    // An Up next row takes about two lines, and its heading one.
    readonly property real entryHeight: Kirigami.Units.gridUnit * 2
    readonly property int upNextRows: Math.max(0, Math.floor((height - padding - cover.height - below
        - Kirigami.Units.gridUnit * 1.5) / entryHeight))

    Cover {
        id: cover
        anchors.horizontalCenter: parent.horizontalCenter
        y: tall.padding
        width: Math.max(0, Math.min(tall.width - 2 * tall.padding, tall.height - tall.padding - tall.below))
        height: width
        radius: Kirigami.Units.cornerRadius + 1
        source: tall.player.artUrl
        clickable: tall.player.canOpen
        onClicked: tall.player.open()
    }

    ColumnLayout {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.margins: tall.padding
        anchors.top: cover.bottom
        anchors.topMargin: Kirigami.Units.largeSpacing
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Kirigami.Units.smallSpacing * 2
        spacing: 0

        Kirigami.Heading {
            color: tall.textColor
            Layout.fillWidth: true
            level: 2
            horizontalAlignment: Text.AlignHCenter
            text: tall.player.track ? tall.player.track.title : ""
            textFormat: Text.PlainText
            font.weight: Font.Bold
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        PlasmaComponents3.Label {
            Layout.fillWidth: true
            horizontalAlignment: Text.AlignHCenter
            visible: text !== ""
            text: tall.player.track ? tall.player.track.artist : ""
            textFormat: Text.PlainText
            color: tall.softColor
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        UpNext {
            Layout.fillWidth: true
            Layout.topMargin: Kirigami.Units.largeSpacing
            visible: tall.upNextRows > 0 && shown > 0
            rows: tall.upNextRows
            player: tall.player
            softColor: tall.softColor
        }
        Item {
            Layout.fillHeight: true
        }
        SeekRow {
            Layout.fillWidth: true
            visible: tall.player.timed
            player: tall.player
            textColor: tall.softColor
        }
        Transport {
            Layout.alignment: Qt.AlignHCenter
            player: tall.player
            iconColor: tall.textColor
            full: tall.width >= Kirigami.Units.gridUnit * 15
        }
    }
}
