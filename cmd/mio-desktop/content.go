package main

import (
	"context"

	"github.com/curiselven/mio-money/internal/content"
	"github.com/curiselven/mio-money/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type ContentService struct{ store *store.Store }

func (s *ContentService) Settings() (content.Settings, error) {
	return s.store.ModuleSettings(context.Background())
}

func (s *ContentService) SaveSettings(settings content.Settings) error {
	return s.store.SaveModuleSettings(context.Background(), settings)
}

func (s *ContentService) ChooseRoot() (string, error) {
	return application.Get().Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(false).SetTitle("选择文库根目录").PromptForSingleSelection()
}

func (s *ContentService) CheckRoot(name string) error { return content.CheckRoot(name) }

func (s *ContentService) List() ([]content.Entry, error) {
	return (content.Library{Settings: s.store}).List(context.Background())
}
func (s *ContentService) Board() ([]content.BoardCard, error) {
	return (content.Library{Settings: s.store}).Board(context.Background())
}

func (s *ContentService) Move(name, status, expectedPath string, revision content.Revision) (string, error) {
	return s.store.MoveContent(context.Background(), name, status, expectedPath, revision)
}

func (s *ContentService) Read(path string) (content.Document, error) {
	return (content.Library{Settings: s.store}).Read(context.Background(), path)
}
func (s *ContentService) Image(path, ref string) (string, error) {
	return (content.Library{Settings: s.store}).Image(context.Background(), path, ref)
}

func (s *ContentService) OpenEdit(path string) (content.Edit, error) {
	settings, err := s.Settings()
	if err != nil {
		return content.Edit{}, err
	}
	return settings.OpenEdit(context.Background(), path)
}

func (s *ContentService) Save(path, body string, revision content.Revision) error {
	return s.store.SaveContent(context.Background(), path, body, revision)
}

func (s *ContentService) Directories(status string) ([]string, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	return settings.Directories(status)
}

func (s *ContentService) Create(in content.CreateInput) (string, error) {
	return s.store.CreateContent(context.Background(), in)
}

func (s *ContentService) Pending() ([]store.ContentChange, error) {
	return s.store.ContentPending(context.Background())
}
func (s *ContentService) Diff(id string) (store.ContentDiff, error) {
	return s.store.ContentDiff(context.Background(), id)
}
func (s *ContentService) Confirm(id string) error {
	return s.store.ConfirmContent(context.Background(), id)
}
func (s *ContentService) Reject(id, reason string) error {
	return s.store.RejectContent(context.Background(), id, reason)
}
