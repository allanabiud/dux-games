import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// One game that can be imported.
Rectangle {
    id: root

    required property var found
    property bool picked: true
    property string exec: found.exec
    readonly property string launcher: Games.launcherName(found.game)

    signal toggled
    // The keyboard or gamepad came here.
    signal reached
    signal execChosen(string path)

    function shorten(path) {
        return path.startsWith(found.dir + "/") ? path.slice(found.dir.length + 1) : path;
    }

    implicitHeight: Theme.listItemTwoLineHeight
    radius: Theme.cornerRadiusL
    color: Theme.withAlpha(Theme.surfaceText, area.containsMouse ? 0.08 : picked ? 0.04 : 0)

    MouseArea {
        id: area

        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.toggled()
    }

    ClippingRectangle {
        id: picture

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter
        width: Theme.buttonHeightS + Theme.spacingS
        height: width
        radius: Theme.cornerRadiusS
        color: Theme.surfaceContainerHighest
        opacity: root.picked ? 1 : 0.5

        Image {
            id: image

            anchors.fill: parent
            source: Paths.fileUrl(root.found.icon || "")
            sourceSize.width: 96
            fillMode: Image.PreserveAspectCrop
            asynchronous: true
            mipmap: true
        }

        DIcon {
            anchors.centerIn: parent
            visible: image.status !== Image.Ready
            name: "stadia_controller"
            size: Theme.iconSize
            color: Theme.surfaceVariantText
        }
    }

    Column {
        anchors.left: picture.right
        anchors.leftMargin: Theme.spacingM
        anchors.right: choice.visible ? choice.left : check.left
        anchors.rightMargin: choice.visible ? Theme.spacingM : 0
        anchors.verticalCenter: parent.verticalCenter
        opacity: root.picked ? 1 : 0.6

        StyledText {
            width: parent.width
            text: root.found.name
            font.weight: Theme.fontWeightMedium
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }

        Row {
            width: parent.width
            spacing: Theme.spacingXS

            PlatformLogo {
                id: logo

                anchors.verticalCenter: parent.verticalCenter
                visible: root.launcher === "" || Games.isWindows(root.found)
                game: root.found
                size: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
            }

            StyledText {
                width: parent.width - (logo.visible ? logo.width + parent.spacing : 0)
                text: {
                    const time = root.found.game?.playtime >= 60 ? " · " + I18n.tr("%1 played").arg(Games.duration(root.found.game.playtime)) : "";
                    return (root.launcher ? I18n.tr("Through %1").arg(root.launcher) : choice.visible ? Games.isWindows(root.found) ? I18n.tr("Windows") : I18n.tr("Linux") : root.shorten(root.exec)) + time;
                }
                color: Theme.surfaceVariantText
                font.pixelSize: Theme.fontSizeSmall
                elide: root.launcher ? Text.ElideRight : Text.ElideMiddle
                wrapMode: Text.NoWrap
            }
        }
    }

    DDropdown {
        id: choice

        anchors.right: check.left
        anchors.rightMargin: Theme.spacingS
        anchors.verticalCenter: parent.verticalCenter
        visible: root.found.alternatives.length > 1
        dropdownWidth: Theme.dropdownWidthFor(currentValue, root.width * 0.5, 160)
        enabled: root.picked
        options: root.found.alternatives.map(path => root.shorten(path))
        currentValue: root.shorten(root.exec)
        onValueChanged: value => root.execChosen(root.found.alternatives.find(path => root.shorten(path) === value))
    }

    DActionButton {
        id: check

        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingS
        anchors.verticalCenter: parent.verticalCenter
        buttonSize: Theme.iconButtonSize
        iconFilled: root.picked
        iconName: root.picked ? "check_box" : "check_box_outline_blank"
        iconColor: root.picked ? Theme.primary : Theme.surfaceVariantText
        Accessible.name: root.found.name
        Accessible.checkable: true
        Accessible.checked: root.picked
        onClicked: root.toggled()
        onActiveFocusChanged: {
            if (activeFocus)
                root.reached();
        }
    }
}
