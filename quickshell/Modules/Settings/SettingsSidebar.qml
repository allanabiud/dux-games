import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

Item {
    id: root

    property int currentIndex: 0
    property int highlightIndex: -1
    property var matchCounts: []
    property bool fieldOnly: false
    property alias query: searchField.text

    signal tabSelected(int index)
    signal searchAccepted

    function focusSearch() {
        searchField.forceActiveFocus();
    }

    function clearSearch() {
        if (searchField.text === "")
            return false;
        searchField.text = "";
        return true;
    }

    function tabOrder() {
        return groups.reduce((all, group) => all.concat(group.map(tab => tab.index)), []);
    }

    function moveHighlight(delta) {
        const order = tabOrder();
        let position = order.indexOf(highlightIndex);
        if (position < 0)
            position = order.indexOf(currentIndex);
        highlightIndex = order[(position + delta + order.length) % order.length];
    }

    function selectHighlighted() {
        if (highlightIndex < 0)
            return false;
        tabSelected(highlightIndex);
        highlightIndex = -1;
        return true;
    }

    function clearHighlight() {
        if (highlightIndex < 0)
            return false;
        highlightIndex = -1;
        return true;
    }

    readonly property var groups: [[
            {
                accent: "blue",
                index: 0,
                label: I18n.tr("Library"),
                hint: I18n.tr("View, folders and locations"),
                icon: "grid_view"
            },
            {
                accent: "blue",
                index: 1,
                label: I18n.tr("Artwork"),
                hint: I18n.tr("Covers and banners from SteamGridDB"),
                icon: "image"
            },
            {
                accent: "blue",
                index: 2,
                label: I18n.tr("Backups"),
                hint: I18n.tr("Your library and game saves"),
                icon: "backup"
            }
        ], [
            {
                accent: "blue",
                index: 3,
                label: I18n.tr("Runners"),
                hint: I18n.tr("Wine and Proton for Windows games"),
                icon: "wine_bar"
            },
            {
                accent: "blue",
                index: 4,
                label: I18n.tr("Controls"),
                hint: I18n.tr("Gamepad and keyboard shortcuts"),
                icon: "stadia_controller"
            }
        ], [
            {
                accent: "blue",
                index: 5,
                label: I18n.tr("System"),
                hint: I18n.tr("Dependencies, window and logs"),
                icon: "memory"
            },
            {
                accent: "blue",
                index: 6,
                label: I18n.tr("Appearance"),
                hint: I18n.tr("Theme, title bar and motion"),
                icon: "palette"
            },
            {
                accent: "purple",
                index: 7,
                label: I18n.tr("About"),
                hint: I18n.tr("Version, folders and credits"),
                icon: "info"
            }
        ]]

    implicitWidth: SettingsMetrics.sidebarWidth
    implicitHeight: fieldOnly ? searchField.height + navColumn.padding * 2 : 0

    DFlickable {
        anchors.fill: parent
        clip: true
        contentWidth: width
        contentHeight: navColumn.height

        Column {
            id: navColumn
            width: parent.width
            padding: SettingsMetrics.paneMargin
            spacing: SettingsMetrics.sidebarGroupGap

            Item {
                width: navColumn.width - navColumn.padding * 2
                height: searchField.height + SettingsMetrics.searchBarGap - navColumn.spacing

                DSearchField {
                    id: searchField

                    width: parent.width
                    placeholderText: I18n.tr("Search settings")
                    onAccepted: root.searchAccepted()

                    PadButton {
                        anchors.right: parent.right
                        anchors.rightMargin: Theme.spacingM
                        anchors.verticalCenter: parent.verticalCenter
                        visible: Gamepad.hinting && searchField.text === ""
                        button: "search"
                        tint: Theme.surfaceVariantText
                    }
                }
            }

            Repeater {
                model: root.fieldOnly ? [] : root.groups

                Column {
                    id: groupColumn
                    required property var modelData
                    width: navColumn.width - navColumn.padding * 2
                    spacing: Theme.groupedListGap

                    Repeater {
                        model: groupColumn.modelData

                        SettingsSidebarItem {
                            required property var modelData
                            required property int index
                            width: groupColumn.width
                            iconName: modelData.icon
                            title: modelData.label
                            hint: modelData.hint
                            accent: modelData.accent
                            active: root.currentIndex === modelData.index
                            highlighted: root.highlightIndex === modelData.index
                            matchCount: root.matchCounts[modelData.index] ?? -1
                            isFirstInGroup: index === 0
                            isLastInGroup: index === groupColumn.modelData.length - 1
                            onActiveFocusChanged: {
                                if (activeFocus)
                                    root.highlightIndex = modelData.index;
                            }
                            Keys.onReturnPressed: event => event.accepted = root.selectHighlighted()
                            Keys.onEnterPressed: event => event.accepted = root.selectHighlighted()
                            Keys.onSpacePressed: event => event.accepted = root.selectHighlighted()
                            onClicked: {
                                root.highlightIndex = -1;
                                root.tabSelected(modelData.index);
                            }
                        }
                    }
                }
            }
        }
    }
}
