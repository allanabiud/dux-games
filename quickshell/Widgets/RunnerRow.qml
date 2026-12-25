import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.Services

// Chooses what a Windows game runs with. Empty follows the default runner.
SettingsDropdownRow {
    id: root

    property string runner: ""
    readonly property string automatic: "automatic"

    text: I18n.tr("Runs with")
    description: Runners.loaded && Runners.runners.length === 0 ? I18n.tr("Get a runner in the settings first") : ""
    // Wide enough for the whole name of the chosen runner, which tells builds apart, leaving room for the label.
    dropdownWidth: Math.min(Math.max(260, Math.ceil(shown.advanceWidth) + Theme.spacingL * 2 + Theme.iconSize), width * 0.7)
    optionValues: [automatic, ...Runners.choices, ...(runner === "" || Runners.choices.includes(runner) ? [] : [runner])]
    options: optionValues.map(id => id !== automatic ? Runners.label(id) : Runners.standard ? I18n.tr("Default: %1").arg(Runners.label(Runners.standard)) : I18n.tr("Default"))
    currentValue: runner || automatic
    onValueChanged: id => runner = id === automatic ? "" : id

    TextMetrics {
        id: shown
        font.pixelSize: Theme.fontSizeMedium
        font.weight: Theme.fontWeightMedium
        text: root.options[root.optionValues.indexOf(root.currentValue)] ?? ""
    }
}
