package main

import (
	"context"
	"embed"
	"flag"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/curiselven/mio-money/internal/backup"
	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/httpserver"
	"github.com/curiselven/mio-money/internal/store"
)

//go:embed assets
var assets embed.FS

func main() {
	dbPath := flag.String("db", store.DefaultPath(), "SQLite database path")
	mcpAddr := flag.String("mcp-addr", httpserver.DefaultAddr, "127.0.0.1 address and port for desktop HTTP MCP")
	maxChange := flag.Float64("max-change", 20, "anomaly threshold percentage")
	flag.Parse()

	if *maxChange < 0 {
		log.Fatal("--max-change must be >= 0")
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		log.Fatalf("schema version: %v", err)
	}
	if outcome := startupRestore(*dbPath, latest, backup.RestoreOptions{}); outcome != nil {
		if outcome.OK {
			log.Printf("restore applied from %s (safety backup %s)", outcome.Source, outcome.SafetyBackup)
		} else {
			log.Printf("restore failed, database unchanged: %s", outcome.Error)
		}
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()

	svc := domain.NewService(st, *maxChange/100)
	today := time.Now().Format("2006-01-02")
	if result, err := svc.SyncLoans(context.Background(), today, ""); err != nil {
		log.Printf("loan sync: %v", err)
	} else if result.Created > 0 {
		log.Printf("loan sync: wrote %d snapshots", result.Created)
	}
	if result, err := svc.SyncRecurringPlans(context.Background(), today); err != nil {
		log.Printf("recurring sync: %v", err)
	} else if result.Generated > 0 {
		log.Printf("recurring sync: wrote %d runs (%d pending)", result.Generated, result.Pending)
	}
	syncCtx, stopRecurringSync := context.WithCancel(context.Background())
	defer stopRecurringSync()
	go startRecurringSyncLoop(syncCtx, recurringSyncInterval, svc)
	pending := NewPendingService(svc)
	overview := NewOverviewService(svc)
	changes := NewChangeService(svc)
	loans := NewLoanService(svc)
	efundImport := NewEfundService(svc, st, *dbPath)
	accounts := NewAccountService(svc, st)
	plans := NewPlanService(svc)
	cashFlows := NewCashFlowService(svc)
	transfers := NewTransferService(svc)
	recurring := NewRecurringService(svc)
	app := application.New(application.Options{
		Name: "Mio",
		Services: []application.Service{
			application.NewService(pending),
			application.NewService(&PreferencesService{st}),
			application.NewService(&ContentService{st}),
			application.NewService(&PurposeService{svc}),
			application.NewService(overview),
			application.NewService(changes),
			application.NewService(loans),
			application.NewService(efundImport),
			application.NewService(accounts),
			application.NewService(plans),
			application.NewService(cashFlows),
			application.NewService(transfers),
			application.NewService(recurring),
			application.NewService(NewDataService(st, *dbPath)),
			application.NewService(NewGrantService(st, *mcpAddr)),
			application.NewService(newMCPService(*dbPath, *mcpAddr, svc, st)),
		},
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			DisableLogging: true,
		},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           "Mio · 总览",
		URL:             "/",
		Width:           defaultWindowWidth,
		Height:          defaultWindowHeight,
		InitialPosition: application.WindowCentered,
		Hidden:          true,
	})
	restoreAndTrackWindowState(app, window, windowStatePath(*dbPath))
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
