// Package model defines the normalized, CNY-only ledger interchange format.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// China is the default for statement timestamps without an explicit offset.
var China = time.FixedZone("CST", 8*60*60)

type Source string

const (
	WeChat Source = "wechat"
	Alipay Source = "alipay"
	Bank   Source = "bank"
)

// FileAccountPrefix marks a display-only fallback for statements without
// account data. Renaming a file must not change transaction identity.
const FileAccountPrefix = "来源文件："

type Kind string

const (
	Expense  Kind = "expense"
	Income   Kind = "income"
	Transfer Kind = "transfer"
	Refund   Kind = "refund"
)

func (k Kind) Valid() bool {
	return k == Expense || k == Income || k == Transfer || k == Refund
}

type Category string

const (
	Dining        Category = "dining"
	Shopping      Category = "shopping"
	Transport     Category = "transport"
	Housing       Category = "housing"
	Entertainment Category = "entertainment"
	Medical       Category = "medical"
	Social        Category = "social"
	Other         Category = "other"
)

func Categories() []Category {
	return []Category{Dining, Shopping, Transport, Housing, Entertainment, Medical, Social, Other}
}

func (c Category) Valid() bool {
	switch c {
	case Dining, Shopping, Transport, Housing, Entertainment, Medical, Social, Other:
		return true
	}
	return false
}

// AmountCents is a positive magnitude. Only Kind expresses direction.
// Confidence is an integer percentage.
type Transaction struct {
	Note         string    `json:"note,omitempty"`
	Tags         Tags      `json:"tags,omitempty"`
	Time         time.Time `json:"time"`
	Source       Source    `json:"source"`
	Kind         Kind      `json:"kind"`
	AmountCents  int64     `json:"amount_cents"`
	Category     Category  `json:"category"`
	Merchant     string    `json:"merchant,omitempty"`
	Description  string    `json:"description,omitempty"`
	Account      string    `json:"account,omitempty"`
	AccountLabel string    `json:"account_label,omitempty"`
	// Export-only fields. Report entries carry the booking separately.
	PairRole          string `json:"pair_role,omitempty"`
	PairPeer          string `json:"pair_peer,omitempty"`
	PairDeltaCents    int64  `json:"pair_delta_cents,omitempty"`
	Reference         string `json:"reference,omitempty"`
	OriginalReference string `json:"original_reference,omitempty"`
	Statement         string `json:"statement,omitempty"`
	CardTail          string `json:"card_tail,omitempty"`
	Venue             string `json:"venue,omitempty"`
	MerchantReference string `json:"merchant_reference,omitempty"`
	Platform          string `json:"platform,omitempty"`
	Line              int    `json:"line,omitempty"`
	Fingerprint       string `json:"fingerprint"`
	Confidence        int    `json:"confidence"`
}

// ValidAccountLabel validates a user-supplied alias, never a path or a payment instrument.
func ValidAccountLabel(s string) bool {
	return s == "" || (utf8.ValidString(s) && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= 32 &&
		!strings.ContainsAny(s, "/\\:[]") && strings.IndexFunc(s, unicode.IsControl) < 0 && s != "-" && s != "--")
}

func (t Transaction) Validate() error {
	_, offset := t.Time.Zone()
	switch {
	case t.Time.IsZero() || t.Time.Year() < 1 || t.Time.Year() > 9999 || offset <= -86400 || offset >= 86400 || offset%60 != 0:
		return errors.New("invalid transaction time")
	case t.Source != WeChat && t.Source != Alipay && t.Source != Bank:
		return errors.New("invalid source")
	case !t.Kind.Valid():
		return errors.New("invalid kind")
	case t.AmountCents <= 0:
		return errors.New("amount must be positive")
	case !t.Category.Valid():
		return errors.New("invalid category")
	case t.Confidence < 0 || t.Confidence > 100:
		return errors.New("confidence outside 0..100")
	case !ValidAccountLabel(t.AccountLabel):
		return errors.New("invalid account label")
	case t.CardTail != "" && (len(t.CardTail) != 4 || strings.Trim(t.CardTail, "0123456789") != ""):
		return errors.New("invalid card suffix")
	case !t.validPairFields():
		return errors.New("invalid merchant posting")
	case !(Annotation{t.Note, t.Tags}).Valid():
		return errors.New("invalid note or tags")
	case t.Line < 0:
		return errors.New("invalid line number")
	}
	// encoding/json silently replaces invalid UTF-8, which can alias identities.
	for _, field := range []string{t.Merchant, t.Description, t.Account, t.Reference, t.OriginalReference, t.Statement, t.Venue, t.MerchantReference, t.Platform} {
		if !utf8.ValidString(field) {
			return errors.New("invalid UTF-8 in transaction")
		}
	}
	return nil
}

