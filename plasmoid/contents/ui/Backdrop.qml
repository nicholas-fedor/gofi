// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import Qt5Compat.GraphicalEffects

// The cover, blurred and darkened, filling the widget behind everything, as Plasma's own media
// widget does it. A small copy of the cover is enough to blur, and it stays off where the scene
// renders in software.
Item {
    id: backdrop

    property string source: ""

    readonly property bool shown: source !== "" && art.status === Image.Ready
        && GraphicsInfo.api !== GraphicsInfo.Software

    clip: true
    opacity: shown ? 1 : 0
    Behavior on opacity {
        NumberAnimation { duration: 200 }
    }

    Image {
        id: art
        anchors.centerIn: parent
        width: Math.max(parent.width, parent.height)
        height: width
        visible: false
        source: backdrop.source
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        sourceSize.width: 128
        sourceSize.height: 128
    }

    FastBlur {
        anchors.fill: art
        source: art
        radius: 64
        transparentBorder: false
    }

    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(0, 0, 0, 0.5)
    }
}
