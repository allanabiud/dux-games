pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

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
            "key": "list",
            "label": I18n.tr("List"),
            "icon": "view_list"
        },
        {
            "key": "carousel",
            "label": I18n.tr("Carousel"),
            "icon": "view_carousel"
        }
    ]
    readonly property var view: views.find(view => view.key === SettingsData.viewMode) ?? views[0]
    readonly property string artKind: grid.layout.kind
    property alias toolbar: toolbar
    property alias tabs: bar
    readonly property bool immersive: view.key === "carousel" && shown.length > 0
    readonly property int hiddenCount: Games.games.filter(game => game.hidden).length
    readonly property var sorters: ({
            "name": (a, b) => a.name.localeCompare(b.name),
            "recent": (a, b) => (b.lastPlayed || 0) - (a.lastPlayed || 0) || a.name.localeCompare(b.name),
            "playtime": (a, b) => (b.playtime || 0) - (a.playtime || 0) || a.name.localeCompare(b.name),
            "added": (a, b) => b.added - a.added || a.name.localeCompare(b.name)
        })
    property string wantedPlatform: ""
    // The games of every tab but Hidden.
    readonly property var here: Games.games.filter(game => !game.hidden)
    // The tab: empty for every game, "favorites", "hidden", or a collection behind "in:". Falls back to every game when it has none left.
    property string wantedGroup: ""
    readonly property string group: groups.some(entry => entry.key === wantedGroup) ? wantedGroup : ""
    readonly property bool showingHidden: group === "hidden"
    readonly property var groups: {
        const favorites = here.filter(game => game.favorite).length;
        const collections = Games.collections.map(name => ({
                    "key": "in:" + name,
                    "label": name,
                    "count": here.filter(game => Games.isIn(game, name)).length
                })).filter(entry => entry.count > 0);
        if (favorites === 0 && collections.length === 0 && hiddenCount === 0)
            return [];
        return [
            {
                "key": "",
                "label": I18n.tr("All"),
                "count": here.length
            },
            ...(favorites > 0 ? [
                {
                    "key": "favorites",
                    "label": I18n.tr("Favorites"),
                    "icon": "star",
                    "count": favorites
                }
            ] : []),
            ...collections,
            ...(hiddenCount > 0 ? [
                {
                    "key": "hidden",
                    "label": I18n.tr("Hidden"),
                    "icon": "visibility_off",
                    "count": hiddenCount
                }
            ] : [])
        ];
    }

    onGroupChanged: {
        selected = 0;
        grid.currentIndex = 0;
        carousel.item?.select(0);
    }

    function inGroup(game, group) {
        switch (group) {
        case "":
            return true;
        case "favorites":
            return game.favorite === true;
        }
        return Games.isIn(game, group.slice(3));
    }

    function followRename(from, to) {
        if (wantedGroup === "in:" + from)
            wantedGroup = "in:" + (Games.collections.find(name => name.toLowerCase() === to.toLowerCase()) ?? to);
    }

    readonly property var grouped: showingHidden ? Games.games.filter(game => game.hidden) : here.filter(game => inGroup(game, group))
    readonly property bool hasBothPlatforms: {
        const here = grouped;
        return here.some(game => Games.isWindows(game)) && here.some(game => !Games.isWindows(game));
    }
    readonly property string platform: hasBothPlatforms ? wantedPlatform : ""
    readonly property var searched: platform === "" ? grouped : grouped.filter(game => Games.isWindows(game) === (platform === "windows"))
    readonly property var shown: {
        const words = toolbar.searchText.trim().toLowerCase().split(/\s+/);
        return searched.filter(game => words.every(word => game.name.toLowerCase().includes(word))).sort(sorters[SettingsData.sortBy] ?? sorters.name);
    }

    signal gameOpened(string id)
    signal addRequested(string platform)
    signal importRequested
    signal installRequested
    signal appMenuRequested
    signal editRequested(var game)
    signal artworkRequested(var game)
    signal removeRequested(var game)
    signal componentsRequested(var game)
    signal collectionRequested(var game)
    signal savesRequested(var game)
    signal prefixDeletionRequested(var game)
    signal renameRequested(string collection)
    signal deleteRequested(string collection)

    // Where a game's artwork is on screen, for the page that grows out of it. Null when it is not.
    function artworkRect(id) {
        if (immersive)
            return null;
        const cover = grid.itemAtIndex(shown.findIndex(game => game.id === id))?.coverItem;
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

    function showMenu(game, art) {
        const at = art.mapToItem(root, 0, 0);
        gameMenu.get().showBeside(game, Qt.rect(at.x, at.y, art.width, art.height));
    }

    function openMenu() {
        if (carousel.item) {
            carousel.item.openMenu();
            return;
        }
        const tile = grid.currentItem;
        if (tile?.game)
            showMenu(tile.game, grid.listed ? tile : tile.coverItem);
    }

    // Bigger or smaller artwork, a column at a time and as far as the setting goes.
    function resize(delta) {
        let width = SettingsData.coverWidth + delta * Theme.coverWidthStep;
        if (!immersive) {
            if (grid.listed)
                return;
            const columns = Math.max(1, grid.columns - delta);
            width = (grid.width / (columns + 0.5) - Theme.spacingL) / grid.layout.scale;
        }
        zooming.restart();
        SettingsData.set("coverWidth", Math.round(Math.max(Theme.coverWidthMin, Math.min(Theme.coverWidthMax, width))));
    }

    // The tiles grow and shrink only while the size is being changed, not while the window is resized.
    Timer {
        id: zooming
        interval: Theme.expressiveDurations.expressiveDefaultSpatial
    }

    Keys.onPressed: event => {
        if (toolbar.searchFocused())
            return;
        // Typing anywhere in the library searches it.
        if (event.text.trim() !== "" && !/[\x00-\x1f\x7f]/.test(event.text) && !(event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier))) {
            toolbar.focusSearch();
            toolbar.searchText += event.text;
            event.accepted = true;
            return;
        }
        if (event.key !== Qt.Key_Menu && !(event.key === Qt.Key_F10 && event.modifiers & Qt.ShiftModifier))
            return;
        openMenu();
        event.accepted = true;
    }

    OnDemand {
        id: gameMenu

        sourceComponent: GameMenu {
            parent: root
            onOpenRequested: id => root.gameOpened(id)
            onEditRequested: game => root.editRequested(game)
            onArtworkRequested: game => root.artworkRequested(game)
            onRemoveRequested: game => root.removeRequested(game)
            onComponentsRequested: game => root.componentsRequested(game)
            onCollectionRequested: game => root.collectionRequested(game)
            onSavesRequested: game => root.savesRequested(game)
            onPrefixDeletionRequested: game => root.prefixDeletionRequested(game)
        }
    }

    // Within the page only, so a view that changes behind a dialog, settings or a search leaves them the keyboard.
    function preferView() {
        if (!toolbar.searchFocused() && !bar.activeFocus)
            (immersive ? carousel : grid).focus = true;
    }

    // True when there was a search to end.
    function endSearch() {
        if (toolbar.searchText === "" && !toolbar.searchFocused())
            return false;
        toolbar.searchText = "";
        focusGrid();
        return true;
    }

    function focusAbove() {
        if (bar.visible)
            bar.forceActiveFocus(Qt.TabFocusReason);
        else
            toolbar.focusSearch();
    }

    // False when there are no collections to go through.
    function turnGroup(delta) {
        if (groups.length === 0)
            return false;
        const at = groups.findIndex(entry => entry.key === group);
        wantedGroup = groups[(at + delta + groups.length) % groups.length].key;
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
            topInset: bar.y + bar.height
            games: root.shown
            startIndex: root.selected
            onSelected: index => root.selected = Math.max(0, index)
            onOpened: id => root.gameOpened(id)
            onSearchRequested: root.focusAbove()
            onMenuRequested: (game, card) => root.showMenu(game, card)
        }
    }

    LibraryToolbar {
        id: toolbar

        anchors.top: parent.top
        anchors.topMargin: root.topInset
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: Theme.spacingL
        anchors.rightMargin: Theme.spacingL
        views: root.views
        view: root.view
        onAppMenuRequested: root.appMenuRequested()
        gameCount: root.searched.length
        onLeaveRequested: bar.visible ? root.focusAbove() : root.focusGrid()
        onSearchEnded: root.endSearch()
        onSearchAccepted: {
            if (root.shown.length > 0)
                root.gameOpened(root.shown[0].id);
        }
        onImportRequested: root.importRequested()
        onInstallRequested: root.installRequested()
        onAddRequested: platform => root.addRequested(platform)
        platform: root.platform
        canChoosePlatform: root.hasBothPlatforms
        onPlatformChosen: platform => {
            root.wantedPlatform = platform;
            root.focusGrid();
        }
    }

    CollectionBar {
        id: bar

        anchors.top: toolbar.bottom
        anchors.topMargin: visible ? Theme.spacingS : 0
        anchors.left: toolbar.left
        anchors.right: toolbar.right
        height: visible ? implicitHeight : 0
        visible: root.groups.length > 0
        entries: root.groups
        current: root.group
        overArtwork: root.immersive
        onChosen: key => root.wantedGroup = key
        onUpRequested: toolbar.focusSearch()
        onDownRequested: root.focusGrid()
        onRenameRequested: collection => root.renameRequested(collection)
        onDeleteRequested: collection => root.deleteRequested(collection)
    }

    DLinearProgress {
        id: progress

        anchors.top: bar.bottom
        anchors.topMargin: Theme.spacingS
        anchors.left: toolbar.left
        anchors.right: toolbar.right
        visible: Artwork.busy
        value: Artwork.total > 0 ? Artwork.done / Artwork.total : 0
    }

    DGridView {
        id: grid

        // The carousel shows the games itself.
        readonly property bool used: !root.asleep && root.view.key !== "carousel"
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
            case "list":
                return {
                    "kind": "list",
                    "scale": 1,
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
        readonly property bool listed: layout.kind === "list"
        readonly property int columns: listed ? 1 : Math.max(layout.scale > 1 ? 1 : 2, Math.floor(width / (SettingsData.coverWidth * layout.scale + Theme.spacingL)))
        // The columns after the name in the list, which a narrow window leaves out.
        readonly property bool wideList: width > 640
        readonly property real listColumn: Math.round(Math.max(110, Math.min(170, width * 0.14)))

        anchors.top: progress.bottom
        anchors.topMargin: Theme.spacingS
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.leftMargin: Theme.spacingS
        anchors.rightMargin: Theme.spacingS
        bottomMargin: Gamepad.hintsHeight
        // A lifted cover and its ring reach past the cell, so the first row and the side columns get room.
        readonly property real across: width / columns
        readonly property real grown: (Theme.coverLift - 1) / 2
        readonly property real reach: Theme.currentRingRoom * Theme.coverLift + grown * across
        topMargin: listed ? 0 : Math.max(0, Math.ceil(Theme.currentRingRoom * Theme.coverLift + grown * across * layout.ratio - Theme.spacingS))
        leftMargin: listed ? 0 : Math.max(0, Math.ceil(reach - Theme.spacingL / 2))
        rightMargin: leftMargin
        visible: !root.immersive && !root.asleep

        Behavior on cellWidth {
            enabled: Theme.animationsEnabled && zooming.running
            NumberAnimation {
                duration: Theme.expressiveDurations.expressiveDefaultSpatial
                easing.type: Easing.OutCubic
            }
        }

        Behavior on cellHeight {
            enabled: Theme.animationsEnabled && zooming.running
            NumberAnimation {
                duration: Theme.expressiveDurations.expressiveDefaultSpatial
                easing.type: Easing.OutCubic
            }
        }

        focus: true
        clip: true
        onCurrentIndexChanged: {
            if (used && currentIndex >= 0)
                root.selected = currentIndex;
            Qt.callLater(keepClear);
        }

        // The view runs on under the hint bar, so the current game is kept above it with room for its ring.
        function keepClear() {
            const item = currentItem;
            if (!item)
                return;
            const top = item.y - Math.max(Theme.currentRingRoom, topMargin);
            const bottom = item.y + item.height + Theme.currentRingRoom;
            const shown = height - Gamepad.hintsHeight;
            let y = contentY;
            if (bottom > y + shown)
                y = bottom - shown;
            if (top < y + revealInsetTop)
                y = top - revealInsetTop;
            contentY = Math.max(originY - topMargin, Math.min(originY + contentHeight + bottomMargin - height, y));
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
        cellWidth: Math.floor((width - leftMargin - rightMargin) / columns)
        cellHeight: listed ? Theme.listItemHeight : Math.round((cellWidth - Theme.spacingL) * layout.ratio) + Theme.spacingL * 2 + Theme.fontSizeMedium * 2
        model: ScriptModel {
            values: grid.used ? root.shown : []
            objectProp: "id"
        }

        Keys.onUpPressed: event => {
            event.accepted = currentIndex < columns;
            if (event.accepted)
                root.focusAbove();
        }

        Keys.onReturnPressed: {
            if (currentIndex >= 0 && currentIndex < root.shown.length)
                root.gameOpened(root.shown[currentIndex].id);
        }

        header: listed ? listHeader : null
        delegate: listed ? gameRow : gameTile

        Component {
            id: gameTile

            GameTile {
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
                onMenuRequested: () => {
                    root.focusGrid();
                    grid.currentIndex = tile.index;
                    root.showMenu(tile.game, tile.coverItem);
                }
            }
        }

        Component {
            id: gameRow

            GameRow {
                id: row

                required property var modelData
                required property int index

                width: grid.cellWidth
                height: grid.cellHeight
                game: Games.find(modelData.id) ?? modelData
                columnWidth: grid.listColumn
                wide: grid.wideList
                current: grid.activeFocus && grid.currentIndex === index
                onOpened: {
                    grid.currentIndex = row.index;
                    root.gameOpened(row.game.id);
                }
                onMenuRequested: () => {
                    root.focusGrid();
                    grid.currentIndex = row.index;
                    root.showMenu(row.game, row);
                }
            }
        }

        // Each heading sorts by its column.
        Component {
            id: listHeader

            Item {
                width: grid.width
                height: Theme.buttonHeightS + Theme.spacingS

                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: Theme.iconButtonSize + Theme.spacingM + Theme.spacingS
                    anchors.verticalCenter: parent.verticalCenter

                    Repeater {
                        model: grid.wideList ? [[I18n.tr("From"), ""], [I18n.tr("Playtime"), "playtime"], [I18n.tr("Last played"), "recent"]] : [[I18n.tr("Playtime"), "playtime"]]

                        SortHeading {
                            required property var modelData

                            width: grid.listColumn
                            text: modelData[0]
                            sortKey: modelData[1]
                        }
                    }
                }

                SortHeading {
                    anchors.left: parent.left
                    anchors.leftMargin: Theme.spacingM + Theme.iconSizeLarge + Theme.spacingS + Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    width: implicitWidth
                    text: I18n.tr("Name")
                    sortKey: "name"
                }
            }
        }
    }

    // With no games yet, the ways to bring some in. Importing finds those of Steam, Lutris, Heroic and folders.
    Column {
        readonly property bool welcoming: !toolbar.searchText && Games.games.length === 0

        anchors.centerIn: parent
        width: Math.min(parent.width - Theme.spacingXL * 2, 520)
        spacing: Theme.spacingM
        visible: Games.loaded && root.shown.length === 0

        DIcon {
            anchors.horizontalCenter: parent.horizontalCenter
            name: toolbar.searchText ? "search_off" : "stadia_controller"
            size: 56
            color: parent.welcoming ? Theme.primary : Theme.surfaceVariantText
        }

        StyledText {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: toolbar.searchText ? I18n.tr("No game matches \"%1\"").arg(toolbar.searchText) : parent.welcoming ? I18n.tr("Welcome to Dux Games") : I18n.tr("No games here")
            font.pixelSize: Theme.fontSizeXLarge
            font.weight: Theme.fontWeightMedium
            wrapMode: Text.Wrap
        }

        StyledText {
            width: parent.width
            visible: !toolbar.searchText
            horizontalAlignment: Text.AlignHCenter
            text: I18n.tr("Bring in your games from Steam, Lutris, Heroic or a folder.")
            color: Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }

        Item {
            width: 1
            height: Theme.spacingS
        }

        DButton {
            id: importButton

            anchors.horizontalCenter: parent.horizontalCenter
            visible: !toolbar.searchText
            Keys.onUpPressed: toolbar.focusSearch()
            onVisibleChanged: {
                if (visible && grid.activeFocus)
                    forceActiveFocus();
            }
            text: I18n.tr("Import games")
            iconName: "create_new_folder"
            onClicked: root.importRequested()
        }

        StyledText {
            width: parent.width
            visible: parent.welcoming
            horizontalAlignment: Text.AlignHCenter
            topPadding: Theme.spacingM
            text: I18n.tr("Or add one yourself")
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
        }

        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            visible: parent.welcoming
            spacing: Theme.spacingS

            DButton {
                variant: "tonal"
                text: I18n.tr("Linux game")
                iconName: "add"
                onClicked: root.addRequested("")
            }

            DButton {
                variant: "tonal"
                text: I18n.tr("Windows game")
                iconName: "add"
                onClicked: root.addRequested("windows")
            }

            DButton {
                variant: "tonal"
                text: I18n.tr("Game installer")
                iconName: "install_desktop"
                onClicked: root.installRequested()
            }
        }
    }

    // Over the views, so Ctrl with the wheel reaches it before they scroll. It takes no clicks, and without Ctrl the
    // wheel goes on to them.
    MouseArea {
        anchors.fill: parent
        anchors.topMargin: root.topInset
        // Fine wheels and touchpads send small turns, which add up to a step a notch at a time.
        property real turned: 0

        acceptedButtons: Qt.NoButton
        onWheel: wheel => {
            wheel.accepted = (wheel.modifiers & Qt.ControlModifier) !== 0;
            if (!wheel.accepted)
                return;
            turned += wheel.angleDelta.y;
            if (Math.abs(turned) < 120)
                return;
            root.resize(turned > 0 ? 1 : -1);
            turned = 0;
        }
    }
}
