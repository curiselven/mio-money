package domain

import (
	"context"
	"testing"
	"time"
)

// healthRepo satisfies only the calls DataHealth makes; the embedded nil
// interface panics if the implementation grows a new dependency here.
type healthRepo struct {
	Repo
	accounts []Account
	dates    map[string]string
	pending  []*Snapshot
	changes  []PurposeChange
}

func (r *healthRepo) ListAccounts(context.Context) ([]Account, error) {
	return r.accounts, nil
}

func (r *healthRepo) LastConfirmedDates(context.Context) (map[string]string, error) {
	return r.dates, nil
}

func (r *healthRepo) ListPending(context.Context) ([]*Snapshot, error) {
	return r.pending, nil
}

func (r *healthRepo) PendingPurposeChanges(context.Context) ([]PurposeChange, error) {
	return r.changes, nil
}

func healthService(t *testing.T) (*Service, *healthRepo) {
	t.Helper()
	repo := &healthRepo{
		accounts: []Account{
			{ID: "acc_fresh", Name: "示例现金"},
			{ID: "acc_at", Name: "示例临界账户"},
			{ID: "acc_stale", Name: "示例陈旧账户"},
			{ID: "acc_missing", Name: "示例新账户"},
			{ID: "acc_parent", Name: "示例上级组合"},
			{ID: "acc_child", Name: "示例下级组合", ParentID: "acc_parent"},
			{ID: "acc_archived", Name: "示例归档账户", Archived: true},
			{ID: "acc_archived_child", Name: "示例归档下的组合", ParentID: "acc_archived"},
		},
		dates: map[string]string{
			"acc_fresh":          "2026-11-10",
			"acc_at":             "2026-10-21",
			"acc_stale":          "2026-10-20",
			"acc_parent":         "2026-09-01",
			"acc_child":          "2026-11-19",
			"acc_archived":       "2026-01-01",
			"acc_archived_child": "2026-01-01",
		},
		pending: []*Snapshot{{ID: "snap_1"}, {ID: "snap_2"}},
		changes: []PurposeChange{{ID: "chg_1"}, {ID: "chg_2"}, {ID: "chg_3"}},
	}
	svc := NewService(repo, 0.2)
	svc.now = func() time.Time { return time.Date(2026, 11, 20, 18, 30, 0, 0, time.Local) }
	return svc, repo
}

func findHealth(t *testing.T, health *DataHealth, id string) DataHealthAccount {
	t.Helper()
	for _, account := range health.Accounts {
		if account.AccountID == id {
			return account
		}
	}
	t.Fatalf("account %s missing from %+v", id, health.Accounts)
	return DataHealthAccount{}
}

func TestDataHealthStatuses(t *testing.T) {
	svc, _ := healthService(t)
	health, err := svc.DataHealth(context.Background(), DefaultStaleAfterDays, "2026-11-20")
	if err != nil {
		t.Fatal(err)
	}
	if health.AsOf != "2026-11-20" || health.StaleAfterDays != 30 {
		t.Fatalf("header = %+v", health)
	}

	cases := []struct {
		id     string
		status string
		days   *int
		asOf   string
	}{
		{"acc_fresh", DataHealthFresh, intPtr(10), "2026-11-10"},
		{"acc_at", DataHealthFresh, intPtr(30), "2026-10-21"},
		{"acc_stale", DataHealthStale, intPtr(31), "2026-10-20"},
		{"acc_missing", DataHealthMissing, nil, ""},
		{"acc_child", DataHealthFresh, intPtr(1), "2026-11-19"},
		{"acc_parent", DataHealthFresh, intPtr(1), "2026-11-19"},
	}
	for _, tc := range cases {
		row := findHealth(t, health, tc.id)
		if row.Status != tc.status || row.LastSnapshotAsOf != tc.asOf {
			t.Fatalf("%s = %+v, want status %s as_of %q", tc.id, row, tc.status, tc.asOf)
		}
		if tc.days == nil {
			if row.DaysSince != nil {
				t.Fatalf("%s days = %d, want nil", tc.id, *row.DaysSince)
			}
			continue
		}
		if row.DaysSince == nil || *row.DaysSince != *tc.days {
			t.Fatalf("%s days = %v, want %d", tc.id, row.DaysSince, *tc.days)
		}
	}

	if health.StaleCount != 1 || health.MissingCount != 1 {
		t.Fatalf("counts = stale %d missing %d", health.StaleCount, health.MissingCount)
	}
	if len(health.Accounts) != 6 {
		t.Fatalf("accounts = %+v", health.Accounts)
	}
	for _, account := range health.Accounts {
		if account.AccountID == "acc_archived" || account.AccountID == "acc_archived_child" {
			t.Fatalf("archived account leaked into health: %+v", account)
		}
	}
	if health.PendingSnapshots != 2 || health.PendingPurposeChanges != 3 {
		t.Fatalf("pending = %d snapshots, %d changes", health.PendingSnapshots, health.PendingPurposeChanges)
	}
}

func TestDataHealthDefaults(t *testing.T) {
	svc, _ := healthService(t)
	health, err := svc.DataHealth(context.Background(), 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if health.StaleAfterDays != DefaultStaleAfterDays || health.AsOf != "2026-11-20" {
		t.Fatalf("defaults = %+v", health)
	}
}

func TestDataHealthValidation(t *testing.T) {
	svc, _ := healthService(t)
	ctx := context.Background()
	for _, threshold := range []int{-1, 3651} {
		if _, err := svc.DataHealth(ctx, threshold, "2026-11-20"); err == nil {
			t.Fatalf("threshold %d should be rejected", threshold)
		}
	}
	for _, threshold := range []int{1, 3650} {
		if _, err := svc.DataHealth(ctx, threshold, "2026-11-20"); err != nil {
			t.Fatalf("threshold %d should be accepted: %v", threshold, err)
		}
	}
	if _, err := svc.DataHealth(ctx, 30, "2026/11/20"); err == nil {
		t.Fatal("invalid as_of should be rejected")
	}
}

func intPtr(v int) *int { return &v }
