//go:build !desktop

package main

import (
	"bytes"
	"context"
)

func init() {
	recognizeImage = func(ctx context.Context, data []byte) ([]byte, error) {
		return runRecognizer(ctx, bytes.NewReader(data), windowsOCR)
	}
}
