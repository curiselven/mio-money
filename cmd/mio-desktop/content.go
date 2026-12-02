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
func (s *ContentService) Read(path string) (content.Document, error) {
	return (content.Library{Settings: s.store}).Read(context.Background(), path)
}
func (s *ContentService) Image(path, ref string) (string, error) {
	return (content.Library{Settings: s.store}).Image(context.Background(), path, ref)
}
