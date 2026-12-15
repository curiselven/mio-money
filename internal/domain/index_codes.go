package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxIndexCodeRunes = 32

// IndexCode is the short display code of one index, e.g. 沪深300 → 000300.
// It is global by index name and has no foreign key, like IndexQuote and
// IndexDaily. No row means the desktop page shows no code for that index.
type IndexCode struct {
	IndexName string `json:"index_name"`
	Code      string `json:"code"`
}

// validateIndexCode trims the code; an empty value clears the mapping.
func validateIndexCode(value string) (string, error) {
	code := strings.TrimSpace(value)
	if code == "" {
		return "", nil
	}
	if utf8.RuneCountInString(code) > maxIndexCodeRunes {
		return "", fmt.Errorf("指数代码最多 %d 个字", maxIndexCodeRunes)
	}
	for _, r := range code {
		if r == '\x00' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", errors.New("指数代码不能包含空白或无效字符")
		}
	}
	return code, nil
}

// SetIndexCode assigns or clears the display code of one index name. An empty
// code deletes the mapping so the index shows no code.
func (s *Service) SetIndexCode(ctx context.Context, indexName, code string) (*IndexCode, error) {
	name, err := validateIndexName(indexName)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, errors.New("指数名称不能为空")
	}
	clean, err := validateIndexCode(code)
	if err != nil {
		return nil, err
	}
	if clean == "" {
		if _, err := s.repo.DeleteIndexCode(ctx, name); err != nil {
			return nil, err
		}
		return &IndexCode{IndexName: name, Code: ""}, nil
	}
	if err := s.repo.UpsertIndexCode(ctx, &IndexCode{IndexName: name, Code: clean}); err != nil {
		return nil, err
	}
	saved, err := s.repo.GetIndexCode(ctx, name)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		saved = &IndexCode{IndexName: name, Code: clean}
	}
	return saved, nil
}
