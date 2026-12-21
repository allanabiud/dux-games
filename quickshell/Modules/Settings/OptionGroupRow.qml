import qs.Common
import qs.DCommon.Settings

// A button group bound to one setting; options are [value, label] pairs.
SettingsButtonGroupRow {
    property var options: []

    size: "small"
    model: options.map(option => option[1])
    values: options.map(option => option[0])
    value: SettingsData[settingKey]
    onValueSelected: value => SettingsData.set(settingKey, value)
}
