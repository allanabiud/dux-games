import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services

DButton {
    id: root

    property var game: null
    readonly property string gameId: game?.id ?? ""
    readonly property bool running: Games.isRunning(gameId)
    readonly property bool starting: !running && Games.isLaunching(gameId)
    readonly property bool stopping: running && Games.isStopping(gameId)
    readonly property bool stuck: running && Games.canForce(gameId)

    // Only the icon, with the words in its tooltip, where there is little room.
    property bool compact: false
    readonly property string label: {
        if (gone)
            return I18n.tr("Not installed");
        if (starting)
            return I18n.tr("Starting…");
        if (!running)
            return I18n.tr("Play");
        if (stopping)
            return I18n.tr("Stopping…");
        return stuck ? I18n.tr("Force stop") : I18n.tr("Stop");
    }

    buttonHeight: Theme.buttonHeightM
    minimumWidth: compact ? buttonHeight : 148
    busy: stopping || starting
    readonly property bool gone: game?.gone === true && !running

    iconName: running ? "stop" : gone ? "error" : "play_arrow"
    text: compact ? "" : label
    tooltipText: compact ? label : null
    Accessible.name: label
    variant: running || gone ? "tonal" : "filled"
    danger: stuck
    onClicked: Games.toggle(game)
}
