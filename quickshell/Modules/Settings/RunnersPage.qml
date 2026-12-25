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
            "prefix": "ge-proton",
            "about": I18n.tr("Best for most games")
        },
        {
            "key": "Proton-CachyOS",
            "prefix": "proton-cachyos",
            "about": I18n.tr("Tuned for performance by CachyOS")
        }
    ]
    // A tab for each family, then one for the rest of what is installed.
    property int view: 0
    readonly property var others: Runners.runners.filter(runner => familyOf(runner.name) === null)
    // The tab of the rest goes when nothing else is installed.
    readonly property int tab: view < families.length || others.length > 0 ? view : 0
    readonly property var family: families[tab] ?? null
    readonly property bool installedOnly: SettingsData.runnersInstalledOnly
    // The family's builds and what of it is installed, newest first. Each has a build, an installed runner or both.
    readonly property var entries: {
        if (!family)
            return [];
        const installed = Runners.runners.filter(runner => familyOf(runner.name) === family);
        const listed = Runners.builds.filter(build => build.project === family.key).map(build => ({
                    "build": build,
                    "runner": installed.find(runner => runner.name === build.name) ?? null
                }));
        const extra = installed.filter(runner => !listed.some(entry => entry.runner === runner)).map(runner => ({
                    "build": null,
                    "runner": runner
                }));
        // The listing is newest first, and builds it no longer has are older.
        const all = [...listed, ...extra.sort((a, b) => newerFirst(a.runner.name, b.runner.name))];
        return installedOnly ? all.filter(entry => entry.runner || Downloads.names.includes(entry.build.name)) : all;
    }
    // The family's latest runner: the build it runs with now, and the newest there is.
    readonly property var latest: Runners.latest.find(entry => entry.project === family?.key) ?? null
    readonly property var newest: Runners.builds.find(build => build.newest && build.project === family?.key) ?? null
    readonly property bool outdated: newest !== null && !Runners.runners.some(runner => runner.name === newest.name)
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: removal.item

    // Numbers in the names count as numbers, so 10-2 comes before 10-19.
    function newerFirst(a, b) {
        const left = a.match(/\d+|\D+/g) ?? [], right = b.match(/\d+|\D+/g) ?? [];
        for (let i = 0; i < Math.min(left.length, right.length); i++) {
            const x = left[i], y = right[i];
            const order = /^\d/.test(x) && /^\d/.test(y) ? Number(y) - Number(x) : y.localeCompare(x);
            if (order !== 0)
                return order;
        }
        return right.length - left.length;
    }

    function familyOf(name) {
        const lower = name.toLowerCase();
        return families.find(family => lower.startsWith(family.prefix)) ?? null;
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
            id: defaultRow

            readonly property string automatic: "automatic"

            visible: Runners.runners.length > 0
            text: I18n.tr("Windows games run with")
            description: I18n.tr("Each game can choose its own in Edit")
            dropdownWidth: Math.min(Math.max(260, Math.ceil(defaultShown.advanceWidth) + Theme.spacingL * 2 + Theme.iconSize), width * 0.7)
            optionValues: [automatic, ...Runners.choices]
            options: optionValues.map(id => id !== automatic ? Runners.label(id) : Runners.automatic ? I18n.tr("Automatic: %1").arg(Runners.label(Runners.automatic)) : I18n.tr("Automatic"))
            currentValue: Runners.choices.includes(Runners.chosen) ? Runners.chosen : automatic
            keywords: "default runner wine proton automatic newest latest"
            onValueChanged: id => root.choose(id === automatic ? "" : id)

            TextMetrics {
                id: defaultShown
                font.pixelSize: Theme.fontSizeMedium
                font.weight: Theme.fontWeightMedium
                text: defaultRow.options[defaultRow.optionValues.indexOf(defaultRow.currentValue)] ?? ""
            }
        }

        ToggleRow {
            visible: Runners.runners.length > 0
            text: I18n.tr("Update Latest runners")
            description: I18n.tr("Checked weekly, when the app starts or a game ends")
            keywords: "runner latest update automatic newest"
            settingKey: "runnerUpdates"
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
                model: [...root.families.map(family => ({
                                "text": family.key
                            })), ...(root.others.length > 0 ? [
                            {
                                "text": I18n.tr("Other (%1)").arg(root.others.length)
                            }
                        ] : [])]
                currentIndex: root.tab
                onTabClicked: index => root.view = index
            }
        }

        ToggleRow {
            visible: root.family !== null
            text: I18n.tr("Installed only")
            keywords: "runner filter installed downloaded"
            settingKey: "runnersInstalledOnly"
        }

        SettingsRow {
            visible: root.family !== null
            iconName: "update"
            title: I18n.tr("%1 (Latest)").arg(root.family?.key ?? "")
            subtitle: {
                if (!root.latest)
                    return I18n.tr("The newest build, kept up to date");
                const now = Runners.label(root.latest.runs);
                return root.outdated ? I18n.tr("%1 now, %2 is out").arg(now).arg(root.newest.name) : I18n.tr("%1, the newest").arg(now);
            }

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.newest !== null && (!root.latest || root.outdated) && !Downloads.names.includes(root.newest.name)
                variant: "tonal"
                iconName: "download"
                text: root.latest ? I18n.tr("Update") : I18n.tr("Download")
                onClicked: Runners.updateLatest(root.family.key)
            }
        }

        SettingsRow {
            visible: root.family !== null && Runners.buildsFailure === "" && !Runners.loadingBuilds && root.entries.length === 0
            iconName: "info"
            iconColor: Theme.surfaceVariantText
            title: I18n.tr("No %1 build installed").arg(root.family?.key ?? "")
            subtitle: I18n.tr("Turn off Installed only to download one")
        }

        SettingsRow {
            visible: root.family !== null && !root.installedOnly && (Runners.buildsFailure !== "" || Runners.loadingBuilds && Runners.builds.length === 0)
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
            model: root.entries

            ProtonOffer {
                required property var modelData

                build: modelData.runner ? null : modelData.build
                runner: modelData.runner
                about: modelData.build?.newest ? root.family.about : ""
                onUpdating: viewTabs.forceActiveFocus(Qt.TabFocusReason)
                onRemoveAsked: runner => removal.get().ask(runner)
            }
        }

        Repeater {
            model: root.family ? [] : root.others

            InstalledRunnerRow {
                required property var modelData

                runner: modelData
                onRemoveAsked: runner => removal.get().ask(runner)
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
