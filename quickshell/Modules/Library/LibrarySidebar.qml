pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Widgets

// Every game, the favorites and each collection above each other, in place of the chips.
FocusScope {
    id: root

    // Each has a key, a label and how many games it has.
    property var entries: []
    property string current: ""
    readonly property int currentIndex: Math.max(0, entries.findIndex(entry => entry.key === current))

    signal chosen(string key)
    signal upRequested
    signal rightRequested
    signal renameRequested(string collection)
    signal deleteRequested(string collection)

    function iconFor(key) {
        switch (true) {
        case key === "":
            return "grid_view";
        case key === "favorites":
            return "star";
        default:
            return "folder";
        }
    }

    function step(by) {
        const next = currentIndex + by;
        if (next < 0) {
            upRequested();
            return;
        }
        if (next < entries.length)
            chosen(entries[next].key);
    }

    function showOptions(item, x, y) {
        const key = entries[currentIndex]?.key ?? "";
        if (!key.startsWith("in:"))
            return;
        options.get().collection = key.slice(3);
        const at = item.mapToItem(root, x, y);
        options.get().openAt(at.x, at.y);
    }

    DListView {
        id: list

        anchors.fill: parent
        focus: true
        activeFocusOnTab: true
        spacing: Theme.spacingXXS
        model: root.entries.length
        currentIndex: root.currentIndex
        keyNavigationEnabled: false
        Accessible.role: Accessible.PageTabList
        Keys.onUpPressed: root.step(-1)
        Keys.onDownPressed: root.step(1)
        Keys.onRightPressed: root.rightRequested()
        Keys.onReturnPressed: root.rightRequested()
        Keys.onMenuPressed: {
            if (currentItem)
                root.showOptions(currentItem, currentItem.width / 2, currentItem.height);
        }

        delegate: DNavListItem {
            id: item

            required property int index
            readonly property var entry: root.entries[index] ?? {}

            width: ListView.view.width
            firstInGroup: index === 0
            lastInGroup: index === root.entries.length - 1
            isSelected: index === root.currentIndex
            focusPolicy: Qt.NoFocus
            iconName: root.iconFor(entry.key ?? "")
            title: entry.key === "" ? I18n.tr("All games") : entry.label ?? ""
            count: entry.count ?? 0
            Accessible.role: Accessible.PageTab
            Accessible.name: I18n.tr("%1, %2 games").arg(title).arg(count)
            onClicked: root.chosen(entry.key)
            onContextMenuRequested: (x, y) => {
                root.chosen(entry.key);
                root.showOptions(item, x, y);
            }

            FocusRing {
                visible: item.isSelected && list.activeFocus
            }
        }
    }

    OnDemand {
        id: options

        sourceComponent: DMenu {
            id: menu

            property string collection: ""

            parent: root

            MenuAction {
                iconName: "edit"
                text: I18n.tr("Rename collection")
                onClicked: {
                    menu.close();
                    root.renameRequested(menu.collection);
                }
            }

            MenuAction {
                danger: true
                iconName: "delete"
                text: I18n.tr("Delete collection")
                onClicked: {
                    menu.close();
                    root.deleteRequested(menu.collection);
                }
            }
        }
    }
}
