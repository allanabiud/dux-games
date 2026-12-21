pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

SettingsPage {
    id: root

    readonly property string keyUrl: "https://www.steamgriddb.com/profile/preferences/api"
    readonly property int incomplete: Games.games.filter(game => ["grid", "hero", "logo", "icon"].some(kind => !game.art?.[kind])).length
    property bool checkingKey: false
    property string keyFailure: ""

    function saveKey(key) {
        checkingKey = true;
        keyFailure = "";
        Backend.call("art.setKey", {
            "key": key
        }, result => {
            root.checkingKey = false;
            root.keyFailure = result.error || "";
            if (result.error)
                return;
            if (key)
                Backend.call("art.fetchMissing", null, null);
        });
    }

    SettingsCard {
        title: "SteamGridDB"

        SettingsRow {
            iconName: Artwork.hasKey ? "check_circle" : "key"
            iconColor: Artwork.hasKey ? Theme.success : Theme.surfaceVariantText
            title: Artwork.hasKey ? I18n.tr("API key saved") : I18n.tr("API key")
            subtitle: Artwork.hasKey ? I18n.tr("Artwork downloads when you add a game") : I18n.tr("Free with a SteamGridDB account")
            keywords: "steamgriddb account token artwork"

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: Artwork.hasKey
                variant: "tonal"
                text: I18n.tr("Forget")
                enabled: !root.checkingKey
                onClicked: root.saveKey("")
            }

            body: Row {
                width: parent.width
                height: visible ? implicitHeight : 0
                spacing: Theme.spacingS
                visible: !Artwork.hasKey

                DTextField {
                    id: keyField
                    width: parent.width - saveButton.width - parent.spacing
                    outlined: true
                    labelText: I18n.tr("Paste your key")
                    echoMode: TextInput.Password
                    isError: root.keyFailure !== ""
                    supportingText: root.keyFailure
                    onAccepted: root.saveKey(text)
                    onVisibleChanged: text = ""
                }

                DButton {
                    id: saveButton
                    y: keyField.containerTop + (keyField.containerHeight - height) / 2
                    busy: root.checkingKey
                    enabled: keyField.text.trim() !== "" && !root.checkingKey
                    text: I18n.tr("Save")
                    onClicked: root.saveKey(keyField.text)
                }
            }
        }

        SettingsLinkRow {
            visible: !Artwork.hasKey
            title: I18n.tr("Get a key")
            subtitle: "steamgriddb.com"
            url: root.keyUrl
        }
    }

    SettingsCard {
        title: I18n.tr("Library")

        SettingsRow {
            title: I18n.tr("Missing artwork")
            subtitle: {
                if (Artwork.busy)
                    return I18n.tr("%1 of %2 games done").arg(Artwork.done).arg(Artwork.total);
                if (root.incomplete === 0)
                    return I18n.tr("Nothing missing");
                return root.incomplete === 1 ? I18n.tr("1 game is missing artwork") : I18n.tr("%1 games are missing artwork").arg(root.incomplete);
            }
            keywords: "fetch download covers banners logos icons"

            DButton {
                anchors.verticalCenter: parent.verticalCenter
                variant: "tonal"
                busy: Artwork.busy
                enabled: Artwork.hasKey && !Artwork.busy && root.incomplete > 0
                text: I18n.tr("Fetch")
                onClicked: Games.call("art.fetchMissing", null)
            }
        }
    }
}
