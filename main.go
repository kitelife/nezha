package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/applog"
)

//go:embed resources/tray.png
var trayIcon []byte

var (
	mainWin  *mygo.Window
	guideWin *mygo.Window
	appTray  *mygo.Tray
	quitting bool
)

// System describes the running application to the frontend.
type System struct{}

// Platform returns the operating system the app runs on, e.g. "darwin".
func (System) Platform() string {
	return runtime.GOOS
}

// Version returns the application version.
func (System) Version() string {
	return mygo.App.Version()
}

// Logs returns the runtime log lines from the last hour, oldest first.
func (System) Logs() []applog.LogEntry {
	return applog.Recent()
}

func main() {
	applog.Install()
	app := mygo.App
	app.SetName("哪吒-小能手")
	useLegacyDataDir(app)

	mygo.Bind(System{})
	mygo.Bind(Video{})
	mygo.Bind(Files{})
	mygo.Bind(QrCode{})
	mygo.Bind(Desktop{})
	mygo.Bind(NewShare())
	mygo.Bind(Archive{})
	mygo.Bind(Settings{})
	mygo.Bind(Classics{})
	mygo.Bind(MR{})
	mygo.Bind(Speech{})

	app.WhenReady(func() {
		app.SetMenu(buildMenu())
		openMainWindow()
		setUpTray()
		// Open the MR database at startup so tasks interrupted by the last
		// exit are marked failed before the page reads them.
		if _, err := getMRManager(); err != nil {
			log.Printf("初始化 MR 分析失败: %v", err)
		}
	})

	// Closing the window hides it instead of quitting; the menu bar icon
	// and the Dock bring it back.
	app.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	app.OnWindowAllClosed(func() {
		// Fall back to quitting when the menu bar icon is unavailable.
		if !quitting && appTray == nil && runtime.GOOS != "darwin" {
			app.Quit()
		}
	})
	app.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			openMainWindow()
		}
	})
	app.OnWillQuit(func(*mygo.QuitEvent) {
		if appTray != nil {
			appTray.Destroy()
			appTray = nil
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// useLegacyDataDir keeps the data directory earlier versions used, so
// existing users keep their uploaded-file history and COS configuration.
func useLegacyDataDir(app *mygo.Application) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".x-nezha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("create data directory: %v", err)
		return
	}
	app.SetPath(mygo.PathUserData, dir)
}

func buildMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleEditMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "使用指南", Click: func(*mygo.MenuItem, *mygo.Window) { openGuideWindow() }},
		}},
	})
}

// setUpTray adds the menu bar icon. A left click brings the window back;
// the context menu offers the same and Quit.
func setUpTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "nezha",
		Icon:           trayIcon,
		IconIsTemplate: true,
		ToolTip:        "哪吒-小能手",
	})
	if err != nil {
		log.Printf("create tray icon: %v", err)
		return
	}
	appTray = tray

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示小能手", Click: func(*mygo.MenuItem, *mygo.Window) { openMainWindow() }},
		{Label: "使用指南", Click: func(*mygo.MenuItem, *mygo.Window) { openGuideWindow() }},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
	if runtime.GOOS == "linux" {
		// Linux panels open a tray's menu; the menu carries the window.
		tray.SetMenu(menu)
	} else {
		// A tray menu would consume the primary click, which must bring
		// the window forward; install it for the right-click popup only.
		tray.OnClick(openMainWindow)
		tray.OnRightClick(func() {
			tray.SetMenu(menu)
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
	}
}

func openMainWindow() {
	if mainWin != nil && !mainWin.IsDestroyed() {
		mainWin.Show()
		mainWin.Focus()
		return
	}
	mainWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "小能手",
		Width:           1200,
		Height:          800,
		MinWidth:        960,
		MinHeight:       600,
		BackgroundColor: "#f5f5f5",
		StateKey:        "main",
		URL:             "/",
		// Draw our own title bar while keeping the native window controls.
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       44,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 15},
	})
	win := mainWin
	win.OnClose(func(e *mygo.CloseEvent) {
		// Without a tray icon there is no way back to a hidden window.
		if quitting || appTray == nil {
			return
		}
		e.PreventDefault()
		win.Hide()
	})
}

func openGuideWindow() {
	if guideWin != nil && !guideWin.IsDestroyed() {
		guideWin.Show()
		guideWin.Focus()
		return
	}
	guideWin = mygo.NewWindow(mygo.WindowOptions{
		Title:     "使用指南",
		Width:     800,
		Height:    600,
		MinWidth:  480,
		MinHeight: 360,
		URL:       "/guide.html",
	})
}
