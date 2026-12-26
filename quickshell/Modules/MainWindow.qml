pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Modules.Dialogs
import qs.Modules.Gamepad
import qs.Modules.Library
import qs.Modules.Settings
import qs.Services
import qs.Widgets
import "../DCommon/Common/WindowFit.js" as WindowFit

FloatingWindow {
    id: window

    signal handedOver

    property string gameId: ""
    property bool settingsOpen: false
    property int settingsPage: 0
    readonly property int artworkSettings: 1
    readonly property int runnersSettings: 3
    readonly property int systemSettings: 5
    // The gamepad moves in the first one open, so one that opens over another comes before it.
    readonly property var dialogs: [artwork.item, editor.item, discarding.item, installer.item, importer.item, components.item, collection.item, ungrouping.item, prefixDeletion.item, removal.item, steamClosing.item, savesDialog.item?.confirmItem, savesDialog.item, logDialog.item, library.toolbar.downloadsPopup, settings.item?.page?.dialog].filter(dialog => !!dialog)
    readonly property var game: gameId ? Games.find(gameId) : null
    readonly property bool onLibrary: !settingsOpen && !game
    // The game page stays until it has shrunk back into the library.
    property string pageId: ""
    property var pageOrigin: null
    property real openness: gameId ? 1 : 0

    onGameIdChanged: {
        pageOrigin = library.artworkRect(gameId || pageId);
        if (gameId)
            pageId = gameId;
    }

    Behavior on openness {
        enabled: Theme.animationsEnabled

        NumberAnimation {
            duration: window.gameId ? Theme.expressiveDurations.expressiveDefaultSpatial : Theme.expressiveDurations.expressiveFastSpatial
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Theme.expressiveCurves.expressiveSlowEffects
        }
    }

    readonly property bool overArtwork: !settingsOpen && (game !== null || library.immersive)

    title: settingsOpen ? I18n.tr("Settings – Dux Games") : game ? I18n.tr("%1 – Dux Games").arg(game.name) : "Dux Games"
    implicitWidth: WindowFit.width(window, SettingsData.windowWidth)
    implicitHeight: WindowFit.height(window, SettingsData.windowHeight)
    minimumSize: WindowFit.minimumSize(window, 480, 420)
    color: Theme.windowSurface
    surfaceFormat.opaque: false

    // Steam's Game Mode shows one window at a time, filling the screen.
    readonly property bool gamescope: (Quickshell.env("XDG_CURRENT_DESKTOP") ?? "") === "gamescope"

    // Not bindings: the settings only decide how the window opens.
    Component.onCompleted: {
        fullscreen = SettingsData.startFullscreen || gamescope;
        if (!fullscreen)
            maximized = SettingsData.windowMaximized;
    }

    // Compositors keep the small windows of installers behind a fullscreen one.
    readonly property bool givesWay: Installer.showing || Games.toolOpen
    property bool gaveWay: false

    onGivesWayChanged: {
        if (givesWay && fullscreen && !gamescope) {
            gaveWay = true;
            fullscreen = false;
        } else if (!givesWay && gaveWay) {
            gaveWay = false;
            fullscreen = true;
        }
    }

    Connections {
        target: surface.Window.window

        function onActiveChanged() {
            if (surface.Window.active)
                window.wake();
            const item = surface.Window.activeFocusItem;
            if (surface.Window.active && (!item || !item.visible || item === surface))
                window.focusContent();
        }
    }

    // What had the focus can disappear behind a menu or dialog, like a game that gets hidden. Without this nothing
    // would hear the keyboard or gamepad again until the next click.
    Timer {
        readonly property Item focusItem: surface.Window.activeFocusItem

        interval: 100
        repeat: true
        running: surface.Window.active && !window.asleep && (focusItem === null || focusItem.parent === null)
        onTriggered: {
            if (!window.dialogs.some(dialog => dialog.opened))
                window.focusContent();
        }
    }

    readonly property var playing: Games.games.find(game => Games.isRunning(game.id)) ?? null
    // Behind a running game the pictures are dropped, from memory and from the graphics card.
    property bool asleep: false

    onPlayingChanged: {
        if (!playing)
            wake();
    }

    function wake() {
        if (!asleep)
            return;
        asleep = false;
        Qt.callLater(focusContent);
    }

    Timer {
        readonly property bool closes: SettingsData.onLaunch === "tray" && Games.launchedAt > 0

        interval: closes ? 1500 : 4000
        running: window.playing !== null && !surface.Window.active && !window.asleep && !window.settingsOpen
        onTriggered: {
            if (closes) {
                window.handedOver();
                return;
            }
            window.asleep = true;
            Qt.callLater(gc);
        }
    }

    onMaximizedChanged: {
        if (!fullscreen && backingWindowVisible)
            SettingsData.windowMaximized = maximized;
    }
    onWidthChanged: {
        if (!maximized && !fullscreen && backingWindowVisible)
            SettingsData.windowWidth = width;
    }
    onHeightChanged: {
        if (!maximized && !fullscreen && backingWindowVisible)
            SettingsData.windowHeight = height;
    }

    function openSettings(page) {
        settingsPage = page;
        settingsOpen = true;
    }

    function goBack() {
        if (settingsOpen)
            settingsOpen = false;
        else
            gameId = "";
        focusContent();
    }

    function showLibrary() {
        settingsOpen = false;
        gameId = "";
        focusContent();
    }

    readonly property bool menuOpen: appMenu.item?.opened === true

    function addDropped(path) {
        Backend.call("files.dropped", {
            "path": path
        }, result => {
            if (result.error) {
                ToastService.info(I18n.tr("%1 could not be read").arg(path.split("/").pop()));
                return;
            }
            showLibrary();
            switch (result.kind) {
            case "folder":
                importer.get().startWith(path);
                break;
            case "installer":
                installer.get().showFor(path);
                break;
            default:
                editor.get().createFrom(result.platform, path);
            }
        });
    }

    function toggleMenu() {
        appMenu.get().toggle();
    }

    function menuPressed(action) {
        appMenu.item.handle(action);
    }

    function focusContent() {
        if (settingsOpen)
            settings.item.focusStart();
        else if (game)
            gamePage.forceActiveFocus();
        else
            library.focusGrid();
    }

    FloatingWindowControls {
        id: resizeEdges
        targetWindow: window
    }

    FocusScope {
        id: surface

        anchors.fill: parent
        focus: true
        LayoutMirroring.enabled: I18n.isRtl
        LayoutMirroring.childrenInherit: true

        Keys.onEscapePressed: event => {
            event.accepted = !window.onLibrary || library.endSearch();
            if (!window.onLibrary)
                window.goBack();
        }

        Shortcut {
            sequences: [StandardKey.Find]
            enabled: window.onLibrary && !window.menuOpen
            onActivated: library.toolbar.focusSearch()
        }

        Shortcut {
            sequences: [StandardKey.ZoomIn, "Ctrl+="]
            enabled: window.onLibrary && !window.menuOpen
            onActivated: library.resize(1)
        }

        Shortcut {
            sequences: [StandardKey.ZoomOut]
            enabled: window.onLibrary && !window.menuOpen
            onActivated: library.resize(-1)
        }

        Shortcut {
            sequences: ["Ctrl+0"]
            enabled: window.onLibrary && !window.menuOpen
            onActivated: SettingsData.resetToDefault(["coverWidth"])
        }

        // The mouse's side button goes back, as in a browser.
        MouseArea {
            anchors.fill: parent
            z: 1000
            acceptedButtons: Qt.BackButton
            onClicked: {
                if (window.menuOpen)
                    window.toggleMenu();
                else if (!window.onLibrary)
                    window.goBack();
            }
        }

        // A folder dropped on the window is looked through for games, an installer is set up and a game is added.
        DropArea {
            id: drop

            readonly property bool taking: containsDrag && !window.asleep && !window.dialogs.some(dialog => dialog.visible)

            anchors.fill: parent
            keys: ["text/uri-list"]
            onEntered: drag => drag.accepted = drag.hasUrls && drag.urls.some(url => url.toString().startsWith("file://"))
            onDropped: dropped => {
                const url = dropped.urls.find(url => url.toString().startsWith("file://"));
                if (!taking || !url)
                    return;
                dropped.accept();
                window.addDropped(decodeURIComponent(url.toString().slice("file://".length)));
            }
        }

        Rectangle {
            anchors.fill: parent
            anchors.margins: Theme.spacingL
            z: 70
            visible: drop.taking
            radius: Theme.cornerRadiusL
            color: Theme.withAlpha(Theme.primary, 0.12)
            border.width: 2
            border.color: Theme.primary

            Column {
                anchors.centerIn: parent
                spacing: Theme.spacingS

                DIcon {
                    anchors.horizontalCenter: parent.horizontalCenter
                    name: "add_circle"
                    size: Theme.iconSizeLarge * 2
                    color: Theme.primary
                }

                StyledText {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: I18n.tr("Drop a game, an installer or a folder of games")
                    font.pixelSize: Theme.fontSizeLarge
                    color: Theme.primary
                }
            }
        }

        Shortcut {
            sequences: ["Ctrl+Q"]
            onActivated: window.closed()
        }

        Shortcut {
            sequences: ["F11"]
            onActivated: {
                window.gaveWay = false;
                window.fullscreen = !window.fullscreen;
            }
        }

        Shortcut {
            sequences: ["F9"]
            enabled: window.onLibrary && !window.menuOpen && !window.dialogs.some(dialog => dialog?.visible)
            onActivated: library.toggleDetails()
        }

        Instantiator {
            model: library.views

            Shortcut {
                required property var modelData
                required property int index

                sequences: ["Ctrl+" + (index + 1)]
                enabled: window.onLibrary && !window.menuOpen
                onActivated: SettingsData.viewMode = modelData.key
            }
        }

        DWindowHeader {
            id: header

            anchors.top: parent.top
            anchors.left: parent.left
            anchors.right: parent.right
            controls: resizeEdges
            z: 1
            visible: !window.settingsOpen
            // Over artwork the page names the game itself.
            title: window.overArtwork ? "" : window.title
            onCloseRequested: window.closed()
        }

        LibraryPage {
            id: library

            anchors.fill: parent
            topInset: header.height
            asleep: window.asleep
            visible: !window.asleep && !window.settingsOpen && (window.onLibrary || window.openness < 1)
            focus: visible
            onGameOpened: id => window.gameId = id
            onAddRequested: platform => editor.get().create(platform)
            onImportRequested: importer.get().start()
            onInstallRequested: installer.get().show()
            onAppMenuRequested: window.toggleMenu()
            onEditRequested: game => editor.get().edit(game)
            onArtworkRequested: game => Artwork.hasKey ? artwork.get().show(game) : window.openSettings(window.artworkSettings)
            onRemoveRequested: game => removal.get().ask(game)
            onComponentsRequested: game => components.get().show(game)
            onCollectionRequested: game => collection.get().create(game)
            onSavesRequested: game => savesDialog.get().show(game)
            onLogsRequested: game => logDialog.get().show(game)
            onPrefixDeletionRequested: game => prefixDeletion.get().ask(game)
            onRenameRequested: name => collection.get().rename(name)
            onDeleteRequested: name => ungrouping.get().ask(name)
        }

        // The page grows out of the artwork that was clicked, and fades where there is none to grow from.
        ClippingRectangle {
            id: reveal

            readonly property real progress: window.openness
            readonly property var origin: window.pageOrigin ?? Qt.rect(0, 0, surface.width, surface.height)

            function between(from, to) {
                return from + (to - from) * progress;
            }

            x: between(origin.x, 0)
            y: between(origin.y, 0)
            width: between(origin.width, surface.width)
            height: between(origin.height, surface.height)
            radius: window.pageOrigin ? between(Theme.cornerRadiusL, 0) : 0
            color: Theme.hostSurface
            opacity: window.pageOrigin ? 1 : progress
            visible: progress > 0 && !window.settingsOpen && !window.asleep
            enabled: window.game !== null

            Loader {
                id: gamePage

                x: (reveal.width - width) / 2
                y: (reveal.height - height) / 2
                width: surface.width
                height: surface.height
                scale: Math.max(reveal.width / width, reveal.height / height)
                active: window.openness > 0 && !window.asleep && Games.find(window.pageId) !== null
                focus: active
                sourceComponent: GamePage {
                    arrival: window.openness
                    topInset: header.height
                    game: Games.find(window.pageId)
                    onBackRequested: window.goBack()
                    onEditRequested: editor.get().edit(window.game)
                    onArtworkRequested: artwork.get().show(window.game)
                    onRemoveRequested: removal.get().ask(window.game)
                    onCollectionRequested: collection.get().create(window.game)
                    onSavesRequested: savesDialog.get().show(window.game)
                    onLogsRequested: logDialog.get().show(window.game)
                    onSettingsRequested: window.openSettings(window.artworkSettings)
                }
            }

            GameArt {
                anchors.fill: parent
                visible: window.pageOrigin !== null && opacity > 0
                opacity: 1 - Math.min(1, reveal.progress * 2.2)
                game: Games.find(window.pageId)
                kind: library.artKind
                shownSize: Math.max(reveal.origin.width, reveal.origin.height)
            }
        }

        PlayingNotice {
            anchors.fill: parent
            visible: window.asleep && !window.settingsOpen
            game: window.playing
        }

        Loader {
            id: settings

            anchors.fill: parent
            anchors.bottomMargin: Gamepad.bottomInset
            active: window.settingsOpen
            focus: active
            sourceComponent: SettingsView {
                windowControls: resizeEdges
                hostWindow: window
                currentTabIndex: window.settingsPage
                onCloseRequested: window.goBack()
                onWindowCloseRequested: window.closed()
            }
            onLoaded: item.focusStart()
        }

        PadHints {
            id: hints

            readonly property var select: ["accept", I18n.tr("Select")]

            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            z: 60
            visible: Gamepad.hinting && !window.asleep
            showsMenu: !window.menuOpen && navigator.where !== "form" && navigator.where !== "menu"
            inSettings: window.settingsOpen
            hints: {
                if (window.menuOpen)
                    return [select, ["menu", I18n.tr("Library")], ["settings", I18n.tr("Settings")], ["play", window.fullscreen ? I18n.tr("Leave fullscreen") : I18n.tr("Fullscreen")], ["back", I18n.tr("Close")]];
                switch (navigator.where) {
                case "form":
                    const dialog = window.dialogs.find(dialog => dialog.visible);
                    if (dialog?.padHints)
                        return dialog.padHints;
                    const main = dialog?.mainAction;
                    return [select, ...(main ? [["settings", main.text]] : []), ["back", I18n.tr("Cancel")]];
                case "menu":
                    return [select, ["back", I18n.tr("Close")]];
                case "settings":
                    return [select, [["previous", "next"], I18n.tr("Pages")], ["back", I18n.tr("Back")]];
                }
                const target = window.game ?? library.shown[library.selected];
                const play = ["play", !target || !Games.isRunning(target.id) ? I18n.tr("Play") : Games.canForce(target.id) ? I18n.tr("Force stop") : I18n.tr("Stop")];
                if (window.game)
                    return [select, play, ["back", I18n.tr("Back")]];
                return [["accept", I18n.tr("Open")], play, ["menu", I18n.tr("Options")], ...(library.groups.length > 0 ? [[["previous", "next"], I18n.tr("Tabs")]] : []), [["previousGroup", "nextGroup"], I18n.tr("View")]];
            }

            Binding {
                target: Gamepad
                property: "hintsHeight"
                value: hints.visible ? hints.height : 0
            }
        }

        PadNavigator {
            id: navigator

            anchors.fill: parent
            hostWindow: window
            surface: surface
            library: library
            settings: settings
            dialogs: window.dialogs
        }

        OnDemand {
            id: appMenu

            sourceComponent: AppMenu {
                parent: surface
                hostWindow: window
            }
        }

        OnDemand {
            id: editor

            sourceComponent: GameEditor {
                onArtworkRequested: kind => artwork.get().showFor(this, kind)
            }
        }

        Connections {
            target: Installer

            function onFinished() {
                installer.get().show();
            }
        }

        OnDemand {
            id: installer

            sourceComponent: InstallDialog {
                onAddRequested: choice => editor.get().addInstalled(Installer.current, choice)
                onDiscardRequested: Games.isWindows(Installer.current) ? discarding.get().open() : Games.call("install.discard", {})
            }
        }

        OnDemand {
            id: discarding

            sourceComponent: ConfirmDialog {
                title: I18n.tr("Delete the new prefix?")
                message: I18n.tr("Everything the installer put in it is deleted. Files outside of it stay where they are.")
                onConfirmed: Games.call("install.discard", {})
            }
        }

        OnDemand {
            id: savesDialog

            sourceComponent: SavesDialog {}
        }

        OnDemand {
            id: logDialog

            sourceComponent: LogDialog {}
        }

        OnDemand {
            id: importer

            sourceComponent: ImportDialog {}
        }

        OnDemand {
            id: components

            sourceComponent: ComponentsDialog {}
        }

        OnDemand {
            id: collection

            sourceComponent: CollectionDialog {
                onNamed: (from, to) => library.followRename(from, to)
            }
        }

        OnDemand {
            id: ungrouping

            sourceComponent: ConfirmDialog {
                property string name: ""

                function ask(collection) {
                    name = collection;
                    open();
                }

                title: I18n.tr("Delete %1?").arg(name)
                message: I18n.tr("Its games stay in the library.")
                onConfirmed: Games.call("collections.rename", {
                    "from": name,
                    "to": ""
                })
            }
        }

        OnDemand {
            id: artwork

            sourceComponent: ArtworkDialog {
                onSettingsRequested: {
                    close();
                    window.openSettings(window.artworkSettings);
                }
            }
        }

        OnDemand {
            id: removal

            sourceComponent: ConfirmDialog {
                property var game: null
                property bool deletePrefix: false
                property bool backUp: true

                function ask(target) {
                    game = target;
                    deletePrefix = false;
                    backUp = true;
                    title = I18n.tr("Remove %1?").arg(target.name);
                    open();
                }

                message: I18n.tr("Its playtime, artwork and logs are deleted. The game's own files stay where they are.")
                confirmText: deletePrefix ? I18n.tr("Remove and delete prefix") : I18n.tr("Remove")
                onConfirmed: {
                    const name = game.name;
                    if (deletePrefix)
                        ToastService.show(I18n.tr("Removing %1 and deleting its prefix…").arg(name), {
                            "duration": 600000
                        });
                    Games.call("games.remove", {
                        "id": game.id,
                        "deletePrefix": deletePrefix,
                        "backUp": backUp
                    }, result => {
                        ToastService.info(I18n.tr("Removed %1").arg(name));
                        if (result.leftInSteam)
                            ToastService.show(I18n.tr("Steam still lists this game. Remove it there too."), {
                                "duration": 6000
                            });
                        if (window.gameId)
                            window.goBack();
                    });
                }

                PrefixChoices {
                    game: removal.item?.game ?? null
                    asking: true
                    deleting: removal.item?.deletePrefix ?? false
                    backUp: removal.item?.backUp ?? true
                    onDeletingToggled: checked => removal.item.deletePrefix = checked
                    onBackUpToggled: checked => removal.item.backUp = checked
                }
            }
        }

        OnDemand {
            id: prefixDeletion

            sourceComponent: ConfirmDialog {
                property var game: null
                property bool backUp: true

                function ask(target) {
                    game = target;
                    backUp = true;
                    title = I18n.tr("Delete the prefix of %1?").arg(target.name);
                    open();
                }

                message: I18n.tr("The game stays. Its next start makes a new prefix, as on a first start.")
                confirmText: I18n.tr("Delete prefix")
                onConfirmed: {
                    const name = game.name;
                    ToastService.show(I18n.tr("Deleting the prefix of %1…").arg(name), {
                        "duration": 600000
                    });
                    Games.call("games.deletePrefix", {
                        "id": game.id,
                        "backUp": backUp
                    }, () => ToastService.info(I18n.tr("Deleted the prefix of %1").arg(name)));
                }

                PrefixChoices {
                    game: prefixDeletion.item?.game ?? null
                    deleting: true
                    backUp: prefixDeletion.item?.backUp ?? true
                    onBackUpToggled: checked => prefixDeletion.item.backUp = checked
                }
            }
        }

        Connections {
            target: Games

            function onSteamCloseNeeded(game, listed) {
                steamClosing.get().ask(game, listed);
            }

            function onRemoveAsked(game) {
                removal.get().ask(game);
            }

            function onSystemAsked() {
                window.openSettings(window.systemSettings);
            }
        }

        OnDemand {
            id: steamClosing

            sourceComponent: ConfirmDialog {
                property var game: null
                property bool listed: false

                function ask(target, add) {
                    game = target;
                    listed = add;
                    open();
                }

                title: I18n.tr("Restart Steam?")
                message: (listed ? I18n.tr("Steam has to be closed to add %1. It opens again by itself.") : I18n.tr("Steam has to be closed to remove %1. It opens again by itself.")).arg(game?.name ?? "")
                confirmText: I18n.tr("Restart")
                danger: false
                onConfirmed: Games.setInSteam(game, listed, true)
            }
        }

        Toast {
            anchors.fill: parent
        }

        // Starts following backups, which show in the toast while they are made.
        Connections {
            target: Backups
        }
    }
}
