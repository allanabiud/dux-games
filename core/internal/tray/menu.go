package tray

import (
	"errors"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	menuPath  = dbus.ObjectPath("/MenuBar")
	menuIface = "com.canonical.dbusmenu"

	rootID int32 = 0
	// idSpan leaves every revision its own numbers, so a click on an outdated menu hits nothing.
	idSpan = 1000
)

var errUnknownID = errors.New("no such menu item")

// menuItem is the (ia{sv}av) node of dbusmenu.
type menuItem struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type itemProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

type menuEvent struct {
	ID    int32
	Event string
	Data  dbus.Variant
	Time  uint32
}

func entryID(revision uint32, index int) int32 {
	return int32(revision%1_000_000)*idSpan + int32(index) + 1
}

func (t *Tray) items() (uint32, []itemProps) {
	t.mu.Lock()
	defer t.mu.Unlock()
	items := make([]itemProps, 0, len(t.state.Menu))
	for i, entry := range t.state.Menu {
		props := map[string]dbus.Variant{"type": dbus.MakeVariant("separator")}
		if entry.Label != "" {
			// A single underscore would mark a shortcut letter.
			props = map[string]dbus.Variant{"label": dbus.MakeVariant(strings.ReplaceAll(entry.Label, "_", "__"))}
		}
		items = append(items, itemProps{entryID(t.revision, i), props})
	}
	return t.revision, items
}

func (t *Tray) clicked(id int32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, entry := range t.state.Menu {
		if entryID(t.revision, i) == id && entry.Run != nil {
			go entry.Run()
		}
	}
}

func (t *Tray) exportMenu() error {
	fixed := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitFalse} }
	props, err := prop.Export(t.conn, menuPath, prop.Map{menuIface: {
		"Version":       fixed(uint32(3)),
		"TextDirection": fixed("ltr"),
		"Status":        fixed("normal"),
		"IconThemePath": fixed([]string{}),
	}})
	if err != nil {
		return err
	}
	if err := t.conn.Export(menuMethods{t}, menuPath, menuIface); err != nil {
		return err
	}
	node := &introspect.Node{Name: string(menuPath), Interfaces: []introspect.Interface{
		introspect.IntrospectData, prop.IntrospectData,
		{Name: menuIface, Methods: introspect.Methods(menuMethods{}), Properties: props.Introspection(menuIface),
			Signals: []introspect.Signal{
				{Name: "LayoutUpdated", Args: []introspect.Arg{{Name: "revision", Type: "u"}, {Name: "parent", Type: "i"}}},
			}},
	}}
	return t.conn.Export(introspect.NewIntrospectable(node), menuPath, "org.freedesktop.DBus.Introspectable")
}

type menuMethods struct{ t *Tray }

func (m menuMethods) GetLayout(parent, depth int32, _ []string) (uint32, menuItem, *dbus.Error) {
	revision, items := m.t.items()
	if parent != rootID {
		for _, item := range items {
			if item.ID == parent {
				return revision, menuItem{item.ID, item.Props, []dbus.Variant{}}, nil
			}
		}
		return 0, menuItem{}, dbus.MakeFailedError(errUnknownID)
	}
	root := menuItem{
		ID:       rootID,
		Props:    map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")},
		Children: []dbus.Variant{},
	}
	if depth != 0 {
		for _, item := range items {
			root.Children = append(root.Children, dbus.MakeVariant(menuItem{item.ID, item.Props, []dbus.Variant{}}))
		}
	}
	return revision, root, nil
}

func (m menuMethods) GetGroupProperties(ids []int32, _ []string) ([]itemProps, *dbus.Error) {
	_, items := m.t.items()
	if len(ids) == 0 {
		return items, nil
	}
	found := []itemProps{}
	for _, item := range items {
		for _, id := range ids {
			if item.ID == id {
				found = append(found, item)
			}
		}
	}
	return found, nil
}

func (m menuMethods) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	_, items := m.t.items()
	for _, item := range items {
		if value, ok := item.Props[name]; ok && item.ID == id {
			return value, nil
		}
	}
	return dbus.Variant{}, dbus.MakeFailedError(errUnknownID)
}

func (m menuMethods) Event(id int32, event string, _ dbus.Variant, _ uint32) *dbus.Error {
	if event == "clicked" {
		m.t.clicked(id)
	}
	return nil
}

func (m menuMethods) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	for _, event := range events {
		_ = m.Event(event.ID, event.Event, event.Data, event.Time)
	}
	return []int32{}, nil
}

func (menuMethods) AboutToShow(int32) (bool, *dbus.Error) { return false, nil }

func (menuMethods) AboutToShowGroup([]int32) ([]int32, []int32, *dbus.Error) {
	return []int32{}, []int32{}, nil
}
