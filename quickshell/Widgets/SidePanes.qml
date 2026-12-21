pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

// Tabs at the side of a wide dialog and what the current one shows. They go on top when there is no room.
Item {
    id: root

    // Each has a key and what a SideTab shows.
    property var tabs: []
    property string current: ""
    property bool framed: true
    // Items above the tabs, only while there is room.
    property alias header: top.data
    default property alias content: pane.data
    readonly property bool wide: width > 640
    readonly property real sideWidth: 210
    // What the header can take while all tabs stay in view, with or without the gamepad's hints.
    readonly property real headerRoom: height - tabs.length * ((tabs[0]?.detail ? 64 : 44) + Theme.spacingXS) - Theme.spacingM - hintRoom
    readonly property real hintRoom: Theme.fontSizeSmall * 2 + Theme.spacingS

    signal picked(string key)

    width: parent?.width ?? 0

    Item {
        id: top

        width: side.width
        height: visible ? children[0].height : 0
        visible: root.wide && children.length > 0
    }

    DListView {
        id: side

        y: top.height > 0 ? top.height + Theme.spacingM : 0
        width: root.wide ? root.sideWidth : parent.width
        height: root.wide ? parent.height - y - (hints.visible ? root.hintRoom : 0) : contentItem.childrenRect.height
        orientation: root.wide ? ListView.Vertical : ListView.Horizontal
        spacing: Theme.spacingXS
        clip: true
        model: root.tabs.length
        currentIndex: root.tabs.findIndex(tab => tab.key === root.current)

        delegate: SideTab {
            required property int index
            readonly property var tab: root.tabs[index] ?? ({})

            width: root.wide ? side.width : 180
            label: tab.label ?? ""
            detail: tab.detail ?? ""
            iconName: tab.icon ?? ""
            image: tab.image ?? ""
            cropImage: tab.cropImage === true
            accented: tab.accented === true
            failed: tab.failed === true
            current: tab.key === root.current
            onClicked: root.picked(tab.key)
            onActiveFocusChanged: {
                if (activeFocus)
                    side.positionViewAtIndex(index, ListView.Contain);
            }
        }
    }

    Row {
        id: hints

        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingM
        anchors.bottom: parent.bottom
        spacing: Theme.spacingS
        visible: Gamepad.hinting && root.wide && root.tabs.length > 1

        PadButton {
            text: Gamepad.labels.previous
        }

        PadButton {
            text: Gamepad.labels.next
        }
    }

    Rectangle {
        id: pane

        anchors.top: root.wide ? parent.top : side.bottom
        anchors.topMargin: root.wide ? 0 : Theme.spacingS
        anchors.bottom: parent.bottom
        anchors.left: root.wide ? side.right : parent.left
        anchors.leftMargin: root.wide ? Theme.spacingL : 0
        anchors.right: parent.right
        radius: Theme.cornerRadiusXL
        color: root.framed ? Theme.floatingWindowNestedSurface : "transparent"
    }
}
