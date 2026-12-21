import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// What can be done with one game of the library.
DMenu {
    id: root

    property string gameId: ""
    readonly property var game: Games.find(gameId)
    readonly property bool running: Games.isRunning(gameId)

    signal openRequested(string id)
    signal editRequested(var game)
    signal artworkRequested(var game)
    signal removeRequested(var game)
    signal componentsRequested(var game)
    signal collectionRequested(var game)

    function show(target, at) {
        gameId = target.id;
        openAt(at.x, at.y);
    }

    readonly property DMenu tools: DMenu {
        parent: root.parent

        Action {
            enabled: !root.running
            iconName: "terminal"
            text: I18n.tr("Run a file")
            run: game => Games.pickTool(game)
        }

        Action {
            enabled: !root.running
            iconName: "tune"
            text: I18n.tr("Wine settings (winecfg)")
            run: game => Games.runTool(game)
        }

        Action {
            enabled: !root.running
            iconName: "extension"
            text: I18n.tr("Components (winetricks)")
            run: game => root.componentsRequested(game)
        }

        Action {
            enabled: root.game?.hasPrefix === true
            iconName: "folder_open"
            text: I18n.tr("Open prefix folder")
            run: game => Qt.openUrlExternally(Paths.fileUrl(game.prefix))
        }
    }

    readonly property CollectionsMenu collections: CollectionsMenu {
        parent: root.parent
        game: root.game
        onNewRequested: game => root.collectionRequested(game)
    }

    component Action: MenuAction {
        property var run: null

        onClicked: {
            const target = root.game;
            root.close();
            if (target)
                run(target);
        }
    }

    Action {
        enabled: !Games.isStopping(root.gameId)
        iconName: root.running ? "stop" : "play_arrow"
        text: !root.running ? I18n.tr("Play") : Games.isStopping(root.gameId) ? I18n.tr("Stopping…") : Games.canForce(root.gameId) ? I18n.tr("Force stop") : I18n.tr("Stop")
        run: game => Games.toggle(game)
    }

    Action {
        iconName: "info"
        text: I18n.tr("Details")
        run: game => root.openRequested(game.id)
    }

    DMenuDivider {}

    Action {
        iconName: "star"
        text: root.game?.favorite ? I18n.tr("Remove from favorites") : I18n.tr("Add to favorites")
        run: game => Games.setFavorite(game, !game.favorite)
    }

    MenuAction {
        id: collectionsRow

        iconName: "collections_bookmark"
        text: I18n.tr("Collections")
        submenu: true
        onClicked: root.openSubmenu(root.collections, collectionsRow)
    }

    DMenuDivider {}

    Action {
        iconName: "edit"
        text: I18n.tr("Edit")
        run: game => root.editRequested(game)
    }

    Action {
        iconName: "image"
        text: I18n.tr("Artwork")
        run: game => root.artworkRequested(game)
    }

    Action {
        visible: !root.game?.launcher
        iconName: "folder_open"
        text: I18n.tr("Open game folder")
        run: game => Qt.openUrlExternally(Paths.fileUrl(game.dir || game.exec.replace(/\/[^\/]*$/, "")))
    }

    Action {
        visible: !!root.game?.logs
        iconName: "description"
        text: I18n.tr("Open logs")
        run: game => Qt.openUrlExternally(Paths.fileUrl(game.logs))
    }

    MenuAction {
        id: toolsRow

        visible: Games.isWindows(root.game) && !root.game.launcher
        iconName: "build"
        text: I18n.tr("Windows tools")
        submenu: true
        onClicked: root.openSubmenu(root.tools, toolsRow)
    }

    Action {
        visible: root.game?.inSteam === true || (Games.hasSteam && !root.game?.launcher?.startsWith("steam:"))
        iconName: root.game?.inSteam ? "playlist_remove" : "playlist_add"
        text: root.game?.inSteam ? I18n.tr("Remove from Steam") : I18n.tr("Add to Steam")
        run: game => Games.setInSteam(game, !game.inSteam)
    }

    Action {
        visible: root.game?.steamOutdated === true
        iconName: "sync"
        text: I18n.tr("Update in Steam")
        run: game => Games.setInSteam(game, true)
    }

    DMenuDivider {}

    Action {
        iconName: root.game?.hidden ? "visibility" : "visibility_off"
        text: root.game?.hidden ? I18n.tr("Unhide") : I18n.tr("Hide")
        run: game => Games.setHidden(game, !game.hidden)
    }

    Action {
        enabled: !root.running
        danger: true
        iconName: "delete"
        text: I18n.tr("Remove")
        run: game => root.removeRequested(game)
    }
}
