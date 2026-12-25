pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

SettingsPage {
    id: root

    function chooseTheme() {
        Games.call("dialog.open", {
            "title": I18n.tr("Color theme file"),
            "dir": ""
        }, result => {
            if (result.path)
                SettingsData.customThemeFile = result.path;
        });
    }

    SettingsCard {
        title: I18n.tr("Theme")

        OptionGroupRow {
            text: I18n.tr("Theme")
            description: {
                switch (SettingsData.themeMode) {
                case "light":
                    return I18n.tr("Always light");
                case "dark":
                    return I18n.tr("Always dark");
                default:
                    return Theme.isLightMode ? I18n.tr("Follows the system (light)") : I18n.tr("Follows the system (dark)");
                }
            }
            keywords: "light dark mode system color scheme"
            settingKey: "themeMode"
            options: [["auto", I18n.tr("Auto")], ["light", I18n.tr("Light")], ["dark", I18n.tr("Dark")]]
        }

        OptionGroupRow {
            text: I18n.tr("Color source")
            description: {
                switch (SettingsData.colorSource) {
                case "preset":
                    return I18n.tr("Built-in palettes");
                case "custom":
                    return I18n.tr("Your own theme file");
                default:
                    return I18n.tr("Follows Dux Shell");
                }
            }
            keywords: "palette dms preset custom accent"
            settingKey: "colorSource"
            options: [["auto", I18n.tr("Auto")], ["preset", I18n.tr("Preset")], ["custom", I18n.tr("Custom")]]
        }

        SettingsRow {
            visible: SettingsData.colorSource === "auto"
            iconName: Theme.dmsColorsAvailable ? "check_circle" : "info"
            iconColor: Theme.dmsColorsAvailable ? Theme.success : Theme.surfaceVariantText
            title: Theme.dmsColorsAvailable ? I18n.tr("Using Dux Shell colors") : I18n.tr("Dux Shell not found, using %1").arg(Theme.presetLabel(SettingsData.presetTheme))
        }

        SettingsRow {
            visible: SettingsData.colorSource === "preset"
            title: I18n.tr("Palette: %1").arg(Theme.presetLabel(SettingsData.presetTheme))
            keywords: "preset palette swatch colors"

            body: Flow {
                width: parent.width
                spacing: Theme.spacingS

                Repeater {
                    model: Theme.presetNames()

                    Rectangle {
                        id: swatch

                        required property string modelData
                        readonly property bool active: SettingsData.presetTheme === modelData

                        activeFocusOnTab: true
                        Keys.onReturnPressed: SettingsData.presetTheme = modelData
                        Keys.onSpacePressed: SettingsData.presetTheme = modelData
                        width: Theme.avatarSize
                        height: Theme.avatarSize
                        radius: Theme.fullRadius(width, height)
                        color: Theme.presetColors(modelData).primary
                        border.color: active ? Theme.primary : Theme.outlineVariant
                        border.width: active ? Theme.outlineWidthFocused + Theme.outlineWidth : Theme.outlineWidth
                        Accessible.role: Accessible.RadioButton
                        Accessible.name: Theme.presetLabel(modelData)
                        Accessible.checked: active

                        FocusRing {}

                        StateLayer {
                            stateColor: Theme.surfaceText
                            cornerRadius: parent.radius
                            onClicked: SettingsData.presetTheme = swatch.modelData
                        }
                    }
                }
            }
        }

        SettingsRow {
            visible: SettingsData.colorSource === "custom"
            clickable: true
            showChevron: true
            iconName: "folder_open"
            title: SettingsData.customThemeFile ? SettingsData.customThemeFile.split("/").pop() : I18n.tr("No theme file selected")
            subtitle: {
                if (!SettingsData.customThemeFile)
                    return I18n.tr("JSON theme file");
                return Theme.customThemeLoaded ? Paths.shortenHome(SettingsData.customThemeFile) : I18n.tr("Not a valid theme file");
            }
            subtitleColor: SettingsData.customThemeFile && !Theme.customThemeLoaded ? Theme.error : Theme.surfaceVariantText
            keywords: "custom theme json file"
            onClicked: root.chooseTheme()
        }
    }

    SettingsCard {
        title: I18n.tr("Windows")

        OptionGroupRow {
            text: I18n.tr("Title bar")
            description: {
                if (SettingsData.titleBar !== "auto")
                    return SettingsData.windowTitleBars ? "" : I18n.tr("Ctrl+Q closes the window");
                if (!SettingsData.shellFound)
                    return I18n.tr("Dux Shell not found, title bar shown");
                return SettingsData.windowTitleBars ? I18n.tr("Follows Dux Shell (shown)") : I18n.tr("Follows Dux Shell (hidden). Ctrl+Q closes the window");
            }
            keywords: "decorations header window buttons close"
            settingKey: "titleBar"
            options: [["auto", I18n.tr("Auto")], ["show", I18n.tr("Show")], ["hide", I18n.tr("Hide")]]
        }

        SliderRow {
            text: I18n.tr("Opacity")
            description: I18n.tr("Window background only")
            keywords: "transparency translucent glass see-through"
            settingKey: "floatingWindowTransparency"
            factor: 100
            minimum: 0
            maximum: 100
            unit: "%"
        }

        ToggleRow {
            text: I18n.tr("Foreground layers")
            description: I18n.tr("Solid cards and panes")
            keywords: "cards panes contrast glass"
            settingKey: "floatingWindowForegroundLayers"
        }

        SliderRow {
            text: I18n.tr("Layer opacity")
            enabled: SettingsData.floatingWindowForegroundLayers
            settingKey: "floatingWindowForegroundTransparency"
            factor: 100
            minimum: 0
            maximum: 100
            unit: "%"
        }
    }

    SettingsCard {
        title: I18n.tr("Shape and density")

        SliderRow {
            text: I18n.tr("Radius strength")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : SettingsData.shellFound ? "" : I18n.tr("Default is 50")
            minimumLabel: I18n.tr("Square")
            keywords: "corners rounding shape square"
            settingKey: "radiusStrength"
            minimum: 0
            maximum: 100
            unit: ""
        }

        OptionGroupRow {
            text: I18n.tr("Interface density")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "compact dense spacious comfortable spacing padding"
            settingKey: "density"
            options: [["spacious", I18n.tr("Spacious")], ["comfortable", I18n.tr("Comfortable")], ["compact", I18n.tr("Compact")], ["dense", I18n.tr("Dense")]]
        }
    }

    SettingsCard {
        title: I18n.tr("Typography")

        OptionGroupRow {
            text: I18n.tr("Font source")
            description: SettingsData.fontSource !== "auto" ? I18n.tr("System font") : Theme.typography.followingDms ? I18n.tr("Follows Dux Shell") : I18n.tr("Dux Shell not found, using %1").arg(Theme.fontFamily)
            keywords: "font family typeface dms system qt"
            settingKey: "fontSource"
            options: [["auto", I18n.tr("Auto")], ["system", I18n.tr("System")]]
        }

        SliderRow {
            visible: !Theme.typography.followingDms
            text: I18n.tr("Scale")
            keywords: "font size text zoom typography"
            settingKey: "fontScale"
            factor: 100
            minimum: 75
            maximum: 150
            unit: "%"
        }
    }

    SettingsCard {
        title: I18n.tr("Motion")

        OptionDropdownRow {
            text: I18n.tr("Duration")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "animation speed motion"
            settingKey: "motionDuration"
            choices: [[-1, I18n.tr("Off")], [0, I18n.tr("Shorter")], [1, I18n.tr("Short")], [2, I18n.tr("Medium")], [3, I18n.tr("Long")], [4, I18n.tr("Longer")]]
        }

        OptionGroupRow {
            visible: !Theme.motionOff
            text: I18n.tr("Spring")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "bounce animation motion"
            settingKey: "springBounce"
            options: [[0, I18n.tr("Smooth")], [1, I18n.tr("Balanced")], [2, I18n.tr("Playful")]]
        }

        ToggleRow {
            visible: !Theme.motionOff
            text: I18n.tr("Ripple effects")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "animation click feedback"
            settingKey: "enableRippleEffects"
        }

        ToggleRow {
            visible: !Theme.motionOff
            text: I18n.tr("Reduce motion")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "accessibility animation disable"
            settingKey: "reduceMotion"
        }
    }

    SettingsCard {
        title: I18n.tr("Dates and times")

        OptionDropdownRow {
            text: I18n.tr("Date format")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : ""
            keywords: "date time format clock"
            settingKey: "dateFormat"
            choices: {
                const today = new Date();
                const shown = (key, pattern) => [key, I18n.tr("%1 (%2)").arg(pattern).arg(today.toLocaleDateString(Qt.locale(), Games.datePatterns[key]))];
                return [["locale", I18n.tr("Language default (%1)").arg(today.toLocaleDateString(Qt.locale(), Locale.ShortFormat))], shown("dmy", "DD/MM/YYYY"), shown("mdy", "MM/DD/YYYY"), shown("iso", "YYYY-MM-DD"), shown("dMonY", "D MMM YYYY"), shown("monDY", "MMM D, YYYY"), ["relative", I18n.tr("Today, Yesterday, then the weekday")], ["isoSeconds", I18n.tr("YYYY-MM-DD with seconds")]];
            }
        }

        OptionDropdownRow {
            text: I18n.tr("Time format")
            description: SettingsData.follows(settingKey) ? I18n.tr("Follows Dux Shell") : I18n.tr("ISO dates are always 24-hour")
            keywords: "time clock 24 12 hour am pm"
            settingKey: "clockFormat"
            choices: {
                const now = new Date();
                const shown = (key, name) => [key, I18n.tr("%1 (%2)").arg(name).arg(now.toLocaleTimeString(Qt.locale(), Games.timePatterns[key]))];
                return [["auto", I18n.tr("Language default (%1)").arg(now.toLocaleTimeString(Qt.locale(), Locale.ShortFormat))], shown("24h", I18n.tr("24-hour")), shown("12h", I18n.tr("12-hour")), shown("24hSeconds", I18n.tr("24-hour with seconds")), shown("12hSeconds", I18n.tr("12-hour with seconds"))];
            }
        }
    }

    SettingsCard {
        title: I18n.tr("Focus ring")

        ToggleRow {
            text: I18n.tr("Focus ring")
            keywords: "keyboard outline accessibility"
            settingKey: "focusRingEnabled"
        }

        SliderRow {
            text: I18n.tr("Thickness")
            enabled: SettingsData.focusRingEnabled
            keywords: "focus ring width outline"
            settingKey: "focusRingWidth"
            factor: 10
            minimum: 10
            maximum: 40
            step: 5
            decimals: 1
            unit: "px"
        }

        OptionDropdownRow {
            text: I18n.tr("Color")
            enabled: SettingsData.focusRingEnabled
            keywords: "focus ring color colour outline"
            settingKey: "focusRingColor"
            choices: [["tertiary", I18n.tr("Accent")], ["primary", I18n.tr("Primary")], ["secondary", I18n.tr("Secondary")], ["surfaceText", I18n.tr("Text color")], ["outline", I18n.tr("Outline")]]
        }
    }
}
