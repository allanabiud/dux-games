pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io

// Translations come from translations/<language>.json, such as pt_BR.json or de.json, by the system's language.
// DGAMES_LANGUAGE picks another one. Untranslated text stays in English.
Singleton {
    id: root

    readonly property string language: Quickshell.env("DGAMES_LANGUAGE") || Qt.locale().name
    readonly property var terms: Object.assign({}, general.terms, regional.terms)
    readonly property bool isRtl: Object.keys(terms).length > 0 && Qt.locale(language).textDirection === Qt.RightToLeft

    function tr(term, context) {
        return terms[term] || term;
    }

    component Catalog: FileView {
        readonly property var terms: {
            try {
                return loaded ? JSON.parse(text()) : {};
            } catch (error) {
                console.warn("translations: " + path + ": " + error);
                return {};
            }
        }

        blockLoading: true
        printErrors: false
    }

    Catalog {
        id: general
        path: Quickshell.shellPath("translations/" + root.language.split("_")[0] + ".json")
    }

    Catalog {
        id: regional
        path: root.language.includes("_") ? Quickshell.shellPath("translations/" + root.language + ".json") : ""
    }
}
