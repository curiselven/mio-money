package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func newDataFixture(t *testing.T) (*DataService, *store.Store, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "mio.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now().UTC()
	if err := st.UpsertAccount(t.Context(), &domain.Account{
		ID: "acc_data", Name: "虚构数据账户", Type: domain.AccountFund,
		Currency: "CNY", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(t.Context(), &domain.Snapshot{
		ID: "snp_data", AccountID: "acc_data", AsOf: "2026-12-01",
		Status: domain.StatusConfirmed, Source: domain.SourceManual, Currency: "CNY",
		Items:     []domain.Item{{Name: "虚构基金", Quantity: "1.5", MarketValueCents: 12345}},
		CreatedAt: now, ConfirmedAt: &now,
	}); err != nil {
		t.Fatal(err)
	}
	return NewDataService(st, dbPath), st, dbPath
}

func TestDataServiceBackupAndInspect(t *testing.T) {
	service, _, _ := newDataFixture(t)
	dest := filepath.Join(t.TempDir(), "backup.db")
	result, err := service.BackupTo(dest)
	if err != nil {
		t.Fatal(err)
	}
	if result.Path != dest || result.SizeBytes == 0 {
		t.Fatalf("result = %+v", result)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	st, err := store.OpenReadOnly(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accounts, err := st.ListAccounts(t.Context())
	if err != nil || len(accounts) != 1 || accounts[0].Name != "虚构数据账户" {
		t.Fatalf("backup accounts = %+v, err = %v", accounts, err)
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := service.InspectBackup(dest)
	if err != nil {
		t.Fatal(err)
	}
	if inspection.SchemaVersion != latest || inspection.WillMigrate {
		t.Fatalf("inspection = %+v", inspection)
	}
}

func TestDataServiceInspectRejectsRandomFile(t *testing.T) {
	service, _, _ := newDataFixture(t)
	path := filepath.Join(t.TempDir(), "random.bin")
	if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.InspectBackup(path); err == nil {
		t.Fatal("random file was accepted")
	}
}

func TestDataServiceExportWritesVersionedJSON(t *testing.T) {
	service, _, _ := newDataFixture(t)
	dest := filepath.Join(t.TempDir(), "export.json")
	result, err := service.ExportTo(dest)
	if err != nil {
		t.Fatal(err)
	}
	if result.SizeBytes == 0 {
		t.Fatalf("result = %+v", result)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Format    string            `json:"format"`
		Accounts  []json.RawMessage `json:"accounts"`
		Snapshots []struct {
			Items []struct {
				Quantity         string `json:"quantity"`
				MarketValueCents int64  `json:"market_value_cents"`
			} `json:"items"`
		} `json:"snapshots"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document.Format != store.ExportFormat || len(document.Accounts) != 1 {
		t.Fatalf("document = %+v", document)
	}
	if len(document.Snapshots) != 1 || len(document.Snapshots[0].Items) != 1 ||
		document.Snapshots[0].Items[0].Quantity != "1.5" ||
		document.Snapshots[0].Items[0].MarketValueCents != 12345 {
		t.Fatalf("snapshots = %+v", document.Snapshots)
	}
	if strings.Contains(string(data), "audit_log") || strings.Contains(string(data), "content_changes") {
		t.Fatal("export contains an excluded table")
	}
}

func TestDataServiceRefusesEmptyDestinationAndDatabaseOverwrite(t *testing.T) {
	service, _, dbPath := newDataFixture(t)
	if _, err := service.BackupTo(""); err == nil {
		t.Fatal("empty backup destination succeeded")
	}
	if _, err := service.ExportTo(""); err == nil {
		t.Fatal("empty export destination succeeded")
	}
	if _, err := service.ExportTo(dbPath); err == nil {
		t.Fatal("export over the database succeeded")
	}
	if _, err := service.InspectBackup(""); err == nil {
		t.Fatal("empty backup source succeeded")
	}
}
