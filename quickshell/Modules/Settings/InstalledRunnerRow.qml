import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

// An installed runner, with its removal. A build of one version stays that version; the project's latest runner is
// the one that updates.
SettingsRow {
    id: root

    required property var runner
    // Next to builds that can be downloaded, an installed one says so.
    property bool marked: false
    signal removeAsked(var runner)

    function origin() {
        switch (true) {
        case runner.own:
            return Downloads.size(runner.size);
        case runner.id === "wine":
            return I18n.tr("From your system");
        case runner.id.includes("/lutris/"):
            return I18n.tr("From Lutris");
        case runner.id.includes("/heroic/"):
            return I18n.tr("From Heroic");
        case runner.id.includes("/Steam/"):
            return I18n.tr("From Steam");
        default:
            return Paths.shortenHome(runner.id);
        }
    }

    readonly property int users: Games.games.filter(game => game.runner === runner.id).length

    iconName: runner.id === "wine" || !runner.id.includes("roton") ? "wine_bar" : "deployed_code"
    title: runner.name
    subtitle: origin() + (users === 0 ? "" : " · " + (users === 1 ? I18n.tr("Chosen for 1 game") : I18n.tr("Chosen for %1 games").arg(users)))
    keywords: "runner wine proton installed remove"

    Row {
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXS

        StyledText {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.marked && root.runner.own !== true
            text: I18n.tr("Installed")
            color: Theme.primary
            font.weight: Theme.fontWeightMedium
        }

        DActionButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.runner.own === true
            enabled: !Downloads.names.includes(root.runner.name)
            buttonSize: Theme.iconButtonSize
            iconName: "delete"
            tooltipText: I18n.tr("Remove")
            onClicked: root.removeAsked(root.runner)
        }
    }
}
