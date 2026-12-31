package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

// A separate file keeps old two-field transfer-list writers safe. Merchant
// names must never be included in auditLoader's automatic transfer names.
const merchantFile = "merchant-aliases.json"
const aliasLimit = 64 << 10

type merchantSettings struct {
	Merchants *string `json:"merchants"`
}

func validateMerchants(raw string) error {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return errors.New("invalid merchant aliases")
	}
	names := review.ContactNames(raw)
	if len(names) == 0 && strings.TrimSpace(raw) != "" {
		return errors.New("expected merchant names")
	}
	_, err := engine.NewMerchantAliases(names)
	return err
}

func readMerchantAliases(root string) (string, error) {
	if root == "" {
		return "", errors.New("settings unavailable")
	}
	f, err := os.Open(filepath.Join(root, merchantFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, aliasLimit+1))
	if err != nil || len(data) > aliasLimit || !utf8.Valid(data) {
		return "", errors.New("invalid merchant settings")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var settings merchantSettings
	if d.Decode(&settings) != nil || d.Decode(new(any)) != io.EOF || settings.Merchants == nil || validateMerchants(*settings.Merchants) != nil {
		return "", errors.New("invalid merchant settings")
	}
	return *settings.Merchants, nil
}

func saveMerchantAliases(root, raw string) error {
	if root == "" || len(raw) > aliasLimit || validateMerchants(raw) != nil {
		return errors.New("invalid merchant settings")
	}
	data, err := json.Marshal(merchantSettings{Merchants: &raw})
	if err != nil || len(data) > aliasLimit {
		return errors.New("invalid merchant settings")
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return publish(filepath.Join(root, merchantFile), nil, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
