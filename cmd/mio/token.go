package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/curiselven/mio-money/internal/httpserver"
	"github.com/curiselven/mio-money/internal/store"
)

const mcpTokenUsage = `用法：
  mio mcp-token [--db <path>]

在数据库同目录生成 mcp-http-token（0600），供桌面自启和 HTTP MCP 共用。
已有文件保持原样，重复运行不会覆盖。`

func runMCPToken(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("mcp-token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dbPath := fs.String("db", store.DefaultPath(), "SQLite database path")
	fs.Usage = func() { fmt.Fprintln(stdout, mcpTokenUsage) }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return fmt.Errorf("%w\n\n%s", err, mcpTokenUsage)
	}
	created, err := httpserver.EnsureToken(*dbPath)
	if err != nil {
		return err
	}
	if created {
		fmt.Fprintf(stdout, "已生成 %s（0600）\n", httpserver.TokenPath(*dbPath))
	} else {
		fmt.Fprintf(stdout, "已存在 %s，保持不变\n", httpserver.TokenPath(*dbPath))
	}
	return nil
}
