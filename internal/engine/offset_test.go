package engine

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestOffsetBoundaries(t *testing.T) {
	const day = 24 * time.Hour
	for _, tc := range []struct {
		name           string
		merchant       string
		diff           int64
		gap            time.Duration
		kind, override model.Kind
		excluded, want bool
	}{
		{"equal", "李四", 0, 0, model.Income, "", false, true},
		{"one cent", "李四", -1, 14 * day, model.Income, "", false, true},
		{"one cent higher", "李四", 1, 14 * day, model.Income, "", false, true},
		{"too late", "李四", 0, 14*day + 1, model.Income, "", false, false},
		{"two cents", "李四", 2, day, model.Income, "", false, false},
		{"same person", "张三", 300, 80 * day, model.Income, "", false, true},
		{"same direction", "张三", 0, day, model.Expense, "", false, false},
		{"refund", "张三", 0, day, model.Refund, "", false, false},
		{"transfer", "张三", 0, day, model.Transfer, "", false, false},
		{"override", "张三", 0, day, model.Income, model.Transfer, false, false},
		{"excluded", "张三", 0, day, model.Income, "", true, false},
		{"manual income", "李四", 0, day, model.Transfer, model.Income, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Entry{Transaction: testdata.Expense(model.Bank, "a", 0, 1200)}
			a.Merchant = "张三"
			b := Entry{Transaction: testdata.Expense(model.Bank, "b", 0, 1200+tc.diff)}
			b.Time, b.Merchant, b.Kind, b.ReviewKind = a.Time.Add(tc.gap), tc.merchant, tc.kind, tc.override
			if tc.excluded {
				a.DuplicateOf = "excluded"
			}
			p, n := OffsetPeers([]Entry{a, b})
			if tc.want && (n != 2 || !slices.Equal(p, []int{1, 0})) ||
				!tc.want && (n != 0 || !slices.Equal(p, []int{-1, -1})) {
				t.Fatalf("peers = %v, count = %d", p, n)
			}
		})
	}
}

func TestOffsetAlternatives(t *testing.T) {
	var rows []Entry
	for i, merchant := range []string{"张三", "李四", "张三", "李四", "合成商户", "合成商户", "", "", "财付通", "财付通"} {
		tx := testdata.Expense(model.Bank, "", i, int64(100*(i+1)))
		tx.Merchant = merchant
		if i%2 == 0 {
			tx.Kind = model.Income
		}
		if i < 3 {
			tx.AmountCents = math.MaxInt64
		}
		rows = append(rows, Entry{Transaction: tx, Confirmed: true})
	}
	// Later income is closest. A separate same-party suggestion remains
	// available from the other payment, even though its amounts differ.
	rows[0].Time = rows[0].Time.Add(-time.Hour)
	rows[3].Merchant = "张三"
	peers, count := OffsetPeers(rows)
	if count != 6 || !slices.Equal(peers, []int{1, 2, 1, 2, 5, 4, -1, -1, -1, -1}) {
		t.Fatalf("peers = %v, count = %d", peers, count)
	}
}
