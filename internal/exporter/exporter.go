// Package exporter serializes reviewed transactions without changing or filtering
// them. All formats use CNY and preserve input order. The caller owns the writer.
package exporter

import (
	"bufio"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Write accepts json, csv, xlsx, ledger or beancount. Writes can fail after emitting a
// prefix, so callers publishing files should write to a temporary file first.
func Write(w io.Writer, format string, txs []model.Transaction) error {
	var write func(io.Writer, []model.Transaction) error
	switch format {
	case "json", "ledger":
		write = func(out io.Writer, rows []model.Transaction) error {
			return writeJSON(out, rows, format == "ledger")
		}
	case "csv":
		write = writeCSV
	case "xlsx":
		write = writeXLSX
	case "beancount":
		write = writeBeancount
	default:
		return fmt.Errorf("unsupported export format %q", format)
	}

	// Never recompute identities after a review changed the kind or category.
	// The normal engine path already supplies fingerprints and needs no copy.
	// Repeated transaction_id values in one Ledger batch would overwrite
	// each other. Reject them before the first write.
	var ledgerIDs map[string]bool
	if format == "ledger" {
		ledgerIDs = make(map[string]bool, len(txs))
	}
	copied := false
	for i, tx := range txs {
		if tx.Fingerprint == "" {
			if !copied {
				txs = slices.Clone(txs)
				copied = true
			}
			if err := txs[i].Normalize(); err != nil {
				return fmt.Errorf("transaction %d: %w", i+1, err)
			}
		} else if err := tx.Validate(); err != nil {
			return fmt.Errorf("transaction %d: %w", i+1, err)
		}
		id := txs[i].Fingerprint
		var fingerprint [32]byte
		if len(id) != 64 || strings.ToLower(id) != id {
			return fmt.Errorf("transaction %d: invalid fingerprint", i+1)
		}
		if _, err := hex.Decode(fingerprint[:], []byte(id)); err != nil {
			return fmt.Errorf("transaction %d: invalid fingerprint", i+1)
		}
		if ledgerIDs != nil {
			if ledgerIDs[id] {
				return fmt.Errorf("transaction %d: repeated ledger ID", i+1)
			}
			ledgerIDs[id] = true
		}
		if format == "beancount" {
			if year := tx.Time.In(model.China).Year(); year < 1 || year > 9999 {
				return fmt.Errorf("transaction %d: invalid Beancount date", i+1)
			}
		}
	}
	out := bufio.NewWriter(w)
	if err := write(out, txs); err != nil {
		return err
	}
	return out.Flush()
}

// ledgerRow is a local interchange schema. transaction_id stays stable across
// reviews. No server address, authentication or HTTP schema is assumed.
type ledgerRow struct {
	AccountLabel      string         `json:"account_label,omitempty"`
	PairRole          string         `json:"pair_role,omitempty"`
	PairPeer          string         `json:"pair_peer,omitempty"`
	PairDeltaCents    int64          `json:"pair_delta_cents,omitempty"`
	Note              string         `json:"note"`
	Tags              model.Tags     `json:"tags"`
	TransactionID     string         `json:"transaction_id"`
	Time              time.Time      `json:"time"`
	Kind              model.Kind     `json:"kind"`
	Category          model.Category `json:"category"`
	AmountCents       int64          `json:"amount_cents"`
	Currency          string         `json:"currency"`
	Merchant          string         `json:"merchant"`
	Description       string         `json:"description"`
	Source            model.Source   `json:"source"`
	Account           string         `json:"account"`
	Reference         string         `json:"reference"`
	OriginalReference string         `json:"original_reference"`
	MerchantReference string         `json:"merchant_reference"`
	Venue             string         `json:"venue"`
	Platform          string         `json:"platform"`
	CardTail          string         `json:"card_tail"`
	Line              int            `json:"line"`
	Confidence        int            `json:"confidence"`
}

func writeJSON(w io.Writer, txs []model.Transaction, ledger bool) error {
	if _, err := io.WriteString(w, "["); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	var record ledgerRow
	for i := range txs {
		tx := &txs[i]
		// Keep these two columns explicit even when the imported cell was blank.
		var row any = struct {
			*model.Transaction
			Note      string     `json:"note"`
			Tags      model.Tags `json:"tags"`
			Account   string     `json:"account"`
			Reference string     `json:"reference"`
		}{tx, tx.Note, tx.Tags, tx.Account, tx.Reference}
		if ledger {
			record = ledgerRow{Note: tx.Note, Tags: tx.Tags,
				AccountLabel: tx.AccountLabel, PairRole: tx.PairRole, PairPeer: tx.PairPeer, PairDeltaCents: tx.PairDeltaCents,
				TransactionID: tx.Fingerprint, Time: tx.Time, Kind: tx.Kind,
				Category: tx.Category, AmountCents: tx.AmountCents, Currency: "CNY",
				Merchant: tx.Merchant, Description: tx.Description, Source: tx.Source,
				Account: tx.Account, Reference: tx.Reference, OriginalReference: tx.OriginalReference,
				MerchantReference: tx.MerchantReference, Venue: tx.Venue,
				Platform: tx.Platform, CardTail: tx.CardTail, Line: tx.Line, Confidence: tx.Confidence,
			}
			row = &record
		}
		if i != 0 {
			if _, err := io.WriteString(w, ","); err != nil {
				return err
			}
		}
		if err := enc.Encode(row); err != nil {
			return fmt.Errorf("transaction %d: %w", i+1, err)
		}
	}
	_, err := io.WriteString(w, "]\n")
	return err
}

var tableHeader = []string{
	"time", "source", "kind", "category", "amount_cents", "merchant", "description",
	"account", "reference", "original_reference", "line", "fingerprint", "confidence",
	"statement", "card_tail", "venue", "merchant_reference", "platform", "note", "tags",
	"account_label", "pair_role", "pair_peer", "pair_delta_cents",
}

func tableRow(tx model.Transaction) []string {
	delta := ""
	if tx.PairRole != "" {
		delta = strconv.FormatInt(tx.PairDeltaCents, 10)
	}
	return []string{
		tx.Time.Format(time.RFC3339Nano), string(tx.Source), string(tx.Kind),
		string(tx.Category), strconv.FormatInt(tx.AmountCents, 10),
		tx.Merchant, tx.Description, tx.Account, tx.Reference, tx.OriginalReference,
		strconv.Itoa(tx.Line), tx.Fingerprint, strconv.Itoa(tx.Confidence),
		tx.Statement, tx.CardTail, tx.Venue, tx.MerchantReference, tx.Platform, tx.Note, tx.Tags.Display(),
		tx.AccountLabel, tx.PairRole, tx.PairPeer, delta,
	}
}

func writeCSV(w io.Writer, txs []model.Transaction) error {
	out := csv.NewWriter(w)
	if err := out.Write(tableHeader); err != nil {
		return err
	}
	for _, tx := range txs {
		row := tableRow(tx)
		for i, field := range row {
			if tableHeader[i] != "pair_delta_cents" {
				row[i] = csvText(field)
			}
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// Spreadsheet programs may evaluate even correctly quoted CSV fields as formulas.
// JSON preserves the original text for lossless interchange.
func csvText(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) > 0 && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + s
	}
	return s
}
