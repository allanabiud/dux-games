import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

DButton {
    id: root

    property var game: null
    readonly property string gameId: game?.id ?? ""
    readonly property bool running: Games.isRunning(gameId)
    readonly property bool stopping: running && Games.isStopping(gameId)
    readonly property bool stuck: running && Games.canForce(gameId)

    buttonHeight: Theme.buttonHeightM
    minimumWidth: 148
    busy: stopping
    iconName: running ? "stop" : "play_arrow"
    text: {
        if (!running)
            return I18n.tr("Play");
        if (stopping)
            return I18n.tr("Stopping…");
        return stuck ? I18n.tr("Force stop") : I18n.tr("Stop");
    }
    variant: running ? "tonal" : "filled"
    danger: stuck
    onClicked: Games.toggle(game)
}
