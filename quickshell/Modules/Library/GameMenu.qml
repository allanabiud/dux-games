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

    function show(target, at) {
        gameId = target.id;
        openAt(at.x, at.y);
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
