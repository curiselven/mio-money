package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const UnclassifiedID = "unclassified"
const inheritPurposeID = "inherit"

type Purpose struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	TargetCents *int64 `json:"target_cents,omitempty"`
}

type PurposeProgress struct {
	Purpose
	TotalCents       int64            `json:"total_cents"` // CNY
	OtherTotalsCents map[string]int64 `json:"other_totals_cents,omitempty"`
	Percent          *float64         `json:"percent,omitempty"`
}

func (s *Service) PurposeProgress(ctx context.Context, purposeID string) ([]PurposeProgress, error) {
	rows, err := s.repo.PurposeBalances(ctx, purposeID)
	if err != nil {
		return nil, err
	}
	if purposeID != "" && len(rows) == 0 {
		return nil, errors.New("用途不存在")
	}
	for i, row := range rows {
		if row.TargetCents != nil {
			percent := float64(row.TotalCents) * 100 / float64(*row.TargetCents)
			rows[i].Percent = &percent
		}
	}
	return rows, nil
}

type PurposeChangeInput struct {
	Action      string `json:"action" jsonschema:"create, update, delete or assign"`
	PurposeID   string `json:"purpose_id,omitempty" jsonschema:"required except for create; use unclassified for no category, or inherit for a portfolio to follow its parent"`
	AccountID   string `json:"account_id,omitempty" jsonschema:"required for assign only"`
	Name        string `json:"name,omitempty" jsonschema:"full purpose name for create or update"`
	TargetCents *int64 `json:"target_cents,omitempty" jsonschema:"full new CNY goal in positive integer cents for create or update; omit to leave no goal"`
}

type PurposeChange struct {
	WasInherited bool           `json:"was_inherited,omitempty"`
	Inherit      bool           `json:"inherit,omitempty"`
	ID           string         `json:"id"`
	Action       string         `json:"action"`
	AccountID    string         `json:"account_id,omitempty"`
	AccountName  string         `json:"account_name,omitempty"`
	Before       *Purpose       `json:"before,omitempty"`
	After        *Purpose       `json:"after,omitempty"`
	Status       SnapshotStatus `json:"status"`
	Message      string         `json:"message,omitempty"`
}

func (s *Service) SubmitPurposeChange(ctx context.Context, in PurposeChangeInput) (*PurposeChange, error) {
	purposes, err := s.repo.ListPurposes(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*Purpose, len(purposes))
	for i := range purposes {
		byID[purposes[i].ID] = &purposes[i]
	}

	current := byID[in.PurposeID]
	inherit := in.Action == "assign" && in.PurposeID == inheritPurposeID
	if in.Action != "create" && !inherit && current == nil {
		return nil, errors.New("请选择已有用途")
	}
	if in.Action != "assign" && in.AccountID != "" {
		return nil, errors.New("只有分配用途时能指定账户")
	}
	if in.Action != "create" && in.Action != "update" && (in.Name != "" || in.TargetCents != nil) {
		return nil, errors.New("只有新建或编辑用途时能设置名称和目标")
	}

	c := &PurposeChange{ID: newID("chg"), Action: in.Action, Before: current, Status: StatusPending}
	switch in.Action {
	case "create", "update":
		name := strings.TrimSpace(in.Name)
		if name == "" || strings.ContainsRune(name, '\x00') {
			return nil, errors.New("请输入有效的用途名称")
		}
		if in.TargetCents != nil && *in.TargetCents <= 0 {
			return nil, errors.New("目标金额须大于零，也可留空")
		}
		if in.PurposeID == UnclassifiedID && name != current.Name {
			return nil, errors.New("未分类不能改名")
		}
		id := in.PurposeID
		if in.Action == "create" {
			if id != "" {
				return nil, errors.New("新建用途时不能指定用途 ID")
			}
			id = newID("pur")
		}
		for _, p := range purposes {
			if p.ID != id && strings.EqualFold(p.Name, name) {
				return nil, errors.New("用途名称已存在")
			}
		}
		c.After = &Purpose{ID: id, Name: name, TargetCents: in.TargetCents}
	case "delete":
		if in.PurposeID == UnclassifiedID {
			return nil, errors.New("未分类不能删除")
		}
	case "assign":
		account, err := s.writableAccount(ctx, in.AccountID, "分配用途")
		if err != nil {
			return nil, err
		}
		c.AccountID, c.AccountName = account.ID, account.Name
		c.WasInherited, c.Inherit = account.InheritsPurpose, inherit
		if inherit && account.ParentID == "" {
			return nil, errors.New("只有组合可以跟随上级账户用途")
		}
		if account.ParentID != "" {
			parent, err := s.repo.GetAccount(ctx, account.ParentID)
			if err != nil {
				return nil, err
			}
			c.AccountName = parent.Name + " / " + account.Name
			if inherit {
				current = byID[parent.PurposeID]
			}
		}
		c.Before, c.After = byID[account.PurposeID], current
		if c.Before == nil || c.After == nil {
			return nil, errors.New("账户用途已变化，请刷新后重试")
		}
	default:
		return nil, fmt.Errorf("未知用途操作 %q", in.Action)
	}
	prefs, err := s.repo.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	message := "用途变更已提交，待确认"
	if !prefs.ConfirmLargeChanges {
		c.Status = StatusConfirmed
		message = "用途变更已直接生效"
	}
	if err := s.repo.InsertPurposeChange(ctx, c); err != nil {
		return nil, err
	}
	c.Message = message
	return c, nil
}

func (s *Service) PendingPurposeChanges(ctx context.Context) ([]PurposeChange, error) {
	return s.repo.PendingPurposeChanges(ctx)
}

func (s *Service) ConfirmPurposeChange(ctx context.Context, id string) (*PurposeChange, error) {
	return s.repo.ResolvePurposeChange(ctx, id, StatusConfirmed, "")
}

func (s *Service) RejectPurposeChange(ctx context.Context, id, reason string) (*PurposeChange, error) {
	return s.repo.ResolvePurposeChange(ctx, id, StatusRejected, reason)
}
