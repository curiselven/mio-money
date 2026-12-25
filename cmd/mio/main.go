package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/curiselven/mio-money/internal/billimport"
	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/httpserver"
	mioserver "github.com/curiselven/mio-money/internal/mcp"
	"github.com/curiselven/mio-money/internal/store"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "import" {
		if err := runImport(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "mcp-token" {
		if err := runMCPToken(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := runRestore(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	dbPath := flag.String("db", store.DefaultPath(), "SQLite database path")
	maxChange := flag.Float64("max-change", 20, "reject confirm when an account total moves more than this percentage")
	httpMode := flag.Bool("http", false, "serve MCP over Streamable HTTP instead of stdio")
	readOnly := flag.Bool("read-only", false, "serve only read tools over loopback HTTP")
	addr := flag.String("addr", httpserver.DefaultAddr, "HTTP listen address")
	allow := flag.String("allow", httpserver.DefaultAllow, "comma-separated CIDRs allowed to connect")
	sessionIdle := flag.Duration("session-idle", httpserver.DefaultSessionIdle, "expire idle HTTP MCP sessions after this duration")
	loanSync := flag.Bool("loan-sync", false, "generate loan snapshots for elapsed payment dates, print a JSON summary and exit")
	recurringSync := flag.Bool("recurring-sync", false, "generate due recurring plan snapshots, print a JSON summary and exit")
	importBill := flag.String("import-bill", "", "import a WeChat, Alipay or bank CSV bill, print a JSON summary and exit")
	importMember := flag.String("member", "", "family member name for --import-bill")
	importSource := flag.String("source", "", "bill source for --import-bill: wechat, alipay or bank; omit to auto-detect")
	importDryRun := flag.Bool("dry-run", false, "parse and preview --import-bill without writing")
	flag.Parse()

	if *maxChange < 0 {
		log.Fatal("--max-change must be >= 0")
	}
	if *importBill != "" && *importMember == "" {
		log.Fatal("--import-bill 需要 --member")
	}
	if *readOnly {
		if !*httpMode || *loanSync || *recurringSync || *importBill != "" || *allow != httpserver.DefaultAllow || *sessionIdle != httpserver.DefaultSessionIdle {
			log.Fatal("--read-only requires --http, loopback access and 30m session idle, and cannot run loan sync, recurring sync or import-bill")
		}
		token, err := httpserver.ReadToken(*dbPath)
		if err != nil {
			log.Fatal(err)
		}
		ln, err := httpserver.ListenLoopback(*addr)
		if err != nil {
			log.Fatal(err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := httpserver.ServeReadOnly(ctx, ln, *dbPath, token, func() {
			log.Printf("mio read-only HTTP MCP listening on %s", ln.Addr())
		}); err != nil {
			log.Fatalf("read-only HTTP MCP: %v", err)
		}
		return
	}
	httpCfg := httpserver.Config{
		Token:        os.Getenv("MIO_HTTP_TOKEN"),
		AllowedCIDRs: strings.Split(*allow, ","),
		SessionIdle:  *sessionIdle,
	}
	if *httpMode {
		if err := httpCfg.Validate(); err != nil {
			log.Fatalf("http server: %v", err)
		}
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()

	svc := domain.NewService(st, *maxChange/100)
	if *loanSync {
		result, err := svc.SyncLoans(context.Background(), time.Now().Format("2006-01-02"), "")
		if err != nil {
			log.Fatalf("loan sync: %v", err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			log.Fatalf("loan sync: %v", err)
		}
		return
	}
	if *recurringSync {
		if err := writeRecurringSync(context.Background(), svc, time.Now().Format("2006-01-02"), os.Stdout); err != nil {
			log.Fatalf("recurring sync: %v", err)
		}
		return
	}
	if *importBill != "" {
		if err := writeImportBill(context.Background(), svc, billimport.ImportOptions{
			Path: *importBill, Member: *importMember, Source: *importSource, DryRun: *importDryRun,
		}, os.Stdout); err != nil {
			log.Fatalf("import bill: %v", err)
		}
		return
	}
	if result, err := svc.SyncLoans(context.Background(), time.Now().Format("2006-01-02"), ""); err != nil {
		log.Printf("loan sync: %v", err)
	} else if result.Created > 0 {
		log.Printf("loan sync: wrote %d snapshots", result.Created)
	}
	if *httpMode {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ln, err := net.Listen("tcp", *addr)
		if err != nil {
			log.Fatalf("http server: %v", err)
		}
		if err := httpserver.ServeWritable(ctx, ln, *dbPath, svc, st, httpCfg, func() {
			log.Printf("mio HTTP MCP listening on %s", ln.Addr())
		}); err != nil {
			log.Fatalf("http server: %v", err)
		}
		return
	}
	if err := mioserver.NewServer(svc, st).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("mcp server: %v", err)
	}
}

// writeImportBill imports or previews one bill CSV and writes the JSON summary
// used by --import-bill.
func writeImportBill(ctx context.Context, svc *domain.Service, opts billimport.ImportOptions, out io.Writer) error {
	summary, err := billimport.ImportFile(ctx, svc, opts)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(summary)
}

// writeRecurringSync runs the due check once and writes the JSON summary used
// by --recurring-sync.
func writeRecurringSync(ctx context.Context, svc *domain.Service, today string, out io.Writer) error {
	result, err := svc.SyncRecurringPlans(ctx, today)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
