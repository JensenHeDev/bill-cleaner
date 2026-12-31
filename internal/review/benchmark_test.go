//go:build !desktop

package review

import (
	"io"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

// Measure a real last-page request including JSON projection. For an edit,
// include serialization but exclude device I/O so runs are comparable.
func BenchmarkReview100K(b *testing.B) {
	r, err := engine.Clean(testdata.Pairs(50000, false), nil)
	if err != nil {
		b.Fatal(err)
	}
	h := New(host, r, func(r *engine.Report) error { return r.WriteJSON(io.Discard) })
	b.Run("lastPage", func(b *testing.B) {
		for b.Loop() {
			if request(h, "GET", "/api/reviews?reason=duplicate&page=2000", "").Code != 200 {
				b.Fatal("list")
			}
		}
	})
	b.Run("edit", func(b *testing.B) {
		for b.Loop() {
			p := getPage(b, h, "")
			d := decision{p.Revision, p.Items[0].ID, model.Shopping, false}
			if request(h, "POST", "/api/reviews", encode(b, d)).Code != 204 {
				b.Fatal("edit")
			}
		}
	})
}
