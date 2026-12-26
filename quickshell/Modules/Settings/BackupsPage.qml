pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Backups of the app and of game saves, made by hand or by themselves, and putting them back.
SettingsPage {
    id: root

    property bool working: false
    // Also while an automatic backup is being made.
    readonly property bool busy: working || Backups.running
    property string folder: ""
    property var backups: []
    property string folderError: ""
    // How the last automatic backup went.
    property var last: null
    readonly property var days: ({
            "daily": 1,
            "weekly": 7,
            "monthly": 30
        })
    // Those made by hand stay until deleted; only the automatic ones make way for newer ones.
    readonly property var groups: [
        {
            "title": I18n.tr("Made by you"),
            "note": I18n.tr("Kept until you delete them"),
            "backups": backups.filter(each => !each.auto)
        },
        {
            "title": I18n.tr("Automatic"),
            "note": I18n.tr("The last %1 are kept").arg(SettingsData.backupsKept),
            "backups": backups.filter(each => each.auto)
        }
    ].filter(each => each.backups.length > 0)
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: confirming.item

    function load() {
        Backend.call("backup.list", {}, result => {
            root.folder = result.folder || "";
            root.backups = result.backups || [];
            root.folderError = result.folderError || "";
            root.last = result.last || null;
        });
    }

    // The games whose saves could not go into a backup, for a toast.
    function leftOut(failed) {
        const names = (failed || []).map(f => f.game || f.error);
        return names.length === 0 ? "" : I18n.tr("Saves left out: %1").arg(names.join(", "));
    }

    function nextStatus() {
        const newest = backups.find(b => b.auto);
        if (!newest)
            return I18n.tr("Next when the app starts or a game ends");
        const due = new Date(new Date(newest.created).getTime() + (days[SettingsData.backupFrequency] || 7) * 86400000);
        return due <= new Date() ? I18n.tr("Next when the app starts or a game ends") : I18n.tr("Next due %1").arg(when(due));
    }

    function lastStatus() {
        if (!last)
            return I18n.tr("None made yet");
        if (last.error)
            return I18n.tr("Failed %1: %2").arg(when(last.at)).arg(last.error);
        const made = I18n.tr("Last made %1").arg(when(last.at));
        const missing = leftOut(last.failed);
        return missing ? made + " · " + missing : made;
    }

    function create(app, saves) {
        working = true;
        Games.call("backup.create", {
            "app": app,
            "saves": saves
        }, result => {
            const missing = root.leftOut(result.failed);
            ToastService.info(I18n.tr("Saved to %1").arg(Paths.shortenHome(result.path)) + (missing ? ". " + missing : ""));
            root.load();
        }, () => root.working = false);
    }

    function backUpAllSaves() {
        working = true;
        Games.call("saves.backupAll", {}, result => {
            const made = result.made === 0 ? I18n.tr("No saves changed since their last backup") : result.made === 1 ? I18n.tr("Backed up the saves of 1 game") : I18n.tr("Backed up the saves of %1 games").arg(result.made);
            const missing = root.leftOut(result.failed);
            ToastService.info(missing ? made + ". " + missing : made);
        }, () => root.working = false);
    }

    function pickFile() {
        Games.call("dialog.open", {
            "title": I18n.tr("Choose a backup"),
            "dir": folder
        }, result => {
            if (result.path)
                root.askRestore({
                    "path": result.path,
                    "app": true,
                    "saves": true
                });
        });
    }

    function contents(entry) {
        return entry.app && entry.saves ? I18n.tr("Everything") : entry.app ? I18n.tr("Games and settings") : I18n.tr("Game saves");
    }

    function size(bytes) {
        return bytes >= 1e6 ? Downloads.size(bytes) : I18n.tr("%1 KB").arg(Math.max(1, Math.round(bytes / 1e3)));
    }

    function when(created) {
        return Games.dateTime(created);
    }

    function askRestore(entry) {
        confirming.get().ask(I18n.tr("Restore this backup?"), entry.app ? I18n.tr("Your games, collections and settings are replaced with the backup's. Its backups of saves are added to yours. Missing artwork can be fetched again in the artwork settings.") : I18n.tr("Its backups of saves are added to yours. The games' own saves stay as they are."), I18n.tr("Restore"), false, () => root.restore(entry.path));
    }

    function restore(path) {
        working = true;
        ToastService.show(I18n.tr("Restoring the backup…"), {
            "duration": 600000
        });
        Games.call("backup.restore", {
            "path": path
        }, result => {
            ToastService.info(!result.app ? I18n.tr("Restored the backups of saves") : result.games === 1 ? I18n.tr("Restored 1 game") : I18n.tr("Restored %1 games").arg(result.games));
            const saved = result.saved || [];
            if (saved.length > 0)
                Qt.callLater(() => root.offerSaves(saved));
        }, () => root.working = false);
    }

    // The backups of saves the restore brought, the newest of each game.
    function offerSaves(backups) {
        confirming.get().ask(backups.length === 1 ? I18n.tr("Put back the saves of 1 game?") : I18n.tr("Put back the saves of %1 games?").arg(backups.length), I18n.tr("The newest saves in the backup are copied into the games' save folders. The saves there now are backed up first."), I18n.tr("Put back"), false, () => {
            ToastService.show(I18n.tr("Putting back saves…"), {
                "duration": 600000
            });
            Games.call("saves.putBack", {
                "backups": backups
            }, result => ToastService.info(result.restored === 1 ? I18n.tr("Put back the saves of 1 game") : I18n.tr("Put back the saves of %1 games").arg(result.restored)));
        });
    }

    function askDelete(entry) {
        confirming.get().ask(I18n.tr("Delete this backup?"), entry.name, I18n.tr("Delete"), true, () => Games.call("backup.delete", {
                "name": entry.name
            }, () => root.load()));
    }

    Component.onCompleted: load()

    Connections {
        target: Backups
        function onEnded() {
            root.load();
        }
    }

    onVisibleChanged: {
        if (visible)
            load();
    }

    SettingsCard {
        title: I18n.tr("Back up now")

        Item {
            width: parent.width
            height: progressColumn.implicitHeight + Theme.spacingM * 2
            visible: Backups.running

            Column {
                id: progressColumn

                anchors.left: parent.left
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                anchors.leftMargin: Theme.spacingM
                anchors.rightMargin: Theme.spacingM
                spacing: Theme.spacingS

                StyledText {
                    width: parent.width
                    text: Backups.title(Backups.state) + " · " + Backups.step(Backups.state)
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }

                DLinearProgress {
                    width: parent.width
                    indeterminate: !Backups.state.writing && !(Backups.state.total > 0)
                    value: Backups.progress
                }
            }
        }

        SettingsRow {
            clickable: !root.busy
            showChevron: true
            iconName: "backup"
            title: I18n.tr("Everything")
            subtitle: I18n.tr("Games, collections, settings and game saves")
            keywords: "backup save export library everything"
            onClicked: root.create(true, true)
        }

        SettingsRow {
            clickable: !root.busy
            showChevron: true
            iconName: "grid_view"
            title: I18n.tr("Games and settings")
            subtitle: I18n.tr("Games, collections and settings")
            keywords: "backup export library app"
            onClicked: root.create(true, false)
        }

        SettingsRow {
            clickable: !root.busy
            showChevron: true
            iconName: "save"
            title: I18n.tr("Game saves")
            subtitle: I18n.tr("The saves of every game, as they are now")
            keywords: "backup saves"
            onClicked: root.create(false, true)
        }
    }

    SettingsCard {
        title: I18n.tr("Automatic backups")

        ToggleRow {
            text: I18n.tr("Back up by itself")
            description: I18n.tr("When the app starts or a game ends, once it is due")
            keywords: "automatic backup schedule"
            settingKey: "autoBackup"
        }

        OptionDropdownRow {
            visible: SettingsData.autoBackup
            text: I18n.tr("What")
            keywords: "automatic backup contents saves games settings"
            settingKey: "autoBackupParts"
            choices: [["everything", I18n.tr("Everything")], ["app", I18n.tr("Games and settings")], ["saves", I18n.tr("Game saves")]]
        }

        OptionDropdownRow {
            visible: SettingsData.autoBackup
            text: I18n.tr("How often")
            keywords: "frequency backup daily weekly monthly"
            settingKey: "backupFrequency"
            choices: [["daily", I18n.tr("Every day")], ["weekly", I18n.tr("Every week")], ["monthly", I18n.tr("Every month")]]
        }

        SliderRow {
            visible: SettingsData.autoBackup
            text: I18n.tr("Automatic backups kept")
            description: I18n.tr("The ones made by hand stay")
            keywords: "backup keep"
            settingKey: "backupsKept"
            minimum: 1
            maximum: 20
            unit: ""
        }

        StyledText {
            width: parent.width
            visible: SettingsData.autoBackup
            leftPadding: Theme.spacingM
            rightPadding: Theme.spacingM
            wrapMode: Text.Wrap
            text: root.lastStatus()
            color: root.last?.error || root.last?.failed?.length ? Theme.error : Theme.surfaceVariantText
        }

        StyledText {
            width: parent.width
            visible: SettingsData.autoBackup
            leftPadding: Theme.spacingM
            rightPadding: Theme.spacingM
            bottomPadding: Theme.spacingS
            text: root.nextStatus()
            color: Theme.surfaceVariantText
        }
    }

    SettingsCard {
        title: I18n.tr("Backups")

        LocationRow {
            title: I18n.tr("Backup folder")
            iconName: "folder"
            keywords: "backup folder location"
            settingKey: "backupFolder"
            usual: Paths.strip(Paths.home) + "/Backups/Dux Games"
            onSubtitleChanged: Qt.callLater(root.load)
        }

        StyledText {
            width: parent.width
            visible: root.backups.length === 0
            leftPadding: Theme.spacingM
            rightPadding: Theme.spacingM
            wrapMode: Text.Wrap
            text: root.folderError ? I18n.tr("The backup folder can't be read: %1").arg(root.folderError) : I18n.tr("None in the backup folder yet")
            color: root.folderError ? Theme.error : Theme.surfaceVariantText
        }

        Repeater {
            model: root.groups

            Column {
                id: group

                required property var modelData

                width: parent.width
                spacing: Theme.spacingXS

                StyledText {
                    leftPadding: Theme.spacingM
                    topPadding: Theme.spacingS
                    text: group.modelData.title + " · " + group.modelData.note
                    font.pixelSize: Theme.fontSizeSmall
                    font.weight: Theme.fontWeightMedium
                    color: Theme.primary
                }

                Repeater {
                    model: group.modelData.backups

                    SettingsRow {
                        id: row

                        required property var modelData

                        iconName: modelData.auto ? "schedule" : modelData.app && modelData.saves ? "inventory_2" : modelData.app ? "grid_view" : "save"
                        title: root.when(modelData.created)
                        subtitle: root.contents(modelData) + " · " + root.size(modelData.size) + " · " + (modelData.auto ? I18n.tr("Automatic") : I18n.tr("By you"))
                        keywords: "backup restore"

                        Row {
                            spacing: Theme.spacingXS

                            DButton {
                                variant: "tonal"
                                text: I18n.tr("Restore")
                                enabled: !root.busy
                                onClicked: root.askRestore(row.modelData)
                            }

                            DActionButton {
                                anchors.verticalCenter: parent.verticalCenter
                                iconName: "delete"
                                iconColor: Theme.error
                                tooltipText: I18n.tr("Delete")
                                Accessible.name: tooltipText
                                onClicked: root.askDelete(row.modelData)
                            }
                        }
                    }
                }
            }
        }

        SettingsRow {
            clickable: !root.busy
            showChevron: true
            iconName: "settings_backup_restore"
            title: I18n.tr("Restore another file")
            subtitle: I18n.tr("Game files, prefixes, Proton builds and artwork are never in a backup")
            keywords: "backup restore import library"
            onClicked: root.pickFile()
        }
    }

    SettingsCard {
        title: I18n.tr("Game saves")

        ToggleRow {
            text: I18n.tr("Back up saves when a game ends")
            description: I18n.tr("For games Dux Games starts itself, from PCGamingWiki's save locations")
            keywords: "saves backup automatic ludusavi"
            settingKey: "backUpSaves"
        }

        SliderRow {
            text: I18n.tr("Backups kept for each game")
            keywords: "saves backup keep"
            settingKey: "savesKept"
            minimum: 1
            maximum: 20
            unit: ""
        }

        SettingsRow {
            clickable: !root.busy
            showChevron: true
            iconName: "save"
            title: I18n.tr("Back up all saves now")
            subtitle: I18n.tr("Each game's saves, kept with the game")
            keywords: "saves backup all"
            onClicked: root.backUpAllSaves()
        }
    }

    OnDemand {
        id: confirming

        sourceComponent: ConfirmDialog {
            property var action: null

            function ask(heading, text, button, risky, then) {
                title = heading;
                message = text;
                confirmText = button;
                danger = risky;
                action = then;
                open();
            }

            onConfirmed: action?.()
        }
    }
}
