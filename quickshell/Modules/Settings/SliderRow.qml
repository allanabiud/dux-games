import qs.Common
import qs.DCommon.Settings

// A slider bound to one setting, shown multiplied by factor.
SettingsSliderRow {
    property real factor: 1

    value: Math.round(SettingsData[settingKey] * factor)
    onSliderValueChanged: value => SettingsData.set(settingKey, value / factor)
}
