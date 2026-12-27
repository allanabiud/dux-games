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
    // The list reaches this far past its place, so its clip leaves the focus ring whole; the tabs keep their place.
    readonly property real ringRoom: Theme.focusRingOffset + Theme.focusRingWidth

    signal picked(string key)

    width: parent?.width ?? 0

    Item {
        id: top

        width: root.sideWidth
        height: visible ? children[0].height : 0
        visible: root.wide && children.length > 0
    }

    DListView {
        id: side

        x: -root.ringRoom
        y: (top.height > 0 ? top.height + Theme.spacingM : 0) - root.ringRoom
        width: (root.wide ? root.sideWidth : parent.width) + root.ringRoom * 2
        height: root.wide ? parent.height - y - (hints.visible ? root.hintRoom : 0) + root.ringRoom : contentItem.childrenRect.height
        topMargin: root.wide ? root.ringRoom : 0
        bottomMargin: topMargin
        orientation: root.wide ? ListView.Vertical : ListView.Horizontal
        // Across the top each tab takes the ring's room on both sides, which the spacing gives back.
        spacing: root.wide ? Theme.spacingXS : Theme.spacingXS - root.ringRoom * 2
        clip: true
        model: root.tabs.length
        currentIndex: root.tabs.findIndex(tab => tab.key === root.current)

        delegate: Item {
            id: slot

            required property int index
            readonly property var tab: root.tabs[index] ?? ({})

            width: root.wide ? side.width : 180 + root.ringRoom * 2
            height: sideTab.height + (root.wide ? 0 : root.ringRoom * 2)

            SideTab {
                id: sideTab

                x: root.ringRoom
                y: root.wide ? 0 : root.ringRoom
                width: parent.width - root.ringRoom * 2
                label: slot.tab.label ?? ""
                detail: slot.tab.detail ?? ""
                iconName: slot.tab.icon ?? ""
                image: slot.tab.image ?? ""
                cropImage: slot.tab.cropImage === true
                accented: slot.tab.accented === true
                failed: slot.tab.failed === true
                current: slot.tab.key === root.current
                onClicked: root.picked(slot.tab.key)
                onActiveFocusChanged: {
                    if (activeFocus)
                        side.positionViewAtIndex(slot.index, ListView.Contain);
                }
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
            button: "previous"
        }

        PadButton {
            button: "next"
        }
    }

    Rectangle {
        id: pane

        anchors.top: root.wide ? parent.top : side.bottom
        anchors.topMargin: root.wide ? 0 : Theme.spacingS - root.ringRoom
        anchors.bottom: parent.bottom
        anchors.left: root.wide ? side.right : parent.left
        anchors.leftMargin: root.wide ? Theme.spacingL - root.ringRoom : 0
        anchors.right: parent.right
        radius: Theme.cornerRadiusXL
        color: root.framed ? Theme.floatingWindowNestedSurface : "transparent"
    }
}
