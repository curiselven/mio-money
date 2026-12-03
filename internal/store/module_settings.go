package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/curiselven/mio-money/internal/content"
)

func (s *Store) ModuleSettings(ctx context.Context) (content.Settings, error) {
	settings, err := readModuleSettings(s.db.QueryRowContext(ctx, moduleSettingsQuery))
	if err != nil {
		// A read-only CLI may be serving an older asset database.
		if v, e := s.SchemaVersion(ctx); e == nil && v < 13 {
			return content.Defaults(), nil
		}
	}
	return settings, err
}

const moduleSettingsQuery = "SELECT settings FROM module_settings WHERE id=1"

func readModuleSettings(row *sql.Row) (content.Settings, error) {
	var raw string
	err := row.Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return content.Defaults(), nil
	}
	if err != nil {
		return content.Settings{}, err
	}
	var settings content.Settings
	err = json.Unmarshal([]byte(raw), &settings)
	return settings, err
}

func (s *Store) SaveModuleSettings(ctx context.Context, settings content.Settings) error {
	settings.Mappings = slices.Clone(settings.Mappings)
	for i, m := range settings.Mappings {
		settings.Mappings[i].Path = path.Clean(filepath.ToSlash(strings.TrimSpace(m.Path)))
	}
	if err := settings.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO module_settings(id,settings) VALUES (1,?)
		ON CONFLICT(id) DO UPDATE SET settings=excluded.settings`, string(raw))
	return err
}
