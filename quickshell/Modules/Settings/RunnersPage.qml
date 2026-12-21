pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

SettingsPage {
    id: root

    readonly property var families: [
        {
            "key": "GE-Proton",
            "about": I18n.tr("Best for most games")
        },
        {
            "key": "Proton-CachyOS",
            "about": I18n.tr("Tuned for performance by CachyOS")
        }
    ]
    // 0 shows what is installed, the others the builds of a family.
    property int view: Runners.runners.length > 0 ? 0 : 1
    readonly property var family: view > 0 ? families[view - 1] : null
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: removal.item

    function origin(runner) {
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

    function describe(runner) {
        const users = Games.games.filter(game => game.runner === runner.id).length;
        return origin(runner) + (users === 0 ? "" : " · " + (users === 1 ? I18n.tr("Chosen for 1 game") : I18n.tr("Chosen for %1 games").arg(users)));
    }

    function choose(id) {
        Games.call("runners.setDefault", {
            "id": id
        });
    }

    // A settings search builds this page too, which should not reach for the network.
    function start() {
        if (!enabled)
            return;
        Runners.refresh();
        Runners.loadBuilds();
    }

    onEnabledChanged: start()
    Component.onCompleted: start()

    SettingsCard {
        title: I18n.tr("Default runner")

        SettingsDropdownRow {
            readonly property string automatic: "automatic"

            visible: Runners.runners.length > 0
            text: I18n.tr("Windows games run with")
            description: I18n.tr("Each game can choose its own in Edit")
            dropdownWidth: 260
            optionValues: [automatic, ...Runners.runners.map(runner => runner.id)]
            options: optionValues.map(id => id !== automatic ? Runners.label(id) : Runners.automatic ? I18n.tr("Automatic (%1)").arg(Runners.label(Runners.automatic)) : I18n.tr("Automatic"))
            currentValue: Runners.runners.some(runner => runner.id === Runners.chosen) ? Runners.chosen : automatic
            keywords: "default runner wine proton automatic"
            onValueChanged: id => root.choose(id === automatic ? "" : id)
        }

        SettingsRow {
            visible: Runners.loaded && Runners.runners.length === 0
            iconName: "info"
            iconColor: Theme.surfaceVariantText
            title: I18n.tr("Nothing installed")
            subtitle: I18n.tr("Download a Proton build below, or install Wine")
        }
    }

    SettingsCard {
        title: I18n.tr("Runners")

        SettingsRow {
            body: DTabBar {
                id: viewTabs
                width: parent.width
                tabHeight: Theme.buttonHeightS
                showIcons: false
                model: [
                    {
                        "text": I18n.tr("Installed (%1)").arg(Runners.runners.length)
                    },
                    ...root.families.map(family => ({
                                "text": family.key
                            }))]
                currentIndex: root.view
                onTabClicked: index => root.view = index
            }
        }

        // Updates and other downloads, whose builds are not installed yet.
        Repeater {
            model: root.view === 0 ? Downloads.names : []

            DownloadRow {
                required property string modelData

                name: modelData
                keywords: "download progress pause cancel"
            }
        }

        Repeater {
            model: root.view === 0 ? Runners.runners : []

            SettingsRow {
                id: installed

                required property var modelData
                readonly property var update: Runners.updateFor(modelData)

                iconName: modelData.id === "wine" || !modelData.id.includes("roton") ? "wine_bar" : "deployed_code"
                title: modelData.name
                subtitle: root.describe(modelData)
                keywords: "runner wine proton installed remove update"

                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Theme.spacingXS

                    DButton {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: installed.update !== null
                        enabled: !Downloads.names.includes(installed.update?.name ?? "")
                        variant: "tonal"
                        iconName: "upgrade"
                        text: I18n.tr("Update")
                        tooltipText: I18n.tr("To %1").arg(installed.update?.name ?? "")
                        onClicked: {
                            if (activeFocus)
                                viewTabs.forceActiveFocus(Qt.TabFocusReason);
                            Runners.update(installed.modelData);
                        }
                    }

                    DActionButton {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: installed.modelData.own
                        enabled: !Downloads.names.includes(installed.modelData.name)
                        buttonSize: Theme.iconButtonSize
                        iconName: "delete"
                        tooltipText: I18n.tr("Remove")
                        onClicked: removal.get().ask(installed.modelData)
                    }
                }
            }
        }

        SettingsRow {
            visible: root.view > 0 && (Runners.buildsFailure !== "" || Runners.loadingBuilds && Runners.builds.length === 0)
            title: Runners.loadingBuilds ? I18n.tr("Looking for builds…") : I18n.tr("Cannot list the builds")
            subtitle: Runners.buildsFailure

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: !Runners.loadingBuilds
                variant: "tonal"
                text: I18n.tr("Try again")
                onClicked: Runners.loadBuilds()
            }
        }

        Repeater {
            model: root.family ? Runners.builds.filter(build => build.project === root.family.key) : []

            ProtonOffer {
                required property var modelData

                build: modelData
                about: modelData.newest ? root.family.about : ""
            }
        }
    }

    OnDemand {
        id: removal

        sourceComponent: ConfirmDialog {
            property string runnerId: ""
            property int users: 0

            function ask(runner) {
                runnerId = runner.id;
                users = Games.games.filter(game => game.runner === runner.id).length;
                title = I18n.tr("Remove %1?").arg(runner.name);
                open();
            }

            message: users === 0 ? I18n.tr("You can download it again.") : users === 1 ? I18n.tr("1 game uses it and will start with the default runner.") : I18n.tr("%1 games use it and will start with the default runner.").arg(users)
            confirmText: I18n.tr("Remove")
            onConfirmed: Games.call("runners.remove", {
                "id": runnerId
            })
        }
    }
}
