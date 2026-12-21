import QtQuick
import qs.Common
import qs.DCommon.Settings

// A runner that can be made the default.
SettingsRow {
    property bool chosen: false

    clickable: true
    iconName: chosen ? "radio_button_checked" : "radio_button_unchecked"
    iconColor: chosen ? Theme.primary : Theme.surfaceVariantText
    keywords: "wine proton runner default installed remove windows"
    Accessible.role: Accessible.RadioButton
    Accessible.checked: chosen
}
