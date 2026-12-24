// Package tokenizer menyediakan adapter TokenCounter.
//
// Teks mana saja yang dihitung adalah aturan bisnis dan ada di
// domain (message.Request.TokenTexts). Adapter ini hanya mengubah teks
// menjadi jumlah token.
package tokenizer

import (
	"unicode/utf8"

	"github.com/pkoukk/tiktoken-go"
	tiktokenloader "github.com/pkoukk/tiktoken-go-loader"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// TiktokenCounter memakai encoding cl100k_base, sama dengan kode asli.
// Data encoding ditanam di binary (offline loader), jadi tidak perlu internet.
type TiktokenCounter struct {
	enc *tiktoken.Tiktoken
}

var _ port.TokenCounter = (*TiktokenCounter)(nil)

// NewTiktokenCounter menyiapkan encoder cl100k_base.
func NewTiktokenCounter() (*TiktokenCounter, error) {
	tiktoken.SetBpeLoader(tiktokenloader.NewOfflineLoader())
	enc, err := tiktoken.GetEncoding("cl100k_base")
	if err != nil {
		return nil, err
	}
	return &TiktokenCounter{enc: enc}, nil
}

// Count menghitung token semua teks yang relevan.
func (c *TiktokenCounter) Count(req *message.Request) model.TokenCount {
	total := 0
	for _, t := range req.TokenTexts() {
		total += len(c.enc.Encode(t, nil, nil))
	}
	return model.TokenCount(total)
}

// EstimateCounter memperkirakan token dengan aturan kasar ±4 karakter per
// token. Dipakai sebagai cadangan dan di test, karena cepat dan tanpa data.
type EstimateCounter struct{}

var _ port.TokenCounter = EstimateCounter{}

// Count memperkirakan jumlah token.
func (EstimateCounter) Count(req *message.Request) model.TokenCount {
	chars := 0
	for _, t := range req.TokenTexts() {
		chars += utf8.RuneCountInString(t)
	}
	return model.TokenCount((chars + 3) / 4)
}
