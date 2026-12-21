import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// One kind of artwork in the game editor, as it will be saved. Opens the choices for it.
StyledButton {
    id: root

    required property var editor
    required property string kind
    required property string label
    property bool crop: true
    readonly property var chosen: editor.artOf(kind)
    readonly property string source: chosen ? chosen.thumb : Paths.fileUrl(Games.find(editor.game.id)?.art?.[kind] ?? "")
    readonly property bool loading: image.status === Image.Loading || editor.suggesting && !chosen

    radius: Theme.cornerRadiusM
    color: Theme.surfaceContainerHighest
    Accessible.name: label
    onClicked: editor.chooseArt(root)

    ClippingRectangle {
        anchors.fill: parent
        radius: root.radius
        color: "transparent"

        Image {
            id: image

            anchors.fill: parent
            anchors.margins: root.crop ? 0 : Theme.spacingS
            source: root.source
            sourceSize: Qt.size(640, 640)
            fillMode: root.crop ? Image.PreserveAspectCrop : Image.PreserveAspectFit
            asynchronous: true
            mipmap: true
        }
    }

    Column {
        anchors.centerIn: parent
        spacing: Theme.spacingXS
        visible: image.status !== Image.Ready && !root.loading

        DIcon {
            anchors.horizontalCenter: parent.horizontalCenter
            name: "add_photo_alternate"
            size: Theme.iconSize
            color: Theme.surfaceVariantText
        }

        StyledText {
            anchors.horizontalCenter: parent.horizontalCenter
            visible: root.height > 64
            text: root.label
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
        }
    }

    DLoadingIndicator {
        anchors.centerIn: parent
        width: Math.min(implicitWidth, root.height - Theme.spacingS)
        height: width
        visible: root.loading
    }

    StateLayer {
        control: root
        tooltipText: root.label
    }

    Rectangle {
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: Theme.spacingXS
        width: Theme.iconSize
        height: width
        radius: Theme.fullRadius(width, height)
        color: Theme.primary
        visible: image.status === Image.Ready && (root.hovered || root.activeFocus)

        DIcon {
            anchors.centerIn: parent
            name: "edit"
            size: Theme.iconSizeSmall
            color: Theme.onPrimary
        }
    }

    FocusRing {
        visible: root.visualFocus
    }
}
