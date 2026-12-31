package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

// The reference implementation is the wire format of existing reports.
func TestSerialIdentitiesMatchV1(t *testing.T) {
	for _, source := range []Source{Bank, WeChat, Alipay} {
		for _, ref := range []string{"S001", "a b", "文字", "\\", "a\nb", "a&b", "a<\">", strings.Repeat("z", 96), strings.Repeat("z", 97)} {
			for _, amount := range []int64{1, 10, 99, 100, 101, math.MaxInt64} {
				for _, kind := range []Kind{Income, Expense, Refund, Transfer} {
					tx := Transaction{Reference: ref, Time: time.Date(2026, 1, 1, 1, 2, 3, 1234000, China), Source: source, Kind: kind, AmountCents: amount, CardTail: "0012"}
					if err := tx.Normalize(); err != nil {
						t.Fatal(err)
					}
					key := []string{"v1", string(source), string(kind), ref, tx.Time.UTC().Format(time.RFC3339Nano), FormatCents(amount)}
					if source == Bank {
						key = append(key, "card", "0012")
					}
					data, _ := json.Marshal(key)
					h := sha256.Sum256(data)
					if tx.Fingerprint != hex.EncodeToString(h[:]) {
						t.Fatal("changed v1 identity", source, kind, amount)
					}
				}
			}
		}
	}
}
