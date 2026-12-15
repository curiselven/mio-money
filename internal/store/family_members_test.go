package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

func openFamilyStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "family.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestFamilyMembersSeedCRUDAndOrder(t *testing.T) {
	ctx := context.Background()
	st := openFamilyStore(t)
	members, err := st.ListFamilyMembers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0].Name != "我" || members[0].Position != 0 {
		t.Fatalf("seeded members = %+v", members)
	}
	if _, err := st.AddFamilyMember(ctx, "  示例成员A  "); err != nil {
		t.Fatal(err)
	}
	second, err := st.AddFamilyMember(ctx, "示例成员B")
	if err != nil {
		t.Fatal(err)
	}
	if second.Position != 2 {
		t.Fatalf("second position = %d", second.Position)
	}
	if _, err := st.AddFamilyMember(ctx, "示例成员a"); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("duplicate name accepted: %v", err)
	}
	for _, bad := range []string{"   ", strings.Repeat("长", 31), domain.UnownedScope} {
		if _, err := st.AddFamilyMember(ctx, bad); err == nil {
			t.Fatalf("bad member name %q accepted", bad)
		}
	}
	members, err = st.ListFamilyMembers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(members))
	for i, member := range members {
		names[i] = member.Name
	}
	if strings.Join(names, ",") != "我,示例成员A,示例成员B" {
		t.Fatalf("members = %+v", names)
	}

	renamed, err := st.RenameFamilyMember(ctx, second.ID, " 示例成员C ")
	if err != nil || renamed.Name != "示例成员C" || renamed.Position != second.Position {
		t.Fatalf("renamed = %+v, err = %v", renamed, err)
	}
	if _, err := st.RenameFamilyMember(ctx, second.ID, "示例成员A"); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("duplicate rename accepted: %v", err)
	}
	if err := st.DeleteFamilyMember(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteFamilyMember(ctx, second.ID); err == nil || !strings.Contains(err.Error(), "成员不存在") {
		t.Fatalf("delete missing member = %v", err)
	}
}

func TestFamilyMemberRenameCascadesToAccountsAndDeleteGuards(t *testing.T) {
	ctx := context.Background()
	st := openFamilyStore(t)
	member, err := st.AddFamilyMember(ctx, "示例成员A")
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.AddFamilyMember(ctx, "示例成员B")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	top := &domain.Account{
		ID: "acc_top", Name: "示例账户", Type: domain.AccountFund, Currency: "CNY",
		Owner: member.Name, CreatedAt: now, UpdatedAt: now,
	}
	child := &domain.Account{
		ID: "acc_child", Name: "示例组合", ParentID: top.ID, Type: domain.AccountFund, Currency: "CNY",
		Owner: member.Name, CreatedAt: now, UpdatedAt: now,
	}
	otherAccount := &domain.Account{
		ID: "acc_other", Name: "示例其他账户", Type: domain.AccountCash, Currency: "CNY",
		Owner: other.Name, CreatedAt: now, UpdatedAt: now,
	}
	for _, account := range []*domain.Account{top, child, otherAccount} {
		if err := st.UpsertAccount(ctx, account); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.RenameFamilyMember(ctx, member.ID, "示例成员C"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"acc_top": "示例成员C", "acc_child": "示例成员C", "acc_other": "示例成员B"} {
		account, err := st.GetAccount(ctx, id)
		if err != nil || account.Owner != want {
			t.Fatalf("%s owner = %+v, err = %v", id, account, err)
		}
	}
	if err := st.DeleteFamilyMember(ctx, member.ID); err == nil || !strings.Contains(err.Error(), "账户") {
		t.Fatalf("delete member with accounts = %v", err)
	}

	// Archived accounts still block deletion.
	archivedMember, err := st.AddFamilyMember(ctx, "示例成员D")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(ctx, &domain.Account{
		ID: "acc_archived", Name: "示例归档账户", Type: domain.AccountCash, Currency: "CNY",
		Owner: archivedMember.Name, Archived: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteFamilyMember(ctx, archivedMember.ID); err == nil || !strings.Contains(err.Error(), "账户") {
		t.Fatalf("delete member with archived account = %v", err)
	}
}

func TestUpsertAccountRegistersMissingOwnerAsMember(t *testing.T) {
	ctx := context.Background()
	st := openFamilyStore(t)
	now := time.Now().UTC()
	for _, account := range []*domain.Account{
		{ID: "acc_1", Name: "示例账户一", Type: domain.AccountFund, Currency: "CNY", Owner: " 示例成员X ", CreatedAt: now, UpdatedAt: now},
		{ID: "acc_2", Name: "示例账户二", Type: domain.AccountFund, Currency: "CNY", Owner: "示例成员x", CreatedAt: now, UpdatedAt: now},
	} {
		if err := st.UpsertAccount(ctx, account); err != nil {
			t.Fatal(err)
		}
	}
	members, err := st.ListFamilyMembers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(members))
	for i, member := range members {
		names[i] = member.Name
	}
	if strings.Join(names, ",") != "我,示例成员X" {
		t.Fatalf("members = %+v", names)
	}
}
