import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

SettingsPage {
    // A row that says whether something games need is there.
    component StatusRow: SettingsRow {
        property bool ok: true

        iconName: ok ? "check_circle" : "warning"
        iconColor: ok ? Theme.success : Theme.error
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

        StatusRow {
            readonly property var closed: Gamepad.pads.filter(pad => pad.closed).map(pad => pad.name)

            visible: Gamepad.connected
            ok: closed.length === 0
            title: I18n.tr("Controller access")
            subtitle: {
                if (ok)
                    return I18n.tr("Games can open %1").arg(Gamepad.pads.map(pad => pad.name).join(", "));
                const install = Gamepad.rulesPackage ? I18n.tr("Install %1, then reconnect it").arg(Gamepad.rulesPackage) : I18n.tr("Install udev rules for controllers, then reconnect it");
                return I18n.tr("Some games can't use %1.").arg(closed.join(", ")) + " " + install;
            }
            keywords: "controller gamepad udev rules permissions steam-devices playstation nintendo"
        }
    }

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
            description: I18n.tr("Keeps the last 2 runs of each game, up to 10 MB each")
            keywords: "log output error crash debug logging"
            settingKey: "saveLogs"
        }
    }
}
