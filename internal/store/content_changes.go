package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"

	"github.com/curiselven/mio-money/internal/content"
)

const ExpiredMessage = "文件在提议之后又被改过，请让 AI 基于最新内容重新提交"

type ContentChange struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
}

type ContentPreview struct {
	ContentChange
	Before  string `json:"before"`
	After   string `json:"after"`
	Message string `json:"message"`
}

func checkContentEnabled(settings content.Settings, err error) error {
	if err == nil && !settings.Content {
		return errors.New("内容模块已关闭")
	}
	return err
}

// The SQLite writer lock orders saves, settings changes, and accept/reject across processes.
func (s *Store) withContentWrite(ctx context.Context, fn func(*sql.Tx, content.Settings) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE content_changes SET id=id WHERE 0"); err != nil {
		return err
	}
	settings, err := readModuleSettings(tx.QueryRowContext(ctx, moduleSettingsQuery))
	if err := checkContentEnabled(settings, err); err != nil {
		return err
	}
	if err = fn(tx, settings); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveContent(ctx context.Context, name, body string, rev content.Revision) error {
	return s.withContentWrite(ctx, func(_ *sql.Tx, settings content.Settings) error {
		return settings.Save(ctx, name, body, rev)
	})
}

func (s *Store) MoveContent(ctx context.Context, name, status, expectedPath string, rev content.Revision) (string, error) {
	var target string
	err := s.withContentWrite(ctx, func(_ *sql.Tx, settings content.Settings) error {
		var err error
		target, err = settings.Move(ctx, name, status, expectedPath, rev)
		return err
	})
	return target, err
}

func (s *Store) CreateContent(ctx context.Context, in content.CreateInput) (string, error) {
	var name string
	err := s.withContentWrite(ctx, func(_ *sql.Tx, settings content.Settings) error {
		p, err := settings.PlanCreate(in)
		if err != nil {
			return err
		}
		name = p.Path
		return settings.Apply(ctx, p, "")
	})
	return name, err
}

func (s *Store) propose(ctx context.Context, kind, reason string, prepare func(content.Settings) (content.WritePlan, error)) (ContentPreview, error) {
	var out ContentPreview
	if len(reason) > 4096 {
		return out, errors.New("原因超过 4 KiB 上限")
	}
	err := s.withContentWrite(ctx, func(tx *sql.Tx, settings content.Settings) error {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM content_changes WHERE status='pending'").Scan(&count); err != nil {
			return err
		}
		if count >= 50 {
			return errors.New("待确认内容提议已达 50 条，请先处理现有提议")
		}
		p, err := prepare(settings)
		if err != nil {
			return err
		}
		out = ContentPreview{ContentChange: ContentChange{ID: rand.Text(), Kind: kind, Path: p.Path, Status: "pending", Reason: reason, CreatedAt: nowString()}, Before: p.Before, After: p.After, Message: "内容改动已提交，请在桌面待确认页核对后写入"}
		_, err = tx.ExecContext(ctx, `INSERT INTO content_changes(id,kind,path,target_status,vault,original_hash,before_body,after_body,reason,status,created_at) VALUES(?,?,?,?,?,?,?,?,?,'pending',?)`, out.ID, kind, p.Path, p.Status, p.Vault, p.Hash, p.Before, p.After, reason, out.CreatedAt)
		return err
	})
	return out, err
}

func (s *Store) ProposeContentCreate(ctx context.Context, in content.CreateInput, reason string) (ContentPreview, error) {
	return s.propose(ctx, "create", reason, func(settings content.Settings) (content.WritePlan, error) { return settings.PlanCreate(in) })
}

func (s *Store) ProposeContentUpdate(ctx context.Context, name, body, reason string) (ContentPreview, error) {
	return s.propose(ctx, "update", reason, func(settings content.Settings) (content.WritePlan, error) {
		return settings.PlanUpdate(ctx, name, body)
	})
}

func (s *Store) ContentPending(ctx context.Context) ([]ContentChange, error) {
	if err := checkContentEnabled(s.ModuleSettings(ctx)); err != nil {
		return nil, err
	}
	result := []ContentChange{}
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,path,status,reason,created_at FROM content_changes WHERE status IN ('pending','expired') ORDER BY created_at,id`)
	if err != nil {
		if version, e := s.SchemaVersion(ctx); e == nil && version < 14 {
			return result, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c ContentChange
		if err := rows.Scan(&c.ID, &c.Kind, &c.Path, &c.Status, &c.Reason, &c.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

type ContentDiff struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

func (s *Store) ContentDiff(ctx context.Context, id string) (ContentDiff, error) {
	var d ContentDiff
	if err := checkContentEnabled(s.ModuleSettings(ctx)); err != nil {
		return d, err
	}
	err := s.db.QueryRowContext(ctx, "SELECT before_body,after_body FROM content_changes WHERE id=? AND status='pending'", id).Scan(&d.Before, &d.After)
	return d, err
}

func (s *Store) ConfirmContent(ctx context.Context, id string) error {
	var expired bool
	err := s.withContentWrite(ctx, func(tx *sql.Tx, settings content.Settings) error {
		var plan content.WritePlan
		err := tx.QueryRowContext(ctx, `SELECT path,target_status,vault,original_hash,after_body FROM content_changes WHERE id=? AND status='pending'`, id).Scan(&plan.Path, &plan.Status, &plan.Vault, &plan.Hash, &plan.After)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("提议已处理，请刷新待确认")
		}
		if err != nil {
			return err
		}
		status := "confirmed"
		err = settings.Apply(ctx, plan, "")
		if errors.Is(err, content.ErrConflict) {
			status = "expired"
			expired = true
		} else if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE content_changes SET status=?,before_body=NULL,after_body=NULL,reviewed_at=? WHERE id=?", status, nowString(), id)
		return err
	})
	if err == nil && expired {
		return errors.New(ExpiredMessage)
	}
	return err
}

func (s *Store) RejectContent(ctx context.Context, id, reason string) error {
	if len(reason) > 4096 {
		return errors.New("原因超过 4 KiB 上限")
	}
	return s.withContentWrite(ctx, func(tx *sql.Tx, _ content.Settings) error {
		r, err := tx.ExecContext(ctx, `UPDATE content_changes SET status='rejected',before_body=NULL,after_body=NULL,reviewed_at=?,reject_reason=? WHERE id=? AND status IN ('pending','expired')`, nowString(), reason, id)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if n == 0 && err == nil {
			return errors.New("提议已处理，请刷新待确认")
		}
		return err
	})
}