// Normalize runs at ingestion, before classification. Review decisions and
// source file names must never change the identity of an imported record.
func (t *Transaction) Normalize() error {
	if t.PairRole != "" || t.PairPeer != "" || t.PairDeltaCents != 0 {
		return errors.New("merchant postings cannot be stored as source metadata")
	}
	for _, s := range []*string{&t.Merchant, &t.Description, &t.Account, &t.Reference, &t.OriginalReference, &t.Statement, &t.Venue, &t.MerchantReference, &t.Platform} {
		*s = strings.TrimSpace(*s)
		if *s == "/" || *s == "-" {
			*s = ""
		}
	}
	if t.Category == "" {
		t.Category = Other
	}
	if err := t.Validate(); err != nil {
		return err
	}
	// A common statement has a printable ASCII serial, without a platform.
	// Keep the v1 JSON bytes identical while avoiding per-row reflection,
	// temporary string slices and formatted copies of the timestamp.
	if t.AccountLabel == "" && t.Platform == "" && plainSerial(t.Reference) {
		var buf [224]byte
		key := append(buf[:0], `["v1","`...)
		key = append(key, t.Source...)
		key = append(key, `","`...)
		key = append(key, t.Kind...)
		key = append(key, `","`...)
		key = append(key, t.Reference...)
		key = append(key, `","`...)
		key = t.Time.UTC().AppendFormat(key, time.RFC3339Nano)
		key = append(key, `","`...)
		key = strconv.AppendInt(key, t.AmountCents/100, 10)
		key = append(key, '.', byte('0'+t.AmountCents/10%10), byte('0'+t.AmountCents%10))
		if t.Source == Bank && t.CardTail != "" {
			key = append(key, `","card","`...)
			key = append(key, t.CardTail...)
		}
		t.Fingerprint = identity(append(key, '"', ']'))
		return nil
	}
	// Structured encoding avoids ambiguous field separators.
	key := []string{"v1", string(t.Source), string(t.Kind), t.Reference, t.Time.UTC().Format(time.RFC3339Nano), FormatCents(t.AmountCents)}
	// A bank's serial number may be reused across cards. Older reports
	// have no structured suffix and retain their original identity.
	if t.Source == Bank && t.Reference != "" && t.CardTail != "" {
		key = append(key, "card", t.CardTail)
	}
	if t.AccountLabel != "" {
		key = append(key, "account_label", t.AccountLabel)
	}
	if t.Platform != "" {
		key = append(key, "platform", t.Platform)
	}
	if t.Reference == "" {
		account := t.Account
		if strings.HasPrefix(account, FileAccountPrefix) {
			account = ""
		}
		key = append(key, account, t.Merchant, t.Description, t.OriginalReference)
	}
	b, err := json.Marshal(key)
	if err != nil {
		return err
	}
	t.Fingerprint = identity(b)
	return nil
}

const (
	PairPayment = "payment"
	PairReceipt = "receipt"
	PairBenefit = "benefit"
	PairFee     = "fee"
)

func (t Transaction) validPairFields() bool {
	if t.PairRole == "" {
		return t.PairPeer == "" && t.PairDeltaCents == 0
	}
	if len(t.PairPeer) != 64 || strings.Trim(t.PairPeer, "0123456789abcdef") != "" || t.PairPeer == t.Fingerprint ||
		(t.PairDeltaCents == -1 || t.PairDeltaCents == 1) {
		return false
	}
	switch t.PairRole {
	case PairPayment, PairReceipt:
		return t.Kind == Transfer
	case PairBenefit:
		return t.Kind == Income && t.AmountCents == t.PairDeltaCents
	case PairFee:
		return t.Kind == Expense && -t.AmountCents == t.PairDeltaCents
	}
	return false
}

func plainSerial(s string) bool {
	if len(s) == 0 || len(s) > 96 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c < ' ' || c > 126 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			return false
		}
	}
	return true
}

func identity(key []byte) string {
	h := sha256.Sum256(key)
	var encoded [sha256.Size * 2]byte
	hex.Encode(encoded[:], h[:])
	return string(encoded[:])
}
