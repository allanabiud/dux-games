pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The library's tabs: every game, the favorites, each collection and the hidden games. The library shows the marked one.
FocusScope {
    id: root

    // Each has a key, a label, an icon and how many games it has.
    property var entries: []
    property string current: ""
    // Over artwork the chips need a surface of their own.
    property bool overArtwork: false
    readonly property int currentIndex: Math.max(0, entries.findIndex(entry => entry.key === current))
    readonly property string collection: current.startsWith("in:") ? current.slice(3) : ""

    signal chosen(string key)
    signal upRequested
    signal downRequested
    signal renameRequested(string collection)
    signal deleteRequested(string collection)

    function step(by) {
        const next = currentIndex + by;
        if (next >= entries.length) {
            if (more.visible)
                more.forceActiveFocus(Qt.TabFocusReason);
            return;
        }
        if (next >= 0)
            chosen(entries[next].key);
    }

    // False when the marked tab is no collection.
    function openOptions() {
        if (!collection || !list.currentItem)
            return false;
        showOptions(list.currentItem, 0, list.currentItem.height);
        return true;
    }

    function showOptions(item, x, y) {
        const at = item.mapToItem(more, x, y);
        options.get().openAt(at.x, at.y);
    }

    // Leaves room for the focus ring, which the list would cut off.
    readonly property real ringRoom: Theme.spacingXS

    implicitHeight: Theme.buttonHeightS + ringRoom * 2

    Keys.onUpPressed: event => {
        event.accepted = Gamepad.sending;
        if (event.accepted)
            upRequested();
    }
    Keys.onDownPressed: event => {
        event.accepted = Gamepad.sending;
        if (event.accepted)
            downRequested();
    }

    DHorizontalList {
        id: list

        x: -root.ringRoom
        width: Math.min(contentWidth + root.ringRoom * 2, root.width - (more.visible ? more.width + Theme.spacingXS : 0))
        leftMargin: root.ringRoom
        rightMargin: root.ringRoom
        height: parent.height
        focus: true
        activeFocusOnTab: true
        spacing: Theme.spacingS
        reuseItems: false
        model: root.entries.length
        currentIndex: root.currentIndex
        highlightFollowsCurrentItem: false
        onCurrentIndexChanged: Qt.callLater(() => positionViewAtIndex(root.currentIndex, ListView.Contain))
        Accessible.role: Accessible.PageTabList
        Keys.onLeftPressed: root.step(-1)
        Keys.onRightPressed: root.step(1)
        Keys.onMenuPressed: {
            if (root.collection && currentItem)
                root.showOptions(currentItem, 0, currentItem.height);
        }

        delegate: StyledButton {
            id: chip

            required property int index
            readonly property var entry: root.entries[index] ?? {}
            readonly property bool marked: index === root.currentIndex
            readonly property color contentColor: marked ? Theme.primary : root.overArtwork ? Theme.surfaceText : Theme.surfaceVariantText

            width: Math.min(row.implicitWidth + Theme.spacingL * 2, 260)
            anchors.verticalCenter: parent?.verticalCenter
            height: Theme.buttonHeightS
            radius: Theme.cornerRadiusM
            focusPolicy: Qt.NoFocus
            color: root.overArtwork ? Theme.withAlpha(Theme.hostSurface, 0.6) : "transparent"

            Rectangle {
                anchors.bottom: parent.bottom
                anchors.horizontalCenter: parent.horizontalCenter
                width: row.width
                height: Theme.spacingXXS + 1
                radius: height / 2
                color: Theme.primary
                visible: chip.marked
            }
            Accessible.role: Accessible.PageTab
            Accessible.name: I18n.tr("%1, %2 games").arg(entry.label).arg(entry.count)
            onClicked: root.chosen(entry.key)

            FocusRing {
                visible: chip.marked && list.activeFocus
            }

            StateLayer {
                control: chip
                stateColor: chip.contentColor
            }

            TapHandler {
                acceptedButtons: Qt.RightButton
                enabled: chip.entry.key?.startsWith("in:") === true
                onTapped: point => {
                    root.chosen(chip.entry.key);
                    root.showOptions(chip, point.position.x, point.position.y);
                }
            }

            Row {
                id: row

                anchors.centerIn: parent
                spacing: Theme.spacingS

                DIcon {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: !!chip.entry.icon
                    name: chip.entry.icon ?? ""
                    filled: true
                    size: Theme.iconSizeSmall
                    color: chip.contentColor
                }

                StyledText {
                    width: Math.min(implicitWidth, 180)
                    anchors.verticalCenter: parent.verticalCenter
                    text: chip.entry.label ?? ""
                    color: chip.contentColor
                    font.weight: Theme.fontWeightMedium
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    anchors.verticalCenter: parent.verticalCenter
                    text: chip.entry.count ?? ""
                    color: chip.contentColor
                    opacity: 0.7
                    font.pixelSize: Theme.fontSizeSmall
                    wrapMode: Text.NoWrap
                }
            }
        }
    }

    DActionButton {
        id: more

        anchors.left: list.right
        anchors.leftMargin: Theme.spacingXS
        anchors.verticalCenter: parent.verticalCenter
        visible: root.collection !== ""
        buttonSize: Theme.buttonHeightS
        iconName: "more_vert"
        iconColor: root.overArtwork ? Theme.surfaceText : Theme.surfaceVariantText
        tooltipText: I18n.tr("Rename or delete")
        Accessible.name: tooltipText
        Keys.onLeftPressed: list.forceActiveFocus(Qt.TabFocusReason)
        onVisibleChanged: {
            if (!visible && activeFocus)
                list.forceActiveFocus(Qt.TabFocusReason);
        }
        onClicked: options.get().openAt(0, height)
    }

    OnDemand {
        id: options

        sourceComponent: DMenu {
            id: menu

            parent: more

            MenuAction {
                iconName: "edit"
                text: I18n.tr("Rename collection")
                onClicked: {
                    menu.close();
                    root.renameRequested(root.collection);
                }
            }

            MenuAction {
                danger: true
                iconName: "delete"
                text: I18n.tr("Delete collection")
                onClicked: {
                    menu.close();
                    root.deleteRequested(root.collection);
                }
            }
        }
    }
}
