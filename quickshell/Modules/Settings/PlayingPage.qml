import QtQuick
import qs.Common
import qs.DCommon.Settings

SettingsPage {
    SettingsCard {
        title: I18n.tr("When a game starts")

        OptionGroupRow {
            text: I18n.tr("Window")
            keywords: "close minimize background launch hide tray"
            settingKey: "onLaunch"
            options: [["stay", I18n.tr("Keep open")], ["tray", I18n.tr("Close to tray")]]
        }

        ToggleRow {
            visible: SettingsData.onLaunch === "tray"
            text: I18n.tr("Reopen after the game")
            keywords: "return restore window tray"
            settingKey: "reopenAfterGame"
        }
    }

    SettingsCard {
        title: I18n.tr("Window")

        ToggleRow {
            text: I18n.tr("Open in fullscreen")
            description: I18n.tr("F11 toggles fullscreen")
            keywords: "full screen start launch maximize"
            settingKey: "startFullscreen"
        }

        OptionGroupRow {
            text: I18n.tr("Tray icon")
            description: SettingsData.trayIcon === "always" ? I18n.tr("Stays in the tray when closed") : ""
            keywords: "system tray background status icon close minimize"
            settingKey: "trayIcon"
            options: [["playing", I18n.tr("In game")], ["always", I18n.tr("Always")], ["never", I18n.tr("Never")]]
        }
    }

    SettingsCard {
        title: I18n.tr("Logs")

        ToggleRow {
            text: I18n.tr("Save game logs")
            description: I18n.tr("Keeps the last 10 runs of each game")
            keywords: "log output error crash debug logging"
            settingKey: "saveLogs"
        }
    }
}
