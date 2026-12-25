package billimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/curiselven/mio-money/internal/domain"
)

const maxSampleRows = 5

// ImportOptions are the inputs shared by the MCP tool and the CLI flag.
type ImportOptions struct {
	Path   string
	Member string
	Source string
	DryRun bool
}

// ImportSample is one of the first importable rows returned for a quick look.
type ImportSample struct {
	OccurredOn  string `json:"occurred_on"`
	Direction   string `json:"direction"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note,omitempty"`
	ExternalID  string `json:"external_id,omitempty"`
}

// ImportSummary reports what parsing and importing one bill file produced.
type ImportSummary struct {
	Source           string         `json:"source"`
	SourceLabel      string         `json:"source_label"`
	Path             string         `json:"path"`
	Member           string         `json:"member"`
	DryRun           bool           `json:"dry_run"`
	HeaderLine       int            `json:"header_line"`
	RowsTotal        int            `json:"rows_total"`
	Imported         int            `json:"imported"`
	WouldImport      *int           `json:"would_import,omitempty"`
	SkippedDuplicate int            `json:"skipped_duplicate"`
	SkippedExcluded  int            `json:"skipped_excluded"`
	SkippedInvalid   int            `json:"skipped_invalid"`
	InvalidExamples  []InvalidRow   `json:"invalid_examples,omitempty"`
	Months           []string       `json:"months"`
	Sample           []ImportSample `json:"sample,omitempty"`
}

func normalizeImportSource(value string) (string, error) {
	source := strings.TrimSpace(value)
	if source == "" || source == "auto" {
		return "", nil
	}
	switch Source(source) {
	case SourceWeChat, SourceAlipay, SourceBank:
		return source, nil
	}
	return "", fmt.Errorf("不支持的账单来源：%s", source)
}

func parsedMonths(rows []Row) []string {
	seen := map[string]bool{}
	months := []string{}
	for _, row := range rows {
		if !seen[row.Month] {
			seen[row.Month] = true
			months = append(months, row.Month)
		}
	}
	sort.Strings(months)
	return months
}

func sampleFromCashFlow(row domain.CashFlow) ImportSample {
	return ImportSample{
		OccurredOn:  row.OccurredOn,
		Direction:   string(row.Direction),
		Category:    row.Category,
		AmountCents: row.AmountCents,
		Note:        row.Note,
		ExternalID:  row.ExternalID,
	}
}

func samplesFromCashFlows(rows []domain.CashFlow) []ImportSample {
	samples := []ImportSample{}
	for _, row := range rows {
		if len(samples) == maxSampleRows {
			break
		}
		samples = append(samples, sampleFromCashFlow(row))
	}
	if len(samples) == 0 {
		return nil
	}
	return samples
}

// ImportFile reads one local CSV bill, normalizes its rows with the desktop
// rules and either previews them (DryRun) or writes them through
// domain.ImportCashFlows in batches of 500. Only cash_flows is written.
func ImportFile(ctx context.Context, svc *domain.Service, opts ImportOptions) (*ImportSummary, error) {
	path := strings.TrimSpace(opts.Path)
	if path == "" {
		return nil, errors.New("path 不能为空")
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("path 须为本机 CSV 文件的绝对路径：%s", path)
	}
	path = filepath.Clean(path)
	source, err := normalizeImportSource(opts.Source)
	if err != nil {
		return nil, err
	}
	member, err := svc.ResolveCashFlowMember(ctx, opts.Member)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("账单文件不存在：%s", path)
		}
		return nil, fmt.Errorf("读取账单文件失败：%s：%v", path, err)
	}
	parsed, err := ParseBytes(data, source)
	if err != nil {
		return nil, err
	}
	inputs := make([]domain.CashFlowInput, len(parsed.Rows))
	for i, row := range parsed.Rows {
		inputs[i] = domain.CashFlowInput{
			Month: row.Month, OccurredOn: row.OccurredOn, Member: member,
			Direction: row.Direction, Category: row.Category, AmountCents: row.AmountCents,
			Note: row.Note, ExternalID: row.ExternalID,
		}
	}
	summary := &ImportSummary{
		Source:          string(parsed.Source),
		SourceLabel:     parsed.SourceLabel,
		Path:            path,
		Member:          member,
		DryRun:          opts.DryRun,
		HeaderLine:      parsed.HeaderLine,
		RowsTotal:       parsed.Total,
		SkippedExcluded: parsed.SkippedNotIncluded,
		SkippedInvalid:  len(parsed.Invalid),
		Months:          parsedMonths(parsed.Rows),
	}
	if len(parsed.Invalid) > 0 {
		examples := parsed.Invalid
		if len(examples) > maxSampleRows {
			examples = examples[:maxSampleRows]
		}
		summary.InvalidExamples = examples
	}
	if opts.DryRun {
		preview, err := svc.PreviewCashFlowImport(ctx, domain.SubmitCashFlowsInput{
			Source: parsed.SourceLabel, Items: inputs,
		})
		if err != nil {
			return nil, fmt.Errorf("预览导入失败：%w", err)
		}
		would := len(preview.Imported)
		summary.WouldImport = &would
		summary.SkippedDuplicate = preview.Duplicates
		summary.Sample = samplesFromCashFlows(preview.Imported)
		return summary, nil
	}
	sampleRows := []domain.CashFlow{}
	for start := 0; start < len(inputs); start += domain.MaxCashFlowBatch {
		end := start + domain.MaxCashFlowBatch
		if end > len(inputs) {
			end = len(inputs)
		}
		result, err := svc.ImportCashFlows(ctx, domain.SubmitCashFlowsInput{
			Source: parsed.SourceLabel, Items: inputs[start:end],
		})
		if err != nil {
			return nil, fmt.Errorf("导入账单失败：%w", err)
		}
		summary.Imported += len(result.Imported)
		summary.SkippedDuplicate += result.Duplicates
		for _, row := range result.Imported {
			if len(sampleRows) == maxSampleRows {
				break
			}
			sampleRows = append(sampleRows, row)
		}
	}
	summary.Sample = samplesFromCashFlows(sampleRows)
	return summary, nil
}
