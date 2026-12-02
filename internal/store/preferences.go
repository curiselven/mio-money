package store

import (
	"context"
	"github.com/curiselven/mio-money/internal/domain"
)

func (s *Store) Preferences(ctx context.Context) (domain.Preferences, error) {
	var p domain.Preferences
	err := s.db.QueryRowContext(ctx, "SELECT include_real_estate, confirm_large_changes FROM preferences WHERE id=1").Scan(&p.IncludeRealEstate, &p.ConfirmLargeChanges)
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
