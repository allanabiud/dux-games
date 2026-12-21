pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets

// Environment variables as name and value pairs.
Column {
    id: root

    readonly property bool valid: {
        revision;
        for (let i = 0; i < rows.count; i++) {
            if (faulty(rows.get(i)))
                return false;
        }
        return true;
    }
    property string emptyText: ""
    property int revision: 0

    function faulty(row) {
        return row.name === "" ? row.value !== "" : !/^[A-Za-z_][A-Za-z0-9_]*$/.test(row.name);
    }

    function load(env) {
        rows.clear();
        for (const name in env)
            rows.append({
                "name": name,
                "value": env[name]
            });
        revision++;
    }

    function collect() {
        const env = {};
        for (let i = 0; i < rows.count; i++) {
            const row = rows.get(i);
            if (row.name !== "")
                env[row.name] = row.value;
        }
        return env;
    }

    function add() {
        rows.append({
            "name": "",
            "value": ""
        });
        revision++;
        repeater.itemAt(rows.count - 1).focusName();
    }

    spacing: Theme.spacingS

    ListModel {
        id: rows
    }

    Repeater {
        id: repeater

        model: rows

        Row {
            id: row

            required property int index
            required property string name
            required property string value

            function focusName() {
                nameField.forceActiveFocus();
            }

            // A pasted NAME=value fills both fields.
            function rename(text) {
                const split = text.indexOf("=");
                if (split > 0) {
                    rows.setProperty(index, "value", text.slice(split + 1));
                    valueField.text = text.slice(split + 1);
                    nameField.text = text.slice(0, split).trim();
                    valueField.forceActiveFocus();
                }
                rows.setProperty(index, "name", nameField.text.trim());
                root.revision++;
            }

            width: root.width
            spacing: Theme.spacingS

            DTextField {
                id: nameField

                width: Math.round((row.width - remove.width - row.spacing * 2) * 0.42)
                outlined: true
                labelText: I18n.tr("Name")
                isError: root.revision >= 0 && root.faulty(row) && (!inputFocused || text !== "")
                onTextEdited: row.rename(text)
                Component.onCompleted: text = row.name
            }

            DTextField {
                id: valueField

                width: row.width - nameField.width - remove.width - row.spacing * 2
                outlined: true
                labelText: I18n.tr("Value")
                onTextEdited: {
                    rows.setProperty(row.index, "value", text);
                    root.revision++;
                }
                Component.onCompleted: text = row.value
            }

            DActionButton {
                id: remove

                y: nameField.containerTop + (nameField.containerHeight - height) / 2
                buttonSize: Theme.iconButtonSize
                iconName: "close"
                tooltipText: I18n.tr("Remove variable")
                onClicked: {
                    rows.remove(row.index);
                    root.revision++;
                }
            }
        }
    }

    StyledText {
        width: parent.width
        visible: rows.count === 0
        text: root.emptyText
        color: Theme.surfaceVariantText
        wrapMode: Text.Wrap
    }
}
