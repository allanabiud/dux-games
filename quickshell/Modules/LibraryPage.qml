pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.DCommon.Widgets
import qs.Services

FocusScope {
    id: root

    property real topInset: 0
    property int selected: 0
    // While a game is played nothing of the library stays loaded.
    property bool asleep: false
    readonly property var views: [
        {
            "key": "cover",
            "label": I18n.tr("Covers"),
            "icon": "grid_view"
        },
        {
            "key": "banner",
            "label": I18n.tr("Banners"),
            "icon": "view_agenda"
        },
        {
            "key": "icon",
            "label": I18n.tr("Icons"),
            "icon": "apps"
        },
        {
            "key": "carousel",
            "label": I18n.tr("Carousel"),
            "icon": "view_carousel"
        }
    ]
    readonly property var view: views.find(view => view.key === SettingsData.viewMode) ?? views[0]
    readonly property string artKind: grid.layout.kind
    readonly property Item toolbarItem: toolbar
    // The space the toolbar leaves between the search and the buttons.
    readonly property real toolbarRoom: toolbar.width - actions.width - search.width - Theme.spacingL * 2
    readonly property real toolbarMiddle: toolbar.x + search.width + (toolbar.width - actions.width - search.width) / 2
    readonly property bool immersive: view.key === "carousel" && shown.length > 0
    property bool showHidden: false
    readonly property int hiddenCount: Games.games.filter(game => game.hidden).length
    readonly property bool showingHidden: showHidden && hiddenCount > 0
    readonly property var sorters: ({
            "name": (a, b) => a.name.localeCompare(b.name),
            "recent": (a, b) => (b.lastPlayed || 0) - (a.lastPlayed || 0) || a.name.localeCompare(b.name),
            "playtime": (a, b) => (b.playtime || 0) - (a.playtime || 0) || a.name.localeCompare(b.name),
            "added": (a, b) => b.added - a.added || a.name.localeCompare(b.name)
        })
    readonly property var shown: {
        const words = search.text.trim().toLowerCase().split(/\s+/);
        return Games.games.filter(game => !!game.hidden === showingHidden && words.every(word => game.name.toLowerCase().includes(word))).sort(sorters[SettingsData.sortBy] ?? sorters.name);
    }

    signal gameOpened(string id)
    signal addRequested
    signal importRequested
    signal settingsRequested
    signal editRequested(var game)
    signal artworkRequested(var game)
    signal removeRequested(var game)

    // Where a game's artwork is on screen, for the page that grows out of it. Null when it is not.
    function artworkRect(id) {
        if (immersive)
            return null;
        const cover = (grid.itemAtIndex(shown.findIndex(game => game.id === id)) as GameTile)?.coverItem;
        if (!cover)
            return null;
        const at = cover.mapToItem(root, 0, 0);
        return at.y + cover.height > grid.y && at.y < height ? Qt.rect(at.x, at.y, cover.width, cover.height) : null;
    }

    Connections {
        target: Games

        function onLoadedChanged() {
            const index = root.shown.findIndex(game => game.id === Games.selected);
            if (index < 1)
                return;
            root.selected = index;
            Qt.callLater(() => {
                if (carousel.item) {
                    carousel.item.select(index);
                    return;
                }
                grid.currentIndex = index;
                grid.revealIndex(index);
            });
        }
    }

    function showMenu(game, at) {
        const local = root.mapFromItem(null, at);
        gameMenu.show(game, local);
    }

    function openMenu() {
        if (carousel.item) {
            carousel.item.openMenu();
            return;
        }
        const tile = grid.currentItem as GameTile;
        if (tile)
            showMenu(tile.game, tile.coverItem.mapToItem(null, tile.coverItem.width / 2, tile.coverItem.height / 2));
    }

    Keys.onPressed: event => {
        if (searchFocused() || event.key !== Qt.Key_Menu && !(event.key === Qt.Key_F10 && event.modifiers & Qt.ShiftModifier))
            return;
        openMenu();
        event.accepted = true;
    }

    GameMenu {
        id: gameMenu

        parent: root
        onOpenRequested: id => root.gameOpened(id)
        onEditRequested: game => root.editRequested(game)
        onArtworkRequested: game => root.artworkRequested(game)
        onRemoveRequested: game => root.removeRequested(game)
    }

    function focusSearch() {
        search.forceActiveFocus();
        search.selectAll();
    }

    // The field that types sits inside the search field, which is no focus scope of its own.
    function searchFocused() {
        for (let item = root.Window.activeFocusItem; item; item = item.parent) {
            if (item === search)
                return true;
        }
        return false;
    }

    // Within the page only, so a view that changes behind a dialog, settings or a search leaves them the keyboard.
    function preferView() {
        if (!searchFocused())
            (immersive ? carousel : grid).focus = true;
    }

    // True when there was a search to end.
    function endSearch() {
        if (search.text === "" && !searchFocused())
            return false;
        search.text = "";
        focusGrid();
        return true;
    }

    function turnView(delta) {
        SettingsData.viewMode = views[(views.indexOf(view) + delta + views.length) % views.length].key;
    }

    function focusGrid() {
        if (importButton.visible) {
            importButton.forceActiveFocus(Qt.TabFocusReason);
            return;
        }
        (carousel.item ?? grid).forceActiveFocus();
    }

    Loader {
        id: carousel

        anchors.fill: parent
        active: root.immersive && !root.asleep
        onLoaded: root.preferView()
        sourceComponent: CarouselView {
            topInset: toolbar.y + toolbar.height
            games: root.shown
            startIndex: root.selected
            onSelected: index => root.selected = Math.max(0, index)
            onOpened: id => root.gameOpened(id)
            onSearchRequested: root.focusSearch()
            onMenuRequested: (game, at) => root.showMenu(game, at)
        }
    }

    Item {
        id: toolbar

        anchors.top: parent.top
        anchors.topMargin: root.topInset
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: Theme.spacingL
        anchors.rightMargin: Theme.spacingL
        height: Theme.fieldHeightLarge

        DSearchField {
            id: search

            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(360, toolbar.width - actions.width - Theme.spacingM)
            placeholderText: I18n.tr("Search games")
            keyForwardTargets: []
            Keys.onDownPressed: root.focusGrid()
            Keys.onEscapePressed: root.endSearch()
            onAccepted: {
                if (root.shown.length > 0)
                    root.gameOpened(root.shown[0].id);
            }
        }

        Row {
            id: actions

            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: Theme.spacingXS

            DActionButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.hiddenCount > 0
                buttonSize: Theme.iconButtonSize
                iconName: root.showingHidden ? "visibility" : "visibility_off"
                tooltipText: root.showingHidden ? I18n.tr("Show the library") : I18n.tr("Show hidden games")
                onClicked: root.showHidden = !root.showingHidden
            }

            DActionButton {
                anchors.verticalCenter: parent.verticalCenter
                buttonSize: Theme.iconButtonSize
                iconName: root.view.icon
                tooltipText: I18n.tr("View")
                onClicked: viewMenu.openAt(0, height)

                DMenu {
                    id: viewMenu

                    Repeater {
                        model: root.views

                        MenuAction {
                            required property var modelData
                            required property int index

                            text: modelData.label
                            iconName: modelData.icon
                            shortcutText: "Ctrl+" + (index + 1)
                            checked: root.view === modelData
                            onClicked: {
                                SettingsData.viewMode = modelData.key;
                                viewMenu.close();
                                root.focusGrid();
                            }
                        }
                    }
                }
            }

            DActionButton {
                id: sortButton

                anchors.verticalCenter: parent.verticalCenter
                buttonSize: Theme.iconButtonSize
                iconName: "sort"
                tooltipText: I18n.tr("Sort")
                onClicked: sortMenu.openAt(0, height)

                DMenu {
                    id: sortMenu

                    Repeater {
                        model: [
                            {
                                "key": "name",
                                "label": I18n.tr("Name")
                            },
                            {
                                "key": "recent",
                                "label": I18n.tr("Last played")
                            },
                            {
                                "key": "playtime",
                                "label": I18n.tr("Playtime")
                            },
                            {
                                "key": "added",
                                "label": I18n.tr("Recently added")
                            }
                        ]

                        MenuAction {
                            required property var modelData

                            text: modelData.label
                            checked: SettingsData.sortBy === modelData.key
                            onClicked: {
                                SettingsData.sortBy = modelData.key;
                                sortMenu.close();
                            }
                        }
                    }
                }
            }

            DActionButton {
                anchors.verticalCenter: parent.verticalCenter
                buttonSize: Theme.iconButtonSize
                iconName: "settings"
                tooltipText: I18n.tr("Settings")
                onClicked: root.settingsRequested()
            }

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Add")
                iconName: "add"
                onClicked: addMenu.openAt(0, height)

                DMenu {
                    id: addMenu

                    MenuAction {
                        text: I18n.tr("Import a folder of games")
                        iconName: "create_new_folder"
                        onClicked: {
                            addMenu.close();
                            root.importRequested();
                        }
                    }

                    MenuAction {
                        text: I18n.tr("Add one game")
                        iconName: "stadia_controller"
                        onClicked: {
                            addMenu.close();
                            root.addRequested();
                        }
                    }
                }
            }
        }
    }

    DLinearProgress {
        id: progress

        anchors.top: toolbar.bottom
        anchors.topMargin: Theme.spacingS
        anchors.left: toolbar.left
        anchors.right: toolbar.right
        visible: Artwork.busy
        value: Artwork.total > 0 ? Artwork.done / Artwork.total : 0
    }

    DGridView {
        id: grid

        readonly property var layout: {
            switch (root.view.key) {
            case "banner":
                return {
                    "kind": "hero",
                    "scale": 2.2,
                    "ratio": 0.46
                };
            case "icon":
                return {
                    "kind": "icon",
                    "scale": 0.65,
                    "ratio": 1
                };
            default:
                return {
                    "kind": "grid",
                    "scale": 1,
                    "ratio": 1.5
                };
            }
        }
        readonly property int columns: Math.max(layout.scale > 1 ? 1 : 2, Math.floor(width / (SettingsData.coverWidth * layout.scale + Theme.spacingL)))

        anchors.top: progress.bottom
        anchors.topMargin: Theme.spacingS
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.leftMargin: Theme.spacingS
        anchors.rightMargin: Theme.spacingS
        visible: !root.immersive && !root.asleep
        focus: true
        clip: true
        onCurrentIndexChanged: {
            if (visible)
                root.selected = Math.max(0, currentIndex);
        }
        onVisibleChanged: {
            if (!visible)
                return;
            root.preferView();
            const wanted = root.selected;
            Qt.callLater(() => {
                currentIndex = wanted;
                revealIndex(wanted);
            });
        }
        keyNavigationEnabled: true
        cellWidth: Math.floor(width / columns)
        cellHeight: Math.round((cellWidth - Theme.spacingL) * layout.ratio) + Theme.spacingL * 2 + Theme.fontSizeMedium * 2
        model: ScriptModel {
            values: root.asleep ? [] : root.shown
            objectProp: "id"
        }

        Keys.onUpPressed: event => {
            event.accepted = currentIndex < columns;
            if (event.accepted)
                root.focusSearch();
        }
        Keys.onReturnPressed: {
            if (currentIndex >= 0 && currentIndex < root.shown.length)
                root.gameOpened(root.shown[currentIndex].id);
        }

        delegate: GameTile {
            id: tile

            required property var modelData
            required property int index

            width: grid.cellWidth
            height: grid.cellHeight
            game: Games.find(modelData.id) ?? modelData
            kind: grid.layout.kind
            ratio: grid.layout.ratio
            current: grid.activeFocus && grid.currentIndex === index
            onOpened: {
                grid.currentIndex = tile.index;
                root.gameOpened(tile.game.id);
            }
            onMenuRequested: at => {
                root.focusGrid();
                grid.currentIndex = tile.index;
                root.showMenu(tile.game, at);
            }
        }
    }

    Column {
        anchors.centerIn: parent
        width: Math.min(parent.width - Theme.spacingXL * 2, 420)
        spacing: Theme.spacingM
        visible: Games.loaded && root.shown.length === 0

        DIcon {
            anchors.horizontalCenter: parent.horizontalCenter
            name: search.text ? "search_off" : "stadia_controller"
            size: 56
            color: Theme.surfaceVariantText
        }

        StyledText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: search.text ? I18n.tr("No game matches \"%1\"").arg(search.text) : I18n.tr("No games yet")
            font.pixelSize: Theme.fontSizeXLarge
            wrapMode: Text.Wrap
        }

        StyledText {
            width: parent.width
            visible: !search.text
            horizontalAlignment: Text.AlignHCenter
            text: I18n.tr("Pick the folder you keep your Linux games in, and choose which ones to add.")
            color: Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }

        DButton {
            id: importButton

            anchors.horizontalCenter: parent.horizontalCenter
            visible: !search.text
            Keys.onUpPressed: root.focusSearch()
            onVisibleChanged: {
                if (visible && grid.activeFocus)
                    forceActiveFocus();
            }
            text: I18n.tr("Import a folder of games")
            iconName: "create_new_folder"
            onClicked: root.importRequested()
        }
    }
}
