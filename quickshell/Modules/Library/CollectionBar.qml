pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Modules.Gamepad
import qs.Services
import qs.Widgets

// Every game, the favorites and each collection next to each other. The library shows the marked one.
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

    function showOptions(item, x, y) {
        const at = item.mapToItem(more, x, y);
        options.get().openAt(at.x, at.y);
    }

    // Leaves room for the focus ring, which the list would cut off.
    readonly property real ringRoom: Theme.spacingXS

    implicitHeight: Theme.buttonHeightS + ringRoom * 2

    Keys.onUpPressed: upRequested()
    Keys.onDownPressed: downRequested()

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
            readonly property color contentColor: marked ? Theme.onSecondaryContainer : Theme.surfaceText

            width: Math.min(row.implicitWidth + Theme.spacingL * 2, 260)
            anchors.verticalCenter: parent?.verticalCenter
            height: Theme.buttonHeightS
            radius: height / 2
            focusPolicy: Qt.NoFocus
            color: marked ? Theme.secondaryContainer : root.overArtwork ? Theme.withAlpha(Theme.hostSurface, 0.6) : "transparent"
            border.width: marked || root.overArtwork ? 0 : Theme.outlineWidth
            border.color: Theme.outlineVariant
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
                    color: chip.marked ? chip.contentColor : Theme.primary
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

    PadHints {
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        visible: Gamepad.hinting && root.width - list.contentWidth > width + more.width + Theme.spacingXL
        hints: [[Gamepad.labels.previousGroup + " " + Gamepad.labels.nextGroup, I18n.tr("Collection")]]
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
