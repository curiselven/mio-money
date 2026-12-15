package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/domain"
	"github.com/curiselven/mio-money/internal/store"
)

type PreferencesService struct{ store *store.Store }

func (s *PreferencesService) Get() (domain.Preferences, error) {
	return s.store.Preferences(context.Background())
}
func (s *PreferencesService) SetIncludeRealEstate(enabled bool) error {
	return s.store.SetIncludeRealEstate(context.Background(), enabled)
}
func (s *PreferencesService) SetConfirmLargeChanges(enabled bool) error {
	return s.store.SetConfirmLargeChanges(context.Background(), enabled)
}
func (s *PreferencesService) SetUpDownColors(value string) error {
	return s.store.SetUpDownColors(context.Background(), value)
}

func (s *PreferencesService) AccountLayout() (store.AccountLayout, error) {
	return s.store.AccountLayout(context.Background())
}

func (s *PreferencesService) UpdateAccountLayout(changes store.AccountLayout) (store.AccountLayout, error) {
	return s.store.UpdateAccountLayout(context.Background(), changes)
}
