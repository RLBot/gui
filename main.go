package main

import (
	"embed"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	// "github.com/wailsapp/wails/v3/pkg/options"
	// "github.com/wailsapp/wails/v3/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func checkNvidia() bool {
	cmd := exec.Command("nvidia-smi")
	output, err := cmd.CombinedOutput()

	if err != nil {
		// nvidia-smi likely not installed or not in PATH
		return false
	}

	return strings.Contains(string(output), "NVIDIA")
}

func main() {
	// see https://github.com/tauri-apps/tauri/issues/9394
	if checkNvidia() {
		os.Setenv("__NV_DISABLE_EXPLICIT_SYNC", "1")
	}

	// Create an instance of the app structure
	appService := NewApp()
	options := application.Options{
		Name: "rlbotgui",
		Services: []application.Service{
			application.NewService(appService),
		},
		LogLevel: slog.LevelWarn,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: appService.icons.middleware,
		},
		// Not possible on linux unfortunately
		// TODO: Another reason to switch away from localstorage
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(os.Getenv("LOCALAPPDATA"), "RLBot5/webviewdata"),
		},
	}
	// Wails 3.2.0 runs bwrap to check if WebKitGTK can use its sandbox. Inside
	// Flatpak, bwrap cannot create a nested user namespace, so the check emits
	// a false warning. WebKitGTK uses the Flatpak portal, not bwrap, in this
	// environment. Drop the warning from that check. Keep other warnings.
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		logger := application.DefaultLogger(slog.LevelWarn)
		options.WarningHandler = func(message string) {
			if strings.Contains(message, "https://github.com/wailsapp/wails/issues/6172") {
				return
			}
			logger.Warn(message)
		}
	}
	app := application.New(options)

	// Create application with options
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "RLBotGUI",
		Width:     1300,
		Height:    870,
		MinWidth:  650,
		MinHeight: 400,
		// AssetServer: &assetserver.Options{
		// 	Assets: assets,
		// },
		BackgroundColour: application.NewRGBA(27, 38, 54, 1),
		// Bind: []interface{}{
		// 	app,
		// 	&HumanInfo{},
		// 	&PsyonixBotInfo{},
		// 	&BotInfo{},
		// 	*Player,
		// },
	})

	// go func() {
	// 	for {
	// 		now := time.Now().Format(time.RFC1123)
	// 		app.EmitEvent("time", now)
	// 		time.Sleep(time.Second)
	// 	}
	// }()

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}
