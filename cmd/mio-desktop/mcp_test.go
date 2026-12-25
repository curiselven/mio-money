package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/httpserver"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const fictionalToken = "fictional-mio-test-credential"

type mcpTestDB struct {
	path string
	svc  *domain.Service
	st   *store.Store
}

func mcpFixture(t *testing.T) mcpTestDB {
	t.Helper()
	t.Setenv("MIO_HTTP_TOKEN", fictionalToken)
	path := filepath.Join(t.TempDir(), "fictional.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetConfirmLargeChanges(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	return mcpTestDB{path, domain.NewService(st, 0.05), st}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func (db mcpTestDB) startDesktop(t *testing.T, addr string) *MCPService {
	t.Helper()
	s := newMCPService(db.path, addr, db.svc, db.st)
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.ServiceShutdown() })
	select {
	case <-s.ready:
	case <-time.After(4 * time.Second):
		t.Fatal("desktop MCP status timed out")
	}
	return s
}

type fictionalBearer struct{}

func (fictionalBearer) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+fictionalToken)
	return http.DefaultTransport.RoundTrip(clone)
}

func connectTestMCP(t *testing.T, ctx context.Context, addr string) *sdk.ClientSession {
	t.Helper()
	session, err := sdk.NewClient(&sdk.Implementation{Name: "fictional-client", Version: "1"}, nil).Connect(ctx,
		&sdk.StreamableClientTransport{Endpoint: "http://" + addr, HTTPClient: &http.Client{Transport: fictionalBearer{}}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestDesktopMCPStartsWritableAndStopsOnQuit(t *testing.T) {
	db, addr := mcpFixture(t), freeAddress(t)
	s := db.startDesktop(t, addr)
	if state := s.Get(); !state.AutoStart || state.Warning {
		t.Fatalf("startup: %+v", state)
	}
	resp, err := http.Get("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request: %d", resp.StatusCode)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	session := connectTestMCP(t, ctx, addr)
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{"confirm_purpose_change", "confirm_snapshot", "create_recurring_plan", "create_transfer", "delete_cash_flow", "delete_recurring_plan", "explain_change", "get_cash_flow_summary", "get_data_health", "get_history", "get_holdings", "get_index_history", "get_index_quotes", "get_loan", "get_loan_history", "get_net_worth", "get_plan_progress", "get_purpose_progress", "import_cash_flow_csv", "link_plan_holding", "list_accounts", "list_cash_flows", "list_pending", "list_recurring_plans", "list_recurring_runs", "list_transfers", "reconcile_loan_history", "reject_purpose_change", "reject_snapshot", "run_due_recurring_plans", "set_fund_category", "set_fund_index", "set_index_code", "set_loan_history", "set_loan_terms", "set_plan_targets", "set_plan_units", "skip_recurring_month", "submit_cash_flows", "submit_index_history", "submit_index_quotes", "submit_purpose_change", "submit_snapshot", "undo_recurring_run", "undo_snapshot", "undo_transfer", "update_cash_flow", "update_recurring_plan", "upsert_account"}
	if !slices.Equal(names, want) {
		t.Fatalf("desktop tools: %v", names)
	}
	call := func(name string, args map[string]any, out any) {
		t.Helper()
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s failed: %v, %v", name, result, err)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	var account domain.Account
	call("upsert_account", map[string]any{"name": "虚构账户", "type": "cash"}, &account)
	submit := func(date string, cash int) domain.SubmitResult {
		t.Helper()
		var snap domain.SubmitResult
		call("submit_snapshot", map[string]any{"account_id": account.ID, "as_of": date, "source": "mcp", "cash_cents": cash, "items": []any{}}, &snap)
		if snap.Status != domain.StatusPending {
			t.Fatal("submitted snapshot was not pending")
		}
		return snap
	}
	first := submit("2026-01-01", 10000)
	var confirmed domain.Snapshot
	call("confirm_snapshot", map[string]any{"snapshot_id": first.SnapshotID}, &confirmed)
	if confirmed.Status != domain.StatusConfirmed {
		t.Fatal("ordinary confirmation failed")
	}
	// A 10% change must respect this desktop's 5% threshold, even though the CLI default is 20%.
	changed := submit("2026-01-02", 11000)
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "confirm_snapshot", Arguments: map[string]any{"snapshot_id": changed.SnapshotID}})
	if err != nil || !result.IsError {
		t.Fatalf("anomaly confirmation: %v, %v", result, err)
	}
	pending, err := db.svc.Pending(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != changed.SnapshotID {
		t.Fatalf("desktop pending review: %v, %v", pending, err)
	}
	s.ServiceShutdown()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("owned listener still open: %v", err)
	}
	ln.Close()
}

func TestDesktopMCPReusesExternalService(t *testing.T) {
	for _, mode := range []string{"writable", "read-only"} {
		t.Run(mode, func(t *testing.T) {
			db := mcpFixture(t)
			ln, err := httpserver.ListenLoopback("127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := ln.Addr().String()
			externalCtx, stop := context.WithCancel(t.Context())
			ready, done := make(chan struct{}), make(chan error, 1)
			go func() {
				onReady := func() { close(ready) }
				if mode == "read-only" {
					done <- httpserver.ServeReadOnly(externalCtx, ln, db.path, fictionalToken, onReady)
				} else {
					done <- httpserver.ServeWritable(externalCtx, ln, db.path, db.svc, db.st, httpserver.LocalConfig(fictionalToken), onReady)
				}
			}()
			defer func() { stop(); <-done }()
			select {
			case <-ready:
			case <-time.After(3 * time.Second):
				t.Fatal("external service did not start")
			}
			s := db.startDesktop(t, addr)
			if state := s.Get(); state.Warning || !strings.Contains(state.Message, "已有") {
				t.Fatalf("reuse: %+v", state)
			}
			s.ServiceShutdown()
			if !httpserver.IsMioPeer(t.Context(), addr, db.path, fictionalToken) {
				t.Fatal("desktop quit interrupted external MCP")
			}
			session := connectTestMCP(t, t.Context(), addr)
			tools, err := session.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"submit_snapshot", "submit_purpose_change", "confirm_purpose_change", "reject_purpose_change"} {
				canWrite := slices.ContainsFunc(tools.Tools, func(tool *sdk.Tool) bool { return tool.Name == name })
				if canWrite != (mode == "writable") {
					t.Fatalf("reused %s service: %s available=%t", mode, name, canWrite)
				}
			}
			progress, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_purpose_progress", Arguments: map[string]any{"purpose_id": "unclassified"}})
			if err != nil || progress.IsError {
				t.Fatalf("reused %s service: progress %+v, %v", mode, progress, err)
			}
			if httpserver.IsMioPeer(t.Context(), addr, mcpFixture(t).path, fictionalToken) || httpserver.IsMioPeer(t.Context(), addr, db.path, "fictional-other-credential") {
				t.Fatal("incorrect database or credential accepted")
			}
		})
	}
}

func TestDesktopMCPForeignPortShowsWarning(t *testing.T) {
	db := mcpFixture(t)
	contact := make(chan struct{}, 1)
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || strings.Contains(r.URL.String(), fictionalToken) {
			t.Error("credential sent to unrelated listener")
		}
		for _, values := range r.Header {
			if strings.Contains(strings.Join(values, " "), fictionalToken) {
				t.Error("credential leaked in a header")
			}
		}
		contact <- struct{}{}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer foreign.Close()
	u, _ := url.Parse(foreign.URL)
	s := db.startDesktop(t, u.Host)
	if state := s.Get(); !state.Warning || !strings.Contains(state.Message, "端口已占用") {
		t.Fatalf("foreign listener: %+v", state)
	}
	select {
	case <-contact:
	default:
		t.Fatal("port owner was never checked")
	}
}

func TestDesktopMCPAutoStartPreference(t *testing.T) {
	db, addr := mcpFixture(t), freeAddress(t)
	first := db.startDesktop(t, addr)
	if err := first.SetAutoStart(false); err != nil {
		t.Fatal(err)
	}
	if !httpserver.IsMioPeer(t.Context(), addr, db.path, fictionalToken) {
		t.Fatal("changing next-launch preference interrupted current listener")
	}
	first.ServiceShutdown()
	second := db.startDesktop(t, addr)
	if state := second.Get(); state.AutoStart || state.Warning {
		t.Fatalf("disabled startup: %+v", state)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal("disabled startup occupied the port")
	}
	ln.Close()
	if err := second.SetAutoStart(true); err != nil {
		t.Fatal(err)
	}
	second.ServiceShutdown()
	third := db.startDesktop(t, addr)
	if !third.Get().AutoStart || !httpserver.IsMioPeer(t.Context(), addr, db.path, fictionalToken) {
		t.Fatal("re-enabled preference did not survive restart")
	}
}

func TestDesktopMCPMissingToken(t *testing.T) {
	db := mcpFixture(t)
	t.Setenv("MIO_HTTP_TOKEN", "")
	s := db.startDesktop(t, freeAddress(t))
	if state := s.Get(); !state.Warning || !strings.Contains(state.Message, "mcp-http-token") {
		t.Fatalf("missing credential: %+v", state)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(db.path), "mcp-http-token")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("startup should only read credentials")
	}
}

func TestDesktopMCPStartupDoesNotWaitForProbe(t *testing.T) {
	db := mcpFixture(t)
	entered := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done() }))
	defer slow.Close()
	u, _ := url.Parse(slow.URL)
	s := newMCPService(db.path, u.Host, db.svc, db.st)
	began := time.Now()
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if time.Since(began) > time.Second {
		t.Error("startup blocked on network")
	}
	defer s.ServiceShutdown()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("probe did not reach occupied port")
	}
	s.ServiceShutdown()
}

