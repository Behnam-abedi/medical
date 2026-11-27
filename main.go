package main

import (
	"embed"
	"log"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/app"
	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/repository/sqlite"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	paths, err := config.ResolvePaths("MedMarketIntelligence")
	if err != nil {
		log.Fatalf("خطا در مقداردهی مسیرهای برنامه: %v", err)
	}

	dbPath := filepath.Join(paths.DataDir, "medmarket.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		log.Fatalf("خطا در راه‌اندازی دیتابیس SQLite: %v", err)
	}

	application := app.NewApp(paths, db)
	application.SetEventEmitter(wailsruntime.EventsEmit)

	err = wails.Run(&options.App{
		Title:     "MedMarket Intelligence — سیستم هوشمند تحلیل بازار تجهیزات پزشکی",
		Width:     1360,
		Height:    840,
		MinWidth:  1024,
		MinHeight: 680,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 15, G: 23, B: 42, A: 1},
		OnStartup:        application.Startup,
		OnShutdown:       application.Shutdown,
		Bind: []interface{}{
			application,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
	})

	if err != nil {
		_ = db.Close()
		log.Fatalf("خطا در اجرای نرم‌افزار دسکتاپ: %v", err)
	}
}