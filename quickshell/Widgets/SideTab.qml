import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets

// One of the tabs next to a SidePanes.
StyledButton {
    id: root

    property string label: ""
    property string detail: ""
    property string iconName: ""
    // Shown instead of the icon.
    property string image: ""
    property bool cropImage: false
    property bool current: false
    property bool accented: false
    property bool failed: false
    readonly property color contentColor: current ? Theme.onSecondaryContainer : Theme.surfaceText
    readonly property bool pictured: image !== "" && picture.status !== Image.Error

    implicitHeight: detail ? 64 : 44
    radius: Theme.cornerRadiusL
    color: current ? Theme.secondaryContainer : "transparent"
    Accessible.role: Accessible.PageTab
    Accessible.name: detail ? label + ", " + detail : label

    FocusRing {
        visible: root.visualFocus
    }

    StateLayer {
        control: root
        stateColor: root.contentColor
    }

    ClippingRectangle {
        id: badge

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        width: root.detail ? Theme.buttonHeightS : Theme.buttonHeightXS
        height: width
        radius: Theme.cornerRadiusM
        color: root.failed ? Theme.errorContainer : root.pictured ? "transparent" : root.current ? Theme.withAlpha(root.contentColor, 0.12) : Theme.surfaceContainerHighest

        Image {
            id: picture

            anchors.fill: parent
            visible: root.pictured
            source: root.image
            sourceSize: Qt.size(160, 160)
            fillMode: root.cropImage ? Image.PreserveAspectCrop : Image.PreserveAspectFit
            asynchronous: true
            mipmap: true
        }

        DIcon {
            anchors.centerIn: parent
            visible: !root.pictured
            name: root.iconName
            size: root.detail ? Theme.iconSizeMedium : Theme.iconSizeSmall
            color: root.failed ? Theme.onErrorContainer : root.contentColor
        }
    }

    Column {
        anchors.left: badge.right
        anchors.leftMargin: Theme.spacingM
        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter

        StyledText {
            width: parent.width
            text: root.label
            color: root.contentColor
            font.weight: Theme.fontWeightMedium
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }

        StyledText {
            width: parent.width
            visible: text !== ""
            text: root.detail
            color: root.failed ? Theme.error : root.accented && !root.current ? Theme.primary : root.contentColor
            opacity: root.accented || root.failed ? 1 : 0.7
            font.pixelSize: Theme.fontSizeSmall
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }
    }
}
