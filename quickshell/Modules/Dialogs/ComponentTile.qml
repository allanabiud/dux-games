import QtQuick
import qs.Common
import qs.DCommon.Widgets

// Something winetricks can add, with a box to choose it.
Rectangle {
    id: root

    property var entry: null
    property bool chosen: false
    readonly property bool installed: entry?.installed === true
    readonly property bool picked: installed || chosen

    signal toggled
    // The keyboard or gamepad came here.
    signal reached

    visible: entry !== null
    height: Theme.listItemTwoLineHeight
    radius: Theme.cornerRadiusL
    color: Theme.withAlpha(Theme.surfaceText, area.containsMouse && !installed ? 0.08 : picked ? 0.04 : 0)

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        enabled: !root.installed
        cursorShape: Qt.PointingHandCursor
        onClicked: root.toggled()
    }

    DActionButton {
        id: check

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingXS
        anchors.verticalCenter: parent.verticalCenter
        buttonSize: Theme.iconButtonSize
        enabled: !root.installed
        iconFilled: root.picked
        iconName: root.picked ? "check_box" : "check_box_outline_blank"
        iconColor: root.picked ? Theme.primary : Theme.surfaceVariantText
        Accessible.name: root.entry?.name ?? ""
        Accessible.checkable: true
        Accessible.checked: root.picked
        onClicked: root.toggled()
        onActiveFocusChanged: {
            if (activeFocus)
                root.reached();
        }
    }

    Column {
        anchors.left: check.right
        anchors.leftMargin: Theme.spacingXS
        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingM
        anchors.verticalCenter: parent.verticalCenter

        StyledText {
            width: parent.width
            text: root.entry?.name ?? ""
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }

        StyledText {
            width: parent.width
            visible: text !== ""
            text: root.installed ? I18n.tr("Installed") : root.entry?.title ?? ""
            font.pixelSize: Theme.fontSizeSmall
            color: root.installed ? Theme.primary : Theme.surfaceVariantText
            elide: Text.ElideRight
            wrapMode: Text.NoWrap
        }
    }
}
