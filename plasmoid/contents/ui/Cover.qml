// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import org.kde.kirigami as Kirigami

// The current track's cover, cropped to a square with rounded corners and fading in once it
// loads, or a tile with gofi's icon when there is none.
Item {
    id: cover

    property string source: ""
    property real radius: Kirigami.Units.cornerRadius
    readonly property bool loaded: art.status === Image.Ready

    Image {
        id: art
        anchors.fill: parent
        source: cover.source
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        smooth: true
        sourceSize.width: Math.ceil(width * Screen.devicePixelRatio)
        sourceSize.height: Math.ceil(height * Screen.devicePixelRatio)
    }

    // The cropped picture, which the rounded corners draw. The image's own texture is the whole
    // picture, which would stretch a cover that isn't square.
    ShaderEffectSource {
        id: cropped
        anchors.fill: parent
        sourceItem: art
        hideSource: true
        visible: false
    }

    Kirigami.ShadowedTexture {
        anchors.fill: parent
        source: cropped
        radius: cover.radius
        opacity: cover.loaded ? 1 : 0
        Behavior on opacity {
            NumberAnimation { duration: Kirigami.Units.longDuration }
        }
    }

    // The tile that stands in for a missing cover.
    Rectangle {
        anchors.fill: parent
        visible: !cover.loaded
        radius: cover.radius
        color: Kirigami.Theme.alternateBackgroundColor
        border.width: 1
        border.color: Qt.alpha(Kirigami.Theme.textColor, 0.15)

        Kirigami.Icon {
            anchors.fill: parent
            anchors.margins: Math.round(parent.width * 0.16)
            source: "gofi"
        }
    }
}
