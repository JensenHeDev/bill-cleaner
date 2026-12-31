package engine

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestParsedImportMatchesClean(t *testing.T) {
	rows := testdata.Pairs(170, false)
	rng := rand.New(rand.NewPCG(17, 22))
	rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	b := NewImport(1)
	for i := range rows {
		tx := &rows[i]
		if i%4 < 2 {
			tx.Merchant = "合成商户"
		}
		if i%7 == 0 {
			tx.Description = "信用卡还款"
		}
		if i%9 == 0 {
			tx.Platform = "美团"
		}
		if i%11 == 0 {
			tx.Kind = model.Income
		}
		if err := tx.Normalize(); err != nil {
			t.Fatal(err)
		}
		b.AddParsed(*tx)
	}
	got := b.Finish()
	want, err := Clean(rows, nil)
	if err != nil || !reflect.DeepEqual(got, want) || b.Len() != 0 {
		t.Fatal("inconsistent import", err)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
}
