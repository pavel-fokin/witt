//go:build darwin

// Command witt-desktop shows the notes of this computer in a window of its
// own: the page of `witt serve`, without a server to keep running.
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/local"
	"github.com/pavel-fokin/witt/internal/server"
	"github.com/pavel-fokin/witt/web"
)

// windowJS does in a page what the window needs of it: links that the window
// cannot follow itself go to openLink, and the top of the page moves the window.
//
//go:embed window.js
var windowJS string

func main() {
	d := &desktop{}
	handler, err := d.openNotes(context.Background())
	if err != nil {
		// An app started from the Dock has no terminal to say it in. The empty
		// lines are for the buttons of the window.
		handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "\n\n\nwitt cannot open the notes.\n\n"+err.Error(), http.StatusInternalServerError)
		})
	}
	d.gui = application.New(application.Options{
		Name:              "witt",
		Assets:            application.AssetOptions{Handler: handler, DisableLogging: true},
		ShouldQuit:        d.shouldQuit,
		RawMessageHandler: d.onMessage,
	})
	d.gui.Menu.SetApplicationMenu(menu())
	window := d.openWindow("/", true)
	if d.syncer != nil {
		d.syncer.report = func(ok bool) {
			window.SetTitle(title(ok))
			d.unsynced.Store(!ok)
			for _, w := range d.gui.Window.GetAll() {
				mark(w, "data-unsynced", !ok)
			}
		}
		d.gui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { go d.syncer.run() })
	}
	// Wails brings a hidden window back only when no other is open.
	d.gui.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		if d.hidden.Swap(false) {
			window.Show()
		}
	})
	if err := d.gui.Run(); err != nil {
		log.Fatal(err)
	}
}

// title says when the notes are not synced with the remote, for the Window menu
// and Mission Control. In the window the page says it. The CLI tells why.
func title(synced bool) string {
	if synced {
		return "witt"
	}
	return "witt – not synced"
}

// menu is the default one without Help, which leads to the site of Wails.
func menu() *application.Menu {
	m := application.NewMenu()
	for _, role := range []application.Role{application.AppMenu, application.FileMenu, application.EditMenu, application.ViewMenu, application.WindowMenu} {
		m.AddRole(role)
	}
	return m
}

type desktop struct {
	gui    *application.App
	saves  saves
	syncer *syncer // nil if the notes could not be opened

	unsynced atomic.Bool // the last sync failed
	hidden   atomic.Bool // the main window was closed
	quitting atomic.Bool // the windows are saving before the app quits
	saved    atomic.Bool // and they are done
}

// openNotes returns the handler of the page. The database stays open until the
// process ends.
func (d *desktop) openNotes(ctx context.Context) (http.Handler, error) {
	home, err := local.Home()
	if err != nil {
		return nil, err
	}
	notes, _, err := local.Open(ctx, home, core.SourceWeb)
	if err != nil {
		return nil, err
	}
	d.syncer = newSyncer(notes, home)
	handler, err := server.New(notes, web.Dist, server.Config{Mode: server.Desktop})
	if err != nil {
		return nil, err
	}
	return d.saves.track(handler, d.syncer.noteSaved), nil
}

// openWindow opens a page. Closing the main window only hides it, as in other
// Mac apps: a click on the Dock brings it back.
func (d *desktop) openWindow(path string, main bool) *application.WebviewWindow {
	window := d.gui.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: title(true), Width: 1100, Height: 760, URL: path, JS: windowJS,
		// Narrower, the header has no room for its controls beside the buttons of the window.
		MinWidth: 380,
		// The page takes the whole window, with the buttons of the window over it.
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
	})
	// Also after a reload, which forgets the marks.
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		mark(window, "data-unsynced", d.unsynced.Load())
		mark(window, "data-fullscreen", window.IsFullscreen())
	})
	window.OnWindowEvent(events.Common.WindowFullscreen, func(*application.WindowEvent) { mark(window, "data-fullscreen", true) })
	window.OnWindowEvent(events.Common.WindowUnFullscreen, func(*application.WindowEvent) { mark(window, "data-fullscreen", false) })
	var saved atomic.Bool
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if saved.Load() {
			return
		}
		event.Cancel()
		go func() {
			leaveFullscreen(window)
			if main {
				d.hidden.Store(true)
				window.Hide()
				return
			}
			d.saves.after(func() { window.Hide() })
			saved.Store(true)
			window.Close()
		}()
	})
	return window
}

// mark sets or removes an attribute of the root of the page, for its styles.
func mark(window application.Window, attribute string, on bool) {
	window.ExecJS(fmt.Sprintf("document.documentElement.toggleAttribute(%q, %t)", attribute, on))
}

// leaveFullscreen waits until the window is out of full screen. Hidden in it, a
// window leaves an empty screen behind.
func leaveFullscreen(window *application.WebviewWindow) {
	if !window.IsFullscreen() {
		return
	}
	left := make(chan struct{}, 1)
	stop := window.OnWindowEvent(events.Common.WindowUnFullscreen, func(*application.WindowEvent) {
		select {
		case left <- struct{}{}:
		default:
		}
	})
	defer stop()
	window.UnFullscreen()
	select {
	case <-left:
	case <-time.After(3 * time.Second):
	}
}

// shouldQuit puts off quitting until the edit in the focused window is saved.
// Without a focused window there is nothing to wait for, and the app must not
// hold up a shutdown of the computer, which asks the person first and so takes
// the focus.
func (d *desktop) shouldQuit() bool {
	if d.saved.Load() {
		return true
	}
	if d.quitting.Load() {
		return false
	}
	var focused application.Window
	for _, window := range d.gui.Window.GetAll() {
		if window.IsFocused() {
			focused = window
		}
	}
	if focused == nil {
		return true
	}
	if d.quitting.CompareAndSwap(false, true) {
		go func() {
			d.saves.after(func() { focused.Hide() })
			if d.syncer != nil {
				d.syncer.finish()
			}
			d.saved.Store(true)
			d.gui.Quit()
		}()
	}
	return false
}

// onMessage gets the messages of window.js.
func (d *desktop) onMessage(_ application.Window, message string, _ *application.OriginInfo) {
	if link, ok := strings.CutPrefix(message, "open "); ok {
		d.openLink(link)
	}
}

// openLink opens a page of witt in another window, and a site in the browser.
// The text of a note can have any link, so other kinds are not opened.
func (d *desktop) openLink(link string) {
	path, external := target(link)
	switch {
	case external:
		if err := d.gui.Browser.OpenURL(link); err != nil {
			log.Printf("open %s: %v", link, err)
		}
	case path != "":
		d.openWindow(path, false)
	}
}

// target returns the path of a page of witt, or whether the link is for the
// browser or the mail app. For any other link it is "" and false.
func target(link string) (path string, external bool) {
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	switch u.Scheme {
	case "wails":
		if u.Host == "localhost" {
			return u.RequestURI(), false
		}
	case "http", "https", "mailto":
		return "", true
	}
	return "", false
}
