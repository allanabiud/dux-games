import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.Services

// A folder new things go to. What is already there stays where it is.
SettingsRow {
    id: root

    property string usual: ""
    property bool choosing: false

    clickable: !choosing
    showChevron: true
    subtitle: Paths.shortenHome(SettingsData[settingKey] || usual)
    keywords: "default location folder directory path install prefix proton"
    onClicked: {
        choosing = true;
        Games.call("dialog.open", {
            "title": title,
            "dir": SettingsData[settingKey] || usual,
            "folder": true
        }, result => {
            if (result.path)
                SettingsData[root.settingKey] = result.path === root.usual ? "" : result.path;
        }, () => root.choosing = false);
    }
}
