package mcp

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/curiselven/mio-money/internal/content"
	"github.com/curiselven/mio-money/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type contentList struct {
	Entries []content.Entry `json:"entries"`
}

func bindContentTools(server *sdk.Server, st *store.Store, writable bool) {
	// A separate CLI can own the listener. Reconcile discovery against its live read connection.
	var mu sync.Mutex
	registered := false
	refresh := func(ctx context.Context) {
		mu.Lock()
		defer mu.Unlock()
		s, err := st.ModuleSettings(ctx)
		enabled := err == nil && s.Content
		if registered == enabled {
			return
		}
		if enabled {
			addContentTools(server, content.Library{Settings: st})
			addProposalTools(server, st, writable)
		} else {
			server.RemoveTools("content_list", "content_search", "content_inbox", "content_read", "content_pending", "content_propose_create", "content_propose_update")
		}
		registered = enabled
	}
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			call, ok := req.(*sdk.CallToolRequest)
			if method == "tools/list" || (ok && call.Params != nil && strings.HasPrefix(call.Params.Name, "content_")) {
				refresh(ctx)
			}
			return next(ctx, method, req)
		}
	})
}

func addContentTools(server *sdk.Server, library content.Library) {
	tool := func(name, description string) *sdk.Tool {
		return &sdk.Tool{Name: name, Description: description, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}}
	}
	sdk.AddTool(server, tool("content_list", "列出映射目录中的文章清单。"), func(ctx context.Context, _ *sdk.CallToolRequest, _ EmptyInput) (*sdk.CallToolResult, contentList, error) {
		rows, err := library.List(ctx)
		return nil, contentList{rows}, err
	})
	type searchInput struct {
		Title string `json:"title"`
	}
	sdk.AddTool(server, tool("content_search", "按标题包含的文字搜索文章。"), func(ctx context.Context, _ *sdk.CallToolRequest, in searchInput) (*sdk.CallToolResult, contentList, error) {
		rows, err := library.List(ctx)
		query := strings.ToLower(strings.TrimSpace(in.Title))
		rows = slices.DeleteFunc(rows, func(e content.Entry) bool { return !strings.Contains(strings.ToLower(e.Title), query) })
		return nil, contentList{rows}, err
	})
	sdk.AddTool(server, tool("content_inbox", "列出收集箱中的文章。"), func(ctx context.Context, _ *sdk.CallToolRequest, _ EmptyInput) (*sdk.CallToolResult, contentList, error) {
		rows, err := library.List(ctx)
		rows = slices.DeleteFunc(rows, func(e content.Entry) bool { return e.Status != "inbox" })
		return nil, contentList{rows}, err
	})
	type readInput struct {
		Path string `json:"path"`
	}
	sdk.AddTool(server, tool("content_read", "通过清单中的相对路径读取 Markdown 正文。"), func(ctx context.Context, _ *sdk.CallToolRequest, in readInput) (*sdk.CallToolResult, content.Document, error) {
		doc, err := library.Read(ctx, in.Path)
		return nil, doc, err
	})
}

func addProposalTools(server *sdk.Server, st *store.Store, writable bool) {
	type pending struct {
		Changes []store.ContentChange `json:"changes"`
	}
	sdk.AddTool(server, &sdk.Tool{Name: "content_pending", Description: "仅列出待处理的内容提议", Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, _ *sdk.CallToolRequest, _ EmptyInput) (*sdk.CallToolResult, pending, error) {
		rows, err := st.ContentPending(ctx)
		return nil, pending{rows}, err
	})
	if !writable {
		return
	}
	type create struct {
		content.CreateInput
		Reason string `json:"reason,omitempty"`
	}
	sdk.AddTool(server, &sdk.Tool{Name: "content_propose_create", Description: "提议在 inbox、topics 或 drafts 的映射目录新建 Markdown，用户在桌面确认后写入"}, func(ctx context.Context, _ *sdk.CallToolRequest, in create) (*sdk.CallToolResult, store.ContentPreview, error) {
		change, err := st.ProposeContentCreate(ctx, in.CreateInput, in.Reason)
		return nil, change, err
	})
	type update struct {
		Path   string `json:"path"`
		Body   string `json:"body"`
		Reason string `json:"reason,omitempty"`
	}
	sdk.AddTool(server, &sdk.Tool{Name: "content_propose_update", Description: "提议用完整 Markdown 正文修改清单中的文章，请在桌面核对前后对比"}, func(ctx context.Context, _ *sdk.CallToolRequest, in update) (*sdk.CallToolResult, store.ContentPreview, error) {
		change, err := st.ProposeContentUpdate(ctx, in.Path, in.Body, in.Reason)
		return nil, change, err
	})
}
