//go:build !desktop

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"time"
)

// The optional OS recognizer only receives bounded, browser-rendered PNGs.
// No uploaded data is placed in arguments, files, logs or error messages.
var recognizeImage func(context.Context, []byte) ([]byte, error)
var ocrSlot = make(chan struct{}, 1)

func imageText(w http.ResponseWriter, r *http.Request) {
	if recognizeImage == nil {
		http.Error(w, "本机没有可用的文字识别服务。", http.StatusNotImplemented)
		return
	}
	select {
	case ocrSlot <- struct{}{}:
		defer func() { <-ocrSlot }()
	default:
		http.Error(w, "本机正在识别另一张图片。", http.StatusTooManyRequests)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil {
		http.Error(w, "图片过大。", http.StatusRequestEntityTooLarge)
		return
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 3000 || cfg.Height > 3000 {
		http.Error(w, "无法读取图片。", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := recognizeImage(ctx, data)
	if err != nil || len(result) > 4<<20 || !json.Valid(result) {
		http.Error(w, "本机文字识别不可用。", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(result)
}
