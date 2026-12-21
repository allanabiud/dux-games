pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

SettingsPage {
    id: root

    readonly property string automatic: "automatic"
    readonly property var families: [
        {
            "key": "GE-Proton",
            "text": "GE-Proton",
            "about": I18n.tr("Best for most games")
        },
        {
            "key": "UMU-Proton",
            "text": "UMU-Proton",
            "about": I18n.tr("Closest to Steam's own Proton")
        }
    ]
    property int familyIndex: 0
    readonly property var family: families[familyIndex]
    readonly property var familyBuilds: Runners.builds.filter(build => build.project === family.key)
    readonly property var offered: familyBuilds.filter(build => (build.newest || showOlder) && !Downloads.names.includes(build.name) && !Runners.runners.some(runner => runner.name === build.name))
    property bool showOlder: false
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: removal.item

    function origin(runner) {
        switch (true) {
        case runner.own:
            return Downloads.size(runner.size);
        case runner.id === "wine":
            return I18n.tr("From your system");
        default:
            return Paths.shortenHome(runner.id);
        }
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
        title: I18n.tr("Windows games")

        SettingsDropdownRow {
            text: I18n.tr("Default runner")
            description: I18n.tr("For games without one of their own")
            keywords: "wine proton windows"
            dropdownWidth: 260
            optionValues: [root.automatic, ...Runners.runners.map(runner => runner.id)]
            options: optionValues.map(id => id !== root.automatic ? Runners.label(id) : Runners.automatic ? I18n.tr("Automatic (%1)").arg(Runners.label(Runners.automatic)) : I18n.tr("Automatic"))
            currentValue: Runners.runners.some(runner => runner.id === Runners.chosen) ? Runners.chosen : root.automatic
            onValueChanged: id => Games.call("runners.setDefault", {
                "id": id === root.automatic ? "" : id
            })
        }

        SettingsRow {
            visible: Runners.loaded && !Runners.vulkan
            iconName: "info"
            iconColor: Theme.surfaceVariantText
            title: I18n.tr("No Vulkan 1.3 on this computer")
            subtitle: I18n.tr("DirectX games use OpenGL. Some are slower or don't start.")
            keywords: "vulkan directx opengl graphics"
        }
    }

    SettingsCard {
        title: I18n.tr("Installed")

        SettingsRow {
            visible: Runners.loaded && Runners.runners.length === 0
            title: I18n.tr("Nothing installed")
            subtitle: I18n.tr("Download a Proton build below, or install Wine")
        }

        Repeater {
            model: Runners.runners

            SettingsRow {
                id: installed

                required property var modelData

                title: modelData.name
                subtitle: root.origin(modelData)
                keywords: "wine proton runner installed remove"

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

    SettingsCard {
        title: I18n.tr("Downloads")
        visible: Downloads.names.length > 0

        Repeater {
            model: Downloads.names

            DownloadRow {
                required property string modelData

                name: modelData
                keywords: "download progress pause cancel"
            }
        }
    }

    SettingsCard {
        title: I18n.tr("Get Proton")

        SettingsRow {
            keywords: "proton ge umu download install"

            body: DTabBar {
                id: familyTabs
                width: parent.width
                tabHeight: Theme.buttonHeightS
                showIcons: false
                model: root.families
                currentIndex: root.familyIndex
                onTabClicked: index => root.familyIndex = index
            }
        }

        SettingsRow {
            visible: Runners.buildsFailure !== "" || Runners.loadingBuilds && Runners.builds.length === 0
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
            model: root.offered

            SettingsRow {
                id: offer

                required property var modelData

                title: modelData.name
                subtitle: Downloads.size(modelData.size) + (modelData.newest ? " · " + I18n.tr("Newest") + " · " + root.family.about : "")
                keywords: "proton ge umu download install"

                DButton {
                    anchors.verticalCenter: parent.verticalCenter
                    variant: "tonal"
                    text: I18n.tr("Download")
                    onClicked: {
                        // The row goes away, and the focus should not jump to the top of the page.
                        if (activeFocus)
                            familyTabs.forceActiveFocus(Qt.TabFocusReason);
                        Downloads.start(offer.modelData.name);
                    }
                }
            }
        }

        SettingsRow {
            visible: root.familyBuilds.length > 0 && root.offered.length === 0 && !root.familyBuilds.some(build => Downloads.names.includes(build.name))
            title: root.showOlder ? I18n.tr("You have all of these") : I18n.tr("You have the newest build")
        }

        SettingsToggleRow {
            visible: root.familyBuilds.length > 0
            text: I18n.tr("Show older builds")
            keywords: "proton old previous version"
            checked: root.showOlder
            onToggled: checked => root.showOlder = checked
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
