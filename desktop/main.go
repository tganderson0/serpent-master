package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func main() {
	override := flag.String("server", "", "HTTPS or local HTTP origin of your Serpentmaster server")
	flag.Parse()
	if err := run(*override); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(override string) error {
	configRoot, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	configDir := filepath.Join(configRoot, "Serpentmaster")
	configFile := filepath.Join(configDir, "server.txt")

	var startURL string
	switch {
	case override != "":
		startURL, err = editorURL(override)
	default:
		var saved []byte
		saved, err = os.ReadFile(configFile)
		switch {
		case err == nil:
			startURL, err = editorURL(string(saved))
		case os.IsNotExist(err):
			var setup *http.Server
			setup, startURL, err = serveSetup(configFile)
			if err == nil {
				defer setup.Close()
			}
		}
	}
	if err != nil {
		return fmt.Errorf("configure Serpentmaster: %w", err)
	}

	app := application.New(application.Options{
		Name: "Serpentmaster",
		Assets: application.AssetOptions{
			Handler:        http.NotFoundHandler(),
			DisableLogging: true,
		},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux: application.LinuxOptions{ApplicationID: "com.serpentsoftheeast.serpentmaster"},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(configDir, "WebView2"),
		},
	})
	if icon := dockIcon(); icon != nil {
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidFinishLaunching, func(*application.ApplicationEvent) {
			app.SetIcon(icon)
		})
	}
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Serpentmaster",
		URL:       startURL,
		Width:     1200,
		Height:    800,
		MinWidth:  480,
		MinHeight: 400,
	})
	return app.Run()
}

func dockIcon() []byte {
	if runtime.GOOS != "darwin" {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	// An unbundled development binary has no Resources directory.
	icon, _ := os.ReadFile(filepath.Join(filepath.Dir(executable), "..", "Resources", "Serpentmaster.icns"))
	if len(icon) == 0 {
		return nil
	}
	return icon
}
