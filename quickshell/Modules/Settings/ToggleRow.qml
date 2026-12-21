import qs.Common
import qs.DCommon.Settings

SettingsToggleRow {
    checked: SettingsData[settingKey] === true
    onToggled: checked => SettingsData.set(settingKey, checked)
}
