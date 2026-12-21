package backend

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/duxlabs-dev/dux-go/portal"
	"github.com/godbus/dbus/v5"
)

const (
	portalDest   = "org.freedesktop.portal.Desktop"
	portalPath   = "/org/freedesktop/portal/desktop"
	requestIface = "org.freedesktop.portal.Request"
)

func pickPath(ctx context.Context, conn *dbus.Conn, title, dir string, folder bool) (string, error) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		dir = ""
	}
	if folder {
		return pickFolder(ctx, conn, title, dir)
	}
	picked, err := portal.OpenFile(ctx, conn, portal.OpenFileOptions{Title: title, Dir: dir})
	if err != nil || len(picked) == 0 {
		return "", err
	}
	return picked[0], nil
}

// pickFolder asks for a folder, which dux-go's OpenFile has no option for.
func pickFolder(ctx context.Context, conn *dbus.Conn, title, dir string) (string, error) {
	token := "dgames" + strconv.FormatInt(time.Now().UnixNano(), 36)
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	request := dbus.ObjectPath(portalPath + "/request/" + sender + "/" + token)
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(requestIface),
		dbus.WithMatchMember("Response"),
		dbus.WithMatchObjectPath(request),
	); err != nil {
		return "", err
	}
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)

	options := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"directory":    dbus.MakeVariant(true),
	}
	if dir != "" {
		options["current_folder"] = dbus.MakeVariant(append([]byte(dir), 0))
	}
	call := conn.Object(portalDest, portalPath).CallWithContext(ctx, "org.freedesktop.portal.FileChooser.OpenFile", 0, "", title, options)
	if call.Err != nil {
		return "", portal.ErrNoPortal
	}
	for {
		select {
		case <-ctx.Done():
			_ = conn.Object(portalDest, request).Call(requestIface+".Close", 0).Err
			return "", ctx.Err()
		case sig, ok := <-signals:
			if !ok {
				return "", dbus.ErrClosed
			}
			if sig.Path == request && sig.Name == requestIface+".Response" && len(sig.Body) == 2 {
				return folderFrom(sig.Body)
			}
		}
	}
}

func folderFrom(body []any) (string, error) {
	if code, _ := body[0].(uint32); code != 0 {
		return "", portal.ErrCancelled
	}
	results, _ := body[1].(map[string]dbus.Variant)
	uris, _ := results["uris"].Value().([]string)
	if len(uris) == 0 {
		return "", portal.ErrCancelled
	}
	picked, err := url.Parse(uris[0])
	if err != nil || picked.Scheme != "file" {
		return "", errors.New("only local folders can be used")
	}
	return picked.Path, nil
}