// 防止 MCP 自启时重复执行桌面启动入口的贷款同步。
func TestDesktopMCPDoesNotSyncLoansAgain(t *testing.T) {
	db := mcpFixture(t)
	ctx := t.Context()
	if _, err := db.svc.SyncLoans(ctx, "2026-03-01", ""); err != nil {
		t.Fatal(err)
	}
	// Make a payment due between the desktop's sync and the MCP startup.
	account, err := db.svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构贷款", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{AccountID: account.ID, AnchorDate: "2020-01-01", AnchorPrincipalCents: 120000, AnnualRate: "3.00", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 12})
	if err != nil {
		t.Fatal(err)
	}
	s := db.startDesktop(t, freeAddress(t))
	if state := s.Get(); state.Warning {
		t.Fatalf("MCP startup: %+v", state)
	}
	// 补写数量可检出启动时重复同步，历史查询本身也包含计划推算值。
	sync, err := db.svc.SyncLoans(ctx, "2026-03-01", account.ID)
	if err != nil || sync.Created != 12 {
		t.Fatalf("expected 12 outstanding payments: %v, %v", sync, err)
	}
}

func TestDesktopMCPRejectsOtherBindAddresses(t *testing.T) {
	db := mcpFixture(t)
	for _, addr := range []string{"0.0.0.0:0", "127.0.0.2:0", "[::1]:0"} {
		s := db.startDesktop(t, addr)
		if state := s.Get(); !state.Warning || !strings.Contains(state.Message, "127.0.0.1") {
			t.Fatalf("%s: %+v", addr, state)
		}
	}
}
