package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Desktop reports are immutable. One synced JSON line commits the entire batch.
// An interrupted final write has no newline and is never replayed.
type change struct {
	Pair          *engine.MerchantPair `json:"merchant_pair,omitempty"`
	Note          string               `json:"note,omitempty"`
	Tags          model.Tags           `json:"tags,omitempty"`
	Auto          string               `json:"auto,omitempty"`
	Automatic     bool                 `json:"automatic,omitempty"`
	Initial       model.Category       `json:"initial_category,omitempty"`
	KeepDuplicate bool                 `json:"keep_duplicate,omitempty"`
	ID            string               `json:"fingerprint"`
	Category      model.Category       `json:"category"`
	ReviewKind    model.Kind           `json:"review_kind,omitempty"`
	Confirmed     bool                 `json:"confirmed"`
}

func snapshot(e *engine.Entry) change {
	return change{Pair: e.Pair, Note: e.Note, Tags: e.Tags, Auto: e.Auto, Automatic: !e.Manual, Initial: e.InitialCategory, ID: e.Fingerprint, KeepDuplicate: e.KeepDuplicate, Category: e.Category, ReviewKind: e.ReviewKind, Confirmed: e.Confirmed}
}

func (d change) apply(e *engine.Entry) {
	e.Pair = d.Pair
	e.Note, e.Tags, e.Auto, e.Manual = d.Note, d.Tags, d.Auto, !d.Automatic
	if d.Initial != "" {
		e.InitialCategory = d.Initial
	}
	e.KeepDuplicate = d.KeepDuplicate
	e.Category, e.Confirmed, e.ReviewKind = d.Category, d.Confirmed, d.ReviewKind
}

// Verify each pair transition before coalescing the log. Two separate
// lines, repeated confirmations and reusing one leg must never replay as
// a valid pair. Undo restores the exact preceding non-pair fields.
func validPairChange(batch []change, latest map[string]change, source map[string]*engine.Entry) bool {
	if len(batch) < 2 || len(batch) > engine.MaxMerchantPayments+1 || batch[0].ID == batch[1].ID {
		return false
	}
	before, after := make([]engine.Entry, len(batch)), make([]engine.Entry, len(batch))
	for i, d := range batch {
		base := source[d.ID]
		if base == nil {
			return false
		}
		before[i] = *base
		if old, ok := latest[d.ID]; ok {
			old.apply(&before[i])
		}
		want := snapshot(&before[i])
		if (want.Pair == nil) == (d.Pair == nil) {
			return false
		}
		want.Pair = d.Pair
		if want != d {
			return false
		}
		after[i] = before[i]
		d.apply(&after[i])
	}
	booked := after
	if before[0].Pair != nil {
		booked = before
	}
	group := make([]*engine.Entry, len(booked))
	for i := range booked {
		if booked[i].Pair == nil {
			return false
		}
		group[i] = &booked[i]
	}
	if len(group) == 2 && len(group[0].Pair.Payments) == 0 {
		return engine.ValidMerchantPair(group[0], group[1])
	}
	return engine.ValidMerchantGroup(group)
}

func openChanges(path string, report *engine.Report) (func([]*engine.Entry) error, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	latest := make(map[string]change)
	var source map[string]*engine.Entry
	var offset int64
	bad := errors.New("invalid review log")
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF {
			if len(line) > 0 {
				if err = f.Truncate(offset); err != nil {
					return nil, err
				}
			}
			break
		}
		if err != nil {
			return nil, err
		}
		var batch []change
		if line[0] == '[' {
			if json.Unmarshal(line, &batch) != nil || len(batch) == 0 {
				return nil, bad
			}
		} else {
			// Pre-batch desktop versions wrote a single pending decision.
			var d change
			if json.Unmarshal(line, &d) != nil || latest[d.ID].Confirmed {
				return nil, bad
			}
			batch = []change{d}
		}
		for _, d := range batch {
			if d.Pair != nil || latest[d.ID].Pair != nil {
				if source == nil {
					source = make(map[string]*engine.Entry, len(report.Entries))
					for i := range report.Entries {
						e := &report.Entries[i]
						source[e.Fingerprint] = e
					}
				}
				if !validPairChange(batch, latest, source) {
					return nil, bad
				}
				break
			}
		}
		for _, d := range batch {
			if !(model.Annotation{Note: d.Note, Tags: d.Tags}).Valid() || d.Initial != "" && !d.Initial.Valid() || !d.Category.Valid() || (d.ReviewKind != "" && !d.ReviewKind.Valid()) || (latest[d.ID].Confirmed && !d.Confirmed) {
				return nil, bad
			}
			latest[d.ID] = d
		}
		offset += int64(len(line))
	}
	if len(latest) > 0 {
		for i := range report.Entries {
			e := &report.Entries[i]
			if d, ok := latest[e.Fingerprint]; ok {
				if (len(e.Reasons) == 0 && d.Confirmed) || (d.KeepDuplicate && (e.DuplicateOf == "" || !d.Confirmed)) || (e.DuplicateOf != "" && !d.KeepDuplicate && d.ReviewKind != "") || (e.Confirmed && !d.Confirmed) {
					return nil, bad
				}
				d.apply(e)
				delete(latest, e.Fingerprint)
			}
		}
		if _, err := report.Summary(); err != nil || len(latest) > 0 {
			return nil, bad
		}
	}
	return func(entries []*engine.Entry) error {
		log, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return err
		}
		defer log.Close()
		stat, err := log.Stat()
		if err != nil {
			return err
		}
		if stat.Size() != offset {
			return errors.New("review log changed on disk")
		}
		batch := make([]change, len(entries))
		for i, e := range entries {
			batch[i] = snapshot(e)
		}
		line, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		line = append(line, '\n')
		if _, err = log.Write(line); err == nil {
			err = log.Sync()
		}
		if err != nil {
			// A failed truncate leaves the size guard closed for later writes.
			_ = log.Truncate(offset)
			return err
		}
		offset += int64(len(line))
		return nil
	}, nil
}
