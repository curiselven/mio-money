package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/content"
)

// 防止灌满数据库、基于旧内容覆盖新内容，以及审核结束后继续保留提议全文。
func TestContentChangeLimitsExpiryAndRetention(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "fixture.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := content.Defaults()
	s.Root = t.TempDir()
	s.Content = true
	s.Mappings = []content.Mapping{{Path: "paper.md", Status: "published"}}
	if err := st.SaveModuleSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(s.Root, "paper.md")
	if err := os.WriteFile(disk, []byte("第一折"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ProposeContentUpdate(ctx, "paper.md", strings.Repeat("x", content.MaxBody+1), ""); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatal(err)
	}
	const count = 50
	var ids []string
	for range count - 1 {
		p, err := st.ProposeContentUpdate(ctx, "paper.md", "第二折", "补全折法")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	// 防止两个连接同时占用最后一个名额。
	peer, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	type submission struct {
		change ContentPreview
		err    error
	}
	results := make(chan submission, 2)
	for _, writer := range []*Store{st, peer} {
		go func() {
			p, e := writer.ProposeContentUpdate(ctx, "paper.md", "末折", "")
			results <- submission{p, e}
		}()
	}
	for range 2 {
		r := <-results
		if r.err == nil {
			ids = append(ids, r.change.ID)
		} else if !strings.Contains(r.err.Error(), "50") {
			t.Fatal(r.err)
		}
	}
	if len(ids) != count {
		t.Fatalf("accepted %d", len(ids))
	}
	if _, err := st.ProposeContentUpdate(ctx, "paper.md", "", ""); err == nil || !strings.Contains(err.Error(), "50") {
		t.Fatal(err)
	}
	if err := st.ConfirmContent(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ProposeContentUpdate(ctx, "paper.md", "补一折", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(disk, []byte("外部修订"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmContent(ctx, ids[1]); err == nil || err.Error() != ExpiredMessage {
		t.Fatal(err)
	}
	if err := st.ConfirmContent(ctx, ids[1]); err == nil {
		t.Fatal("expired was confirmed")
	}
	data, err := os.ReadFile(disk)
	if err != nil || string(data) != "外部修订" {
		t.Fatal(string(data), err)
	}
	check := func(id, status string) {
		t.Helper()
		var before, after sql.NullString
		var state string
		err := st.db.QueryRow("SELECT status,before_body,after_body FROM content_changes WHERE id=?", id).Scan(&state, &before, &after)
		if err != nil || state != status || before.Valid || after.Valid {
			t.Fatal(state, before, after, err)
		}
		if _, err := st.ContentDiff(ctx, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
	}
	check(ids[0], "confirmed")
	check(ids[1], "expired")
	// 防止满额时已过期的提议仍占名额，或从可拒绝的列表里消失。
	if _, err := st.ProposeContentUpdate(ctx, "paper.md", "重新折纸", ""); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ContentPending(ctx)
	if err != nil || len(rows) != count+1 || !slices.ContainsFunc(rows, func(row ContentChange) bool {
		return row.ID == ids[1] && row.Status == "expired"
	}) {
		t.Fatalf("pending list with expired proposal: %d rows, %v", len(rows), err)
	}
	if err := st.RejectContent(ctx, ids[1], "丢弃旧稿"); err != nil {
		t.Fatal(err)
	}
	check(ids[1], "rejected")
	if err := st.RejectContent(ctx, ids[2], ""); err != nil {
		t.Fatal(err)
	}
	check(ids[2], "rejected")
}
