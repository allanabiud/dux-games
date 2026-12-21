pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets

// Which DLLs a Windows game loads from its own folder instead of from Wine.
Column {
    id: root

    // As guides write them: n is the game's own file, b is Wine's, d is neither. Wine takes an empty order for the last.
    readonly property var orders: [["n,b", "n,b"], ["n", "n"], ["b,n", "b,n"], ["b", "b"], ["", "d"]]
    property string emptyText: ""
    property int revision: 0
    readonly property bool valid: {
        revision;
        for (let i = 0; i < rows.count; i++) {
            if (faulty(rows.get(i).name))
                return false;
        }
        return true;
    }

    function faulty(name) {
        return name !== "" && !/^\*?[A-Za-z0-9_.+-]+$/.test(name);
    }

    function load(dlls) {
        rows.clear();
        for (const name in dlls)
            rows.append({
                "name": name,
                "order": dlls[name]
            });
        revision++;
    }

    function collect() {
        const dlls = {};
        for (let i = 0; i < rows.count; i++) {
            const row = rows.get(i);
            if (row.name !== "")
                dlls[row.name] = row.order;
        }
        return dlls;
    }

    function add() {
        rows.append({
            "name": "",
            "order": "n,b"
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
            required property string order

            function focusName() {
                nameField.forceActiveFocus();
            }

            // Guides give these as winhttp=n,b.
            function rename(text) {
                const split = text.indexOf("=");
                if (split > 0) {
                    const order = text.slice(split + 1).replace(/[\s";]/g, "").replace(/native/g, "n").replace(/builtin/g, "b").replace(/^(d|disabled)$/, "");
                    if (root.orders.some(entry => entry[0] === order))
                        rows.setProperty(index, "order", order);
                    nameField.text = text.slice(0, split).trim();
                }
                rows.setProperty(index, "name", nameField.text.trim());
                root.revision++;
            }

            width: root.width
            spacing: Theme.spacingS

            DTextField {
                id: nameField

                width: row.width - choice.width - remove.width - row.spacing * 2
                outlined: true
                labelText: I18n.tr("DLL")
                placeholderText: "winhttp"
                isError: root.faulty(row.name)
                onTextEdited: row.rename(text)
                Component.onCompleted: text = row.name
            }

            DDropdown {
                id: choice

                y: nameField.containerTop + (nameField.containerHeight - height) / 2
                dropdownWidth: Math.round(row.width * 0.2)
                width: dropdownWidth
                options: root.orders.map(entry => entry[1])
                currentValue: root.orders.find(entry => entry[0] === row.order)?.[1] ?? row.order
                onValueChanged: value => {
                    rows.setProperty(row.index, "order", root.orders.find(entry => entry[1] === value)[0]);
                    root.revision++;
                }
            }

            DActionButton {
                id: remove

                y: nameField.containerTop + (nameField.containerHeight - height) / 2
                buttonSize: Theme.iconButtonSize
                iconName: "close"
                tooltipText: I18n.tr("Remove DLL")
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
