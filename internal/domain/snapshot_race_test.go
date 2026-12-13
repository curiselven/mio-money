package domain_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

// readBarrier makes both callers finish their read before either writes. The
// MCP server and the desktop bridge call the same Service from separate
// goroutines, so this order is reachable in the running app.
type readBarrier struct {
	*store.Store
	mu   sync.Mutex
	read int
	want int
	ch   chan struct{}
}

func newReadBarrier(st *store.Store, want int) *readBarrier {
	return &readBarrier{Store: st, want: want, ch: make(chan struct{})}
}

func (b *readBarrier) wait() {
	b.mu.Lock()
	b.read++
	if b.read == b.want {
		close(b.ch)
	}
	b.mu.Unlock()
	<-b.ch
}

func (b *readBarrier) GetSnapshot(ctx context.Context, id string) (*domain.Snapshot, error) {
	sn, err := b.Store.GetSnapshot(ctx, id)
	if err != nil {
		return nil, err
	}
	b.wait()
	return sn, nil
}

func (b *readBarrier) LastConfirmed(ctx context.Context, accountID string) (*domain.Snapshot, error) {
	sn, err := b.Store.LastConfirmed(ctx, accountID)
	if err != nil {
		return nil, err
	}
	b.wait()
	return sn, nil
}

func raceStore(t *testing.T) *store.Store {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	st, err := store.Open(fmt.Sprintf("file:race_%s?mode=memory&cache=shared", name))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func raceAccount(t *testing.T, st *store.Store, id, name string) *domain.Account {
	t.Helper()
	now := time.Now().UTC()
	acc := &domain.Account{
		ID: id, Name: name, Type: domain.AccountCash,
		Currency: "CNY", CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertAccount(context.Background(), acc); err != nil {
		t.Fatalf("upsert account: %v", err)
	}
	return acc
}

func TestConcurrentConfirmAppliesOnce(t *testing.T) {
	ctx := context.Background()
	st := raceStore(t)
	acc := raceAccount(t, st, "acc_race_confirm", "虚构现金")
	sn := &domain.Snapshot{
		ID: "snp_race_confirm", AccountID: acc.ID, AsOf: "2026-11-01",
		Status: domain.StatusPending, Source: domain.SourceManual,
		Currency: "CNY", CashCents: int64p(100_00), CreatedAt: time.Now().UTC(),
	}
	if err := st.InsertSnapshot(ctx, sn); err != nil {
		t.Fatalf("insert snapshot: %v", err)
	}

	svc := domain.NewService(newReadBarrier(st, 2), 0.2)
	errs := make([]error, 2)
	results := make([]*domain.SnapshotActionResult, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = svc.Confirm(ctx, sn.ID)
		}(i)
	}
	wg.Wait()

	applied, already := 0, 0
	for i, err := range errs {
		if err != nil {
			t.Fatalf("confirm %d: %v", i, err)
		}
		switch results[i].Outcome {
		case domain.OutcomeConfirmed:
			applied++
		case domain.OutcomeAlreadyConfirmed:
			already++
		default:
			t.Fatalf("confirm %d outcome = %q", i, results[i].Outcome)
		}
	}
	if applied != 1 || already != 1 {
		t.Fatalf("outcomes = %d applied, %d already", applied, already)
	}
	audit, err := st.ListAudit(ctx, sn.ID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	confirms := 0
	for _, e := range audit {
		if e.Action == "confirm" {
			confirms++
		}
	}
	if confirms != 1 {
		t.Fatalf("confirm audit entries = %d, want 1", confirms)
	}
}

func TestConcurrentUndoUndoesOneSnapshot(t *testing.T) {
	ctx := context.Background()
	st := raceStore(t)
	acc := raceAccount(t, st, "acc_race_undo", "虚构现金")
	now := time.Now().UTC()
	t1 := now.Add(-2 * time.Hour)
	t2 := now.Add(-1 * time.Hour)
	for _, sn := range []*domain.Snapshot{
		{
			ID: "snp_race_undo_1", AccountID: acc.ID, AsOf: "2026-11-01",
			Status: domain.StatusConfirmed, Source: domain.SourceManual,
			Currency: "CNY", CashCents: int64p(100_00), CreatedAt: t1, ConfirmedAt: &t1,
		},
		{
			ID: "snp_race_undo_2", AccountID: acc.ID, AsOf: "2026-11-02",
			Status: domain.StatusConfirmed, Source: domain.SourceManual,
			Currency: "CNY", CashCents: int64p(110_00), CreatedAt: t2, ConfirmedAt: &t2,
		},
	} {
		if err := st.InsertSnapshot(ctx, sn); err != nil {
			t.Fatalf("insert snapshot %s: %v", sn.ID, err)
		}
	}

	svc := domain.NewService(newReadBarrier(st, 2), 0.2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.Undo(ctx, acc.ID)
		}(i)
	}
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("successful undos = %d, want 1 (errors: %v)", ok, errs)
	}
	first, err := st.GetSnapshot(ctx, "snp_race_undo_1")
	if err != nil {
		t.Fatalf("get first snapshot: %v", err)
	}
	second, err := st.GetSnapshot(ctx, "snp_race_undo_2")
	if err != nil {
		t.Fatalf("get second snapshot: %v", err)
	}
	if first.Status != domain.StatusConfirmed || second.Status != domain.StatusUndone {
		t.Fatalf("statuses = %s, %s; want confirmed, undone", first.Status, second.Status)
	}
}
