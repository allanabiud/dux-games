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
            "key": "UMU-Proton",
            "about": I18n.tr("Closest to Steam's own Proton")
        }
    ]
    property int familyIndex: 0
    readonly property var older: Runners.builds.filter(build => build.project === families[familyIndex].key && !build.newest && !Downloads.names.includes(build.name) && !Runners.runners.some(runner => runner.name === build.name))
    // The newest builds show their progress where they are offered.
    readonly property var newest: Runners.builds.filter(build => build.newest).map(build => build.name)
    readonly property var otherDownloads: Downloads.names.filter(name => !newest.includes(name))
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

    // A row that says whether something games need is there.
    component StatusRow: SettingsRow {
        property bool ok: true

        iconName: ok ? "check_circle" : "warning"
        iconColor: ok ? Theme.success : Theme.error
    }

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
        title: I18n.tr("Installed runners")
        visible: Runners.runners.length > 0

        Repeater {
            model: Runners.runners

            SettingsRow {
                id: installed

                required property var modelData

                iconName: modelData.id === "wine" || !modelData.id.includes("roton") ? "wine_bar" : "deployed_code"
                title: modelData.name
                subtitle: root.describe(modelData)
                keywords: "runner wine proton installed remove"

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
        title: I18n.tr("Dependencies")
        visible: Runners.loaded

        StatusRow {
            ok: Runners.vulkan
            title: ok ? I18n.tr("Vulkan 1.3") : I18n.tr("No Vulkan 1.3")
            subtitle: ok ? I18n.tr("DirectX games draw through Vulkan") : I18n.tr("DirectX games use OpenGL. Some are slower or don't start.")
            keywords: "vulkan directx opengl graphics"
        }

        StatusRow {
            readonly property var graphics: Runners.graphics
            readonly property string install: graphics.packages ? " " + I18n.tr("Install %1").arg(graphics.packages) : ""

            ok: graphics.openGL32 && (graphics.vulkan32 || !Runners.vulkan)
            title: I18n.tr("32-bit graphics drivers")
            subtitle: {
                if (!graphics.openGL32)
                    return I18n.tr("Missing. 32-bit games don't start.") + install;
                if (!ok)
                    return I18n.tr("No Vulkan driver. 32-bit DirectX games use OpenGL.") + install;
                return I18n.tr("Installed");
            }
            keywords: "32-bit lib32 i386 drivers mesa vulkan opengl graphics"
        }

        StatusRow {
            id: dxvkRow

            readonly property var dxvk: Runners.dxvk
            readonly property bool downloading: dxvk.progress >= 0

            ok: dxvk.downloaded || dxvk.usable
            iconName: dxvk.downloaded ? "check_circle" : dxvk.usable ? "download" : "block"
            iconColor: dxvk.downloaded ? Theme.success : Theme.surfaceVariantText
            title: I18n.tr("DXVK")
            subtitle: {
                if (downloading)
                    return I18n.tr("Downloading… %1%").arg(Math.round(dxvk.progress * 100));
                if (dxvk.downloaded)
                    return I18n.tr("%1 · %2 · Direct3D through Vulkan for Wine").arg(dxvk.version).arg(Downloads.size(dxvk.size));
                if (!Runners.vulkan)
                    return I18n.tr("Needs Vulkan");
                return dxvk.usable ? I18n.tr("Downloads when a Wine game first needs it") : I18n.tr("Only for Wine, which is not installed");
            }
            keywords: "dxvk directx direct3d vulkan wine"

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: dxvkRow.dxvk.usable && !dxvkRow.dxvk.downloaded
                enabled: !dxvkRow.downloading
                busy: dxvkRow.downloading
                variant: "tonal"
                iconName: "download"
                text: I18n.tr("Download")
                onClicked: Runners.getDXVK()
            }

            DActionButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: dxvkRow.dxvk.downloaded
                buttonSize: Theme.iconButtonSize
                iconName: "delete"
                tooltipText: I18n.tr("Remove")
                onClicked: Runners.removeDXVK()
            }
        }

        StatusRow {
            readonly property string from: Runners.umu.from ?? ""

            ok: from !== "" && (from === "system" || Runners.umu.python)
            iconName: ok ? "check_circle" : Runners.umu.python ? "download" : "warning"
            iconColor: ok ? Theme.success : Runners.umu.python ? Theme.surfaceVariantText : Theme.error
            title: I18n.tr("umu-launcher")
            subtitle: {
                if (!Runners.umu.python && from !== "system")
                    return I18n.tr("Needs Python to start Proton");
                if (from === "system")
                    return I18n.tr("From your system · Starts Proton");
                return from === "app" ? I18n.tr("Downloaded · Starts Proton") : I18n.tr("Downloads with the first Proton build");
            }
            keywords: "umu launcher proton python"
        }
    }

    SettingsCard {
        title: I18n.tr("Get Proton")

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
            model: root.families

            ProtonOffer {
                required property var modelData

                family: modelData
                build: Runners.builds.find(build => build.newest && build.project === modelData.key) ?? null
            }
        }

        Repeater {
            model: root.otherDownloads

            DownloadRow {
                required property string modelData

                name: modelData
                keywords: "download progress pause cancel"
            }
        }
    }

    SettingsCard {
        title: I18n.tr("Older builds")
        visible: Runners.builds.length > 0
        collapsible: true
        expanded: false

        SettingsRow {
            body: DTabBar {
                id: familyTabs
                width: parent.width
                tabHeight: Theme.buttonHeightS
                showIcons: false
                model: root.families.map(family => ({
                            "text": family.key
                        }))
                currentIndex: root.familyIndex
                onTabClicked: index => root.familyIndex = index
            }
        }

        Repeater {
            model: root.older

            SettingsRow {
                id: offer

                required property var modelData

                title: modelData.name
                subtitle: Downloads.size(modelData.size)
                keywords: "proton ge umu download install old previous version"

                DButton {
                    anchors.verticalCenter: parent.verticalCenter
                    variant: "text"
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
