package mcp_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/content"
	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 防止模块关闭后外部 AI 仍能读内容，或内容配置缺失、开关资产时破坏账户、贷款与资产接口。
func TestContentModuleInLiveSession(t *testing.T) {
	ctx := t.Context()
	db := filepath.Join(t.TempDir(), "fixture.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := domain.NewService(st, 0.2)
	account, err := svc.UpsertAccount(ctx, domain.UpsertAccountInput{Name: "虚构借款账户", Type: domain.AccountLiability})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetLoanTerms(ctx, domain.SetLoanTermsInput{AccountID: account.ID, AnchorDate: "2026-01-01", AnchorPrincipalCents: 50000, AnnualRate: "3.00", Method: domain.LoanEqualInstallment, PaymentDay: 20, RemainingPeriods: 6})
	if err != nil {
		t.Fatal(err)
	}
	loanBefore, err := st.GetLoan(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	accountBefore, err := st.GetAccount(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := store.OpenLiveReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	settings := content.Defaults()
	vault := t.TempDir()
	for name, body := range map[string]string{"inbox.md": "# 灯塔\n纸模型", "topic.md": "# 山谷\n关键词灯塔"} {
		if err := os.WriteFile(filepath.Join(vault, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	settings.Mappings = []content.Mapping{{Path: "inbox.md", Status: "inbox"}, {Path: "topic.md", Status: "topics"}}
	save := func() {
		t.Helper()
		if err := st.SaveModuleSettings(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}

	for _, mode := range []string{"writable", "read-only"} {
		t.Run(mode, func(t *testing.T) {
			server := mioserver.NewReadOnlyServer(domain.NewService(reader, 0), reader, nil, true, true, true, true, true, true)
			if mode == "writable" {
				server = mioserver.NewServer(svc, st)
			}
			a, b := sdk.NewInMemoryTransports()
			if _, err := server.Connect(ctx, a, nil); err != nil {
				t.Fatal(err)
			}
			session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			toolNames := func() ([]string, []string) {
				t.Helper()
				list, err := session.ListTools(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				var assets, articles []string
				for _, tool := range list.Tools {
					if strings.HasPrefix(tool.Name, "content_") {
						articles = append(articles, tool.Name)
					} else {
						assets = append(assets, tool.Name)
					}
				}
				slices.Sort(articles)
				return assets, articles
			}
			denied := func(name string, args map[string]any) {
				t.Helper()
				r, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
				if err == nil && !r.IsError {
					t.Fatalf("unexpected success: %s %+v", name, r)
				}
			}
			assetTools, off := toolNames()
			if !slices.Contains(assetTools, "list_accounts") || len(off) != 0 {
				t.Fatalf("initial %v %v", assetTools, off)
			}
			settings.Content = true
			settings.Assets = false
			for _, bad := range []string{"", filepath.Join(vault, "missing")} {
				settings.Root = bad
				save()
				denied("content_list", nil)
				var accounts mioserver.ListAccountsOutput
				call(t, session, "list_accounts", nil, &accounts)
				if len(accounts.Accounts) != 1 || accounts.Accounts[0].ID != account.ID {
					t.Fatalf("accounts: %+v", accounts)
				}
			}
			settings.Root = vault
			save()
			assets, on := toolNames()
			// 防止 AI 给自己的提议点确认，或通过只读服务提交提议。
			want := []string{"content_inbox", "content_list", "content_pending", "content_read", "content_search"}
			if mode == "writable" {
				want = append(want, "content_propose_create", "content_propose_update")
				slices.Sort(want)
			}
			if !slices.Equal(assets, assetTools) || !slices.Equal(on, want) {
				t.Fatalf("enabled %v %v", assets, on)
			}
			var rows struct {
				Entries []content.Entry `json:"entries"`
			}
			call(t, session, "content_list", nil, &rows)
			if len(rows.Entries) != 2 {
				t.Fatalf("list: %+v", rows)
			}
			for _, name := range []string{"content_search", "content_inbox"} {
				var args map[string]any
				if name == "content_search" {
					args = map[string]any{"title": "灯塔"}
				}
				call(t, session, name, args, &rows)
				if len(rows.Entries) != 1 || rows.Entries[0].Path != "inbox.md" {
					t.Fatalf("%s: %+v", name, rows)
				}
			}
			var doc map[string]any
			call(t, session, "content_read", map[string]any{"path": "inbox.md"}, &doc)
			if doc["body"] != "# 灯塔\n纸模型" || len(doc) != 5 {
				t.Fatalf("article fields: %+v", doc)
			}
			settings.Content = false
			if err := st.SaveModuleSettings(ctx, settings); err == nil {
				t.Fatal("both modules disabled")
			}
			settings.Assets = true
			save()
			assets, off = toolNames()
			if !slices.Equal(assets, assetTools) || len(off) != 0 {
				t.Fatalf("disabled %v %v", assets, off)
			}
			for _, name := range on {
				args := map[string]any{}
				if name == "content_read" {
					args["path"] = "inbox.md"
				}
				if name == "content_search" {
					args["title"] = "灯塔"
				}
				denied(name, args)
			}
			settings.Content = true
			save()
			call(t, session, "content_list", nil, &rows)
			if len(rows.Entries) != 2 {
				t.Fatalf("re-enabled list: %+v", rows)
			}
			settings.Content = false
			save()
			t.Logf("content tools on=%v off=%v, asset tools=%d", on, off, len(assets))
		})
	}
	loanAfter, err := reader.GetLoan(ctx, account.ID)
	if err != nil || !reflect.DeepEqual(loanBefore, loanAfter) {
		t.Fatalf("loan changed: %+v %v", loanAfter, err)
	}
	accountAfter, err := reader.GetAccount(ctx, account.ID)
	if err != nil || !reflect.DeepEqual(accountBefore, accountAfter) {
		t.Fatalf("account changed: %+v %v", accountAfter, err)
	}
}
