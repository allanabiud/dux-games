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
    readonly property int runnersSettings: 2
    readonly property int systemSettings: 4
    readonly property var dialogs: [artwork.item, editor.item, discarding.item, installer.item, importer.item, components.item, collection.item, ungrouping.item, removal.item, steamClosing.item, library.toolbar.downloadsPopup, settings.item?.page?.dialog].filter(dialog => !!dialog)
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

    title: settingsOpen ? I18n.tr("Settings") : game ? game.name : I18n.tr("Games")
    implicitWidth: WindowFit.width(window, SettingsData.windowWidth)
    implicitHeight: WindowFit.height(window, SettingsData.windowHeight)
    minimumSize: WindowFit.minimumSize(window, 480, 420)
    color: Theme.windowSurface
    surfaceFormat.opaque: false

    // Not a binding: the setting only decides how the window opens.
    Component.onCompleted: fullscreen = SettingsData.startFullscreen

    // Compositors keep the small windows of installers behind a fullscreen one.
    readonly property bool givesWay: Installer.showing || Games.toolOpen
    property bool gaveWay: false

    onGivesWayChanged: {
        if (givesWay && fullscreen) {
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
            enabled: window.onLibrary
            onActivated: library.toolbar.focusSearch()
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

        Instantiator {
            model: library.views

            Shortcut {
                required property var modelData
                required property int index

                sequences: ["Ctrl+" + (index + 1)]
                enabled: window.onLibrary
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
            onSettingsRequested: window.openSettings(0)
            onEditRequested: game => editor.get().edit(game)
            onArtworkRequested: game => Artwork.hasKey ? artwork.get().show(game) : window.openSettings(window.artworkSettings)
            onRemoveRequested: game => removal.get().ask(game)
            onComponentsRequested: game => components.get().show(game)
            onCollectionRequested: game => collection.get().create(game)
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
            anchors.bottomMargin: Gamepad.keyboardHeight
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
            readonly property bool fits: window.onLibrary ? library.toolbar.room > width : surface.width > width + Theme.iconButtonSize * 4

            x: window.onLibrary ? library.toolbar.middle - width / 2 : (surface.width - width) / 2
            y: window.onLibrary ? header.height + (Theme.fieldHeightLarge - height) / 2 : Math.max(header.height, Theme.spacingL)
            visible: Gamepad.hinting && fits && !window.settingsOpen && !window.asleep
            hints: window.onLibrary ? [[Gamepad.labels.accept, I18n.tr("Open")], [Gamepad.labels.play, I18n.tr("Play")], [Gamepad.labels.menu, I18n.tr("Game options")], [Gamepad.labels.previous + " " + Gamepad.labels.next, I18n.tr("View")], ...(library.toolbar.room > 660 ? [[Gamepad.labels.settings, I18n.tr("Settings")]] : []), [Gamepad.labels.more, I18n.tr("Menu")]] : [[Gamepad.labels.accept, I18n.tr("Select")], [Gamepad.labels.play, I18n.tr("Play")], [Gamepad.labels.back, I18n.tr("Back")]]
        }

        PadNavigator {
            anchors.fill: parent
            hostWindow: window
            surface: surface
            library: library
            settings: settings
            dialogs: window.dialogs
            menu: appMenu
        }

        OnDemand {
            id: appMenu

            sourceComponent: AppMenu {
                parent: surface
                hostWindow: window
                library: library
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
                property string removedId: ""
                property string prefix: ""
                property bool insidePrefix: false
                property bool deletePrefix: false

                function ask(game) {
                    removedId = game.id;
                    prefix = game.ownsPrefix ? game.prefix : "";
                    insidePrefix = prefix !== "" && game.exec.startsWith(prefix + "/");
                    deletePrefix = false;
                    title = I18n.tr("Remove %1?").arg(game.name);
                    open();
                }

                message: I18n.tr("Its playtime, artwork and logs are deleted. The game's own files stay where they are.")
                confirmText: I18n.tr("Remove")
                onConfirmed: Games.call("games.remove", {
                    "id": removedId,
                    "deletePrefix": deletePrefix
                }, result => {
                    if (result.leftInSteam)
                        ToastService.show(I18n.tr("Steam still lists this game. Remove it there too."), {
                            "duration": 6000
                        });
                    if (window.gameId)
                        window.goBack();
                })

                SettingsGroup {
                    visible: removal.item?.prefix !== ""

                    SettingsToggleRow {
                        text: I18n.tr("Delete its Windows prefix too")
                        description: removal.item?.insidePrefix ? I18n.tr("The game itself and its saves are in there") : I18n.tr("Saves are often in there")
                        checked: removal.item?.deletePrefix ?? false
                        onToggled: checked => removal.item.deletePrefix = checked
                    }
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
    }
}
