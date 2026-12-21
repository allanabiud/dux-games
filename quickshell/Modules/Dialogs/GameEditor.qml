import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

OverlayDialog {
    id: root

    property var game: ({})
    property string failure: ""
    readonly property bool isNew: !game.id
    readonly property bool windows: Games.isWindows(game)
    readonly property string automatic: "automatic"
    property string runner: automatic
    readonly property bool complete: nameField.text.trim() !== "" && execField.text.trim() !== ""

    signal artworkRequested(var game)

    function create(platform) {
        load({
            "platform": platform
        });
        execField.forceActiveFocus();
    }

    function edit(existing) {
        load(existing);
        nameField.forceActiveFocus();
    }

    function load(next) {
        game = next;
        failure = "";
        nameField.text = next.name || "";
        execField.text = next.exec || "";
        argsField.text = next.args || "";
        dirField.text = next.dir || "";
        prefixField.text = next.prefix || "";
        runner = next.runner || automatic;
        if (windows)
            Runners.refresh();
        variables.load(next.env || {});
        launchOptions.expanded = !!next.args || Object.keys(next.env || {}).length > 0;
        open();
    }

    // The folder usually carries the game's name: super-meat-boy/bin/start becomes Super Meat Boy.
    function nameFrom(path) {
        const folders = path.split("/").slice(1, -1).filter(part => !/^(bin(32|64)?|game|linux\w*|win(32|64|dows)?|binaries|x86(_64)?|x64|data)$/i.test(part));
        const folder = folders.length > 0 ? folders[folders.length - 1] : path.split("/").pop();
        return folder.replace(/[-_ ](win|windows|linux)(32|64)?$/i, "").replace(/[-_]+/g, " ").trim().replace(/(^|\s)\S/g, letter => letter.toUpperCase());
    }

    function submit() {
        if (!complete)
            return;
        if (!variables.valid) {
            launchOptions.expanded = true;
            failure = I18n.tr("Variable names use letters, digits and underscores, and don't start with a digit.");
            return;
        }
        Backend.call("games.save", {
            "game": {
                "id": game.id || "",
                "name": nameField.text,
                "exec": execField.text.trim(),
                "args": argsField.text.trim(),
                "dir": dirField.text.trim(),
                "hidden": game.hidden === true,
                "env": variables.collect(),
                "platform": game.platform || "",
                "runner": runner === automatic ? "" : runner,
                "prefix": prefixField.text.trim()
            }
        }, result => {
            if (result.error) {
                root.failure = result.error;
                return;
            }
            root.close();
        });
    }

    title: !isNew ? I18n.tr("Edit game") : windows ? I18n.tr("Add a Windows game") : I18n.tr("Add a Linux game")
    maximumWidth: 640
    acceptEnabled: complete

    ClippingRectangle {
        id: banner

        width: parent.width
        height: 120
        radius: Theme.cornerRadiusL
        color: Theme.cardSurface

        Backdrop {
            anchors.fill: parent
            visible: !root.isNew
            game: root.isNew ? null : root.game
        }

        Rectangle {
            anchors.fill: parent
            visible: !root.isNew
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop {
                    position: 0.3
                    color: Theme.withAlpha(Theme.hostSurface, 0.7)
                }
                GradientStop {
                    position: 0.85
                    color: Theme.withAlpha(Theme.hostSurface, 0)
                }
            }
        }

        ClippingRectangle {
            id: thumbnail

            anchors.left: parent.left
            anchors.leftMargin: Theme.spacingL
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(height / 1.5)
            height: parent.height - Theme.spacingL * 2
            radius: Theme.cornerRadiusM
            color: Theme.chipSurface

            GameArt {
                anchors.fill: parent
                game: root.isNew ? null : root.game
                kind: "grid"
                iconSize: 40
            }
        }

        Column {
            anchors.left: thumbnail.right
            anchors.leftMargin: Theme.spacingL
            anchors.right: artworkButton.visible ? artworkButton.left : parent.right
            anchors.rightMargin: Theme.spacingL
            anchors.verticalCenter: parent.verticalCenter
            spacing: Theme.spacingXS

            StyledText {
                width: parent.width
                text: nameField.text.trim() || (root.windows ? I18n.tr("New Windows game") : I18n.tr("New Linux game"))
                font.pixelSize: Theme.fontSizeXLarge
                font.weight: Theme.fontWeightMedium
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
            }

            StyledText {
                width: parent.width
                text: execField.text ? Paths.shortenHome(execField.text) : I18n.tr("Choose the file that starts it")
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceTextMedium
                wrapMode: Text.NoWrap
                elide: Text.ElideMiddle
            }
        }

        DActionButton {
            id: artworkButton

            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.margins: Theme.spacingM
            visible: !root.isNew
            buttonSize: Theme.iconButtonSize
            iconName: "image"
            iconColor: Theme.surfaceText
            backgroundColor: Theme.withAlpha(Theme.hostSurface, 0.6)
            tooltipText: I18n.tr("Change artwork")
            onClicked: {
                const target = root.game;
                root.close();
                root.artworkRequested(target);
            }
        }
    }

    Row {
        width: parent.width
        spacing: Theme.spacingS
        visible: root.failure !== ""

        DIcon {
            id: failureIcon
            name: "error"
            size: Theme.iconSizeMedium
            color: Theme.error
        }

        StyledText {
            width: parent.width - failureIcon.width - parent.spacing
            text: root.failure
            color: Theme.error
            wrapMode: Text.Wrap
        }
    }

    SettingsGroup {
        Column {
            // The group sets the real width, but skips a column that starts without one.
            width: parent.width
            spacing: Theme.spacingM

            DTextField {
                id: nameField
                width: parent.width
                outlined: true
                labelText: I18n.tr("Name")
                onAccepted: root.submit()
            }

            PathField {
                id: execField
                width: parent.width
                label: root.windows ? I18n.tr("Windows executable") : I18n.tr("Executable, AppImage or start script")
                dialogTitle: I18n.tr("Choose the file that starts the game")
                startDir: root.game.dir || (SettingsData.gamesFolders[0] ?? "")
                onAccepted: root.submit()
                onPicked: path => {
                    dirField.text = path.slice(0, path.lastIndexOf("/")) || "/";
                    if (nameField.text.trim() === "")
                        nameField.text = root.nameFrom(path);
                }
            }
        }
    }

    SettingsGroup {
        visible: root.windows

        SettingsDropdownRow {
            text: I18n.tr("Runs with")
            description: Runners.loaded && Runners.runners.length === 0 ? I18n.tr("Install Wine to play Windows games") : ""
            optionValues: [root.automatic, ...Runners.runners.map(runner => runner.id), ...(root.runner === root.automatic || Runners.runners.some(runner => runner.id === root.runner) ? [] : [root.runner])]
            options: optionValues.map(id => id !== root.automatic ? Runners.label(id) : Runners.standard ? I18n.tr("Automatic (%1)").arg(Runners.label(Runners.standard)) : I18n.tr("Automatic"))
            currentValue: root.runner
            onValueChanged: id => root.runner = id
        }
    }

    SettingsCard {
        id: launchOptions

        title: I18n.tr("Launch options")
        collapsible: true

        Column {
            width: parent.width
            spacing: Theme.spacingM

            DTextField {
                id: argsField
                width: parent.width
                outlined: true
                labelText: I18n.tr("Arguments")
                onAccepted: root.submit()
            }

            PathField {
                id: dirField
                width: parent.width
                folder: true
                label: I18n.tr("Working folder")
                placeholder: I18n.tr("The executable's own folder")
                dialogTitle: I18n.tr("Choose the working folder")
                onAccepted: root.submit()
            }

            PathField {
                id: prefixField
                width: parent.width
                visible: root.windows
                folder: true
                label: I18n.tr("Windows prefix")
                placeholder: I18n.tr("A new one for this game")
                dialogTitle: I18n.tr("Choose the prefix folder")
                onAccepted: root.submit()
            }
        }

        Column {
            width: parent.width
            spacing: Theme.spacingM

            StyledText {
                text: I18n.tr("Environment variables")
                font.weight: Theme.fontWeightMedium
            }

            VariableList {
                id: variables
                width: parent.width
            }
        }
    }

    actions: [
        DButton {
            text: root.isNew ? I18n.tr("Add") : I18n.tr("Save")
            enabled: root.acceptEnabled
            onClicked: root.submit()
        }
    ]
}
