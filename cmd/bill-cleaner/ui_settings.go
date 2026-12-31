package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
)

func saveSetting(path string, v any) error {
	return publish(path, nil, func(w io.Writer) error { return json.NewEncoder(w).Encode(v) })
}

const uiSettingsFile = "ui-settings.json"

const maxUISettings = 16 << 10

type uiSettings struct {
	Version  int           `json:"version"`
	Language i18n.Language `json:"language"`
}

func loadUISettings(root string) (uiSettings, error) {
	settings := uiSettings{Version: i18n.SettingsVersion, Language: i18n.Chinese}
	f, err := os.Open(filepath.Join(root, uiSettingsFile))
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	defer f.Close()
	var raw struct {
		Version  int    `json:"version"`
		Language string `json:"language"`
	}
	data, err := io.ReadAll(io.LimitReader(f, maxUISettings+1))
	if err != nil || len(data) > maxUISettings || json.Unmarshal(data, &raw) != nil || (raw.Version != 0 && raw.Version != i18n.SettingsVersion) {
		return settings, errors.New("invalid UI settings")
	}
	settings.Language, _ = i18n.Parse(raw.Language)
	return settings, nil
}

func saveUISettings(root string, settings uiSettings) error {
	if !settings.Language.Valid() {
		return errors.New("invalid UI language")
	}
	settings.Version = i18n.SettingsVersion
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return saveSetting(filepath.Join(root, uiSettingsFile), settings)
}
