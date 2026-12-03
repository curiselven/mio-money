package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/curiselven/mio-money/internal/content"
	"github.com/curiselven/mio-money/internal/domain"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 防止 AI 绕过桌面确认写文件、内容提议泄进资产队列，或模块关闭时仍可写入。
func TestDesktopContentApproval(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := ContentService{st}
	s := content.Defaults()
	s.Root = t.TempDir()
	s.Content = true
	dir := "折纸"
	name := dir + "/boat.md"
	s.Mappings = []content.Mapping{{Path: dir, Status: "drafts"}}
	if err := os.Mkdir(filepath.Join(s.Root, dir), 0700); err != nil {
		t.Fatal(err)
	}
	put := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.Root, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(name, "# 纸舟\n启航")
	if err := app.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	tree := func() map[string]string {
		t.Helper()
		rows := map[string]string{}
		err := fs.WalkDir(os.DirFS(s.Root), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			var data []byte
			if !d.IsDir() {
				data, err = os.ReadFile(filepath.Join(s.Root, path))
				if err != nil {
					return err
				}
			}
			rows[path] = fmt.Sprintf("%s %s %x", info.Mode(), info.ModTime(), sha256.Sum256(data))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	transA, transB := sdk.NewInMemoryTransports()
	if _, err := mioserver.NewServer(domain.NewService(st, 0), st).Connect(ctx, transA, nil); err != nil {
		t.Fatal(err)
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, transB, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(tool string, args map[string]any, out any) {
		t.Helper()
		r, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if r.IsError {
			t.Fatalf("%s: %v", tool, r.Content)
		}
		data, err := json.Marshal(r.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	deny := func(tool string, args map[string]any) {
		t.Helper()
		r, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: args})
		if err == nil && !r.IsError {
			t.Fatalf("allowed %s", tool)
		}
	}
	edit, err := app.OpenEdit(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Save(name, "# 纸舟\n试航", edit.Revision); err != nil {
		t.Fatal(err)
	}
	if err := app.Save(name, "旧版本", edit.Revision); err != content.ErrConflict {
		t.Fatal(err)
	}
	createArgs := map[string]any{"status": "drafts", "title": "折纸风车", "body": "展开纸翼", "dir": dir}
	updateArgs := map[string]any{"path": name, "body": "# 纸舟\n顺流", "reason": "补充航向"}
	var update, create store.ContentPreview
	before := tree()
	call("content_propose_update", updateArgs, &update)
	call("content_propose_create", createArgs, &create)
	if !maps.Equal(before, tree()) || update.Status != "pending" || update.Before != "# 纸舟\n试航" || update.After != updateArgs["body"] || create.Before != "" || create.After != "# 折纸风车\n\n展开纸翼" {
		t.Fatalf("proposal wrote or bad preview: %+v %+v", update, create)
	}
	var rows struct {
		Changes []store.ContentChange `json:"changes"`
	}
	call("content_pending", nil, &rows)
	if len(rows.Changes) != 2 || rows.Changes[0] != update.ContentChange {
		t.Fatal(rows)
	}
	var assets map[string]json.RawMessage
	call("list_pending", nil, &assets)
	if len(assets) != 2 || assets["snapshots"] == nil || assets["purpose_changes"] == nil {
		t.Fatal(assets)
	}
	for _, key := range []string{"snapshots", "purpose_changes"} {
		var items []json.RawMessage
		if err := json.Unmarshal(assets[key], &items); err != nil || len(items) != 0 {
			t.Fatalf("asset %s: %s", key, assets[key])
		}
	}
	s.Content = false
	if err := app.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	deny("content_pending", nil)
	deny("content_propose_update", updateArgs)
	deny("content_propose_create", createArgs)
	_, createErr := app.Create(content.CreateInput{Status: "drafts", Title: "折纸"})
	_, listErr := app.Pending()
	_, moveErr := app.Move(name, "topics", "选题/boat.md", edit.Revision)
	for _, err := range []error{moveErr, app.Save(name, "覆盖", edit.Revision), createErr, app.Confirm(update.ID), app.Reject(update.ID, ""), listErr} {
		if err == nil || !strings.Contains(err.Error(), "内容模块已关闭") {
			t.Fatal(err)
		}
	}
	if !maps.Equal(before, tree()) {
		t.Fatal("module off wrote files")
	}
	s.Content = true
	if err := app.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	pending, err := app.Pending()
	if err != nil || len(pending) != 2 {
		t.Fatal(pending, err)
	}
	diff, err := app.Diff(update.ID)
	if err != nil || diff.Before != update.Before || diff.After != update.After {
		t.Fatal(diff, err)
	}
	if err := app.Confirm(update.ID); err != nil {
		t.Fatal(err)
	}
	doc, err := app.Read(name)
	if err != nil || doc.Body != update.After {
		t.Fatal(doc, err)
	}
	put(create.Path, "已有人写入")
	if err := app.Confirm(create.ID); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatal(err)
	}
	if got, err := app.Read(create.Path); err != nil || got.Body != "已有人写入" {
		t.Fatal(got, err)
	}
	if err := app.Reject(create.ID, "保留已有文章"); err != nil {
		t.Fatal(err)
	}
	createArgs["title"] = "纸桥"
	call("content_propose_create", createArgs, &create)
	if err := app.Confirm(create.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := app.Read(create.Path); err != nil || got.Body != create.After {
		t.Fatal(got, err)
	}
	t.Logf("桌面保存=试航，旧版本保存=%s；提议 %s %s -> %s；确认后正文=%q", content.ErrConflict, update.Kind, update.Path, update.Status, doc.Body)
}
