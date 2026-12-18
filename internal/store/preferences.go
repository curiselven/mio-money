package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/curiselven/mio-money/internal/domain"
)

// UpDownColorsSchemaVersion is the migration that adds the up/down color
// preference to the preferences row.
const UpDownColorsSchemaVersion = 24

func (s *Store) Preferences(ctx context.Context) (domain.Preferences, error) {
	var p domain.Preferences
	err := s.db.QueryRowContext(ctx, "SELECT include_real_estate, confirm_large_changes, up_down_colors FROM preferences WHERE id=1").Scan(&p.IncludeRealEstate, &p.ConfirmLargeChanges, &p.UpDownColors)
	return p, err
}

func (s *Store) SetIncludeRealEstate(ctx context.Context, enabled bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE preferences SET include_real_estate=? WHERE id=1", enabled)
	return err
}

func (s *Store) SetConfirmLargeChanges(ctx context.Context, enabled bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE preferences SET confirm_large_changes=? WHERE id=1", enabled)
	return err
}

func (s *Store) SetUpDownColors(ctx context.Context, value string) error {
	if !domain.ValidUpDownColors(value) {
		return errors.New("未知涨跌颜色设置")
	}
	_, err := s.db.ExecContext(ctx, "UPDATE preferences SET up_down_colors=? WHERE id=1", value)
	return err
}

// AccountLayout stores desktop-only choices for the overview account table.
// HideZero is a pointer so an explicit false reaches json_patch; a plain bool
// with omitempty would never turn the switch off.
type AccountLayout struct {
	Mode      string              `json:"mode,omitempty"`
	Collapsed map[string]bool     `json:"collapsed,omitempty"`
	Order     map[string][]string `json:"order,omitempty"`
	HideZero  *bool               `json:"hide_zero,omitempty"`
}

func (s *Store) AccountLayout(ctx context.Context) (AccountLayout, error) {
	return readAccountLayout(s.db.QueryRowContext(ctx, "SELECT account_layout FROM preferences WHERE id=1"))
}

func (s *Store) UpdateAccountLayout(ctx context.Context, changes AccountLayout) (AccountLayout, error) {
	if changes.Mode != "" && changes.Mode != "manual" && changes.Mode != "amount" {
		return AccountLayout{}, errors.New("未知账户排序方式")
	}
	patch, err := json.Marshal(changes)
	if err != nil {
		return AccountLayout{}, err
	}
	return readAccountLayout(s.db.QueryRowContext(ctx, `UPDATE preferences
        SET account_layout=json_patch(account_layout, ?) WHERE id=1 RETURNING account_layout`, string(patch)))
}

func readAccountLayout(row rowScanner) (AccountLayout, error) {
	var raw string
	var layout AccountLayout
	if err := row.Scan(&raw); err != nil {
		return layout, err
	}
	err := json.Unmarshal([]byte(raw), &layout)
	return layout, err
}
