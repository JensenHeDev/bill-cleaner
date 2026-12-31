//go:build !desktop

package review

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/exporter"
	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
)

//go:embed web/index.html web/app.css web/app.js web/audit.js web/transfers.js web/settlements.js web/home.html web/home.css web/home.js web/desktop.js web/i18n.js web/statement-pdf.mjs web/card-pdf.mjs web/image-import.mjs web/pdfjs
var assets embed.FS

// New takes ownership of a validated report. host is the actual loopback
// listener address, including the assigned port. No user-supplied file paths
// are accepted over HTTP.
func New(host string, report *engine.Report, save func(*engine.Report) error, audit ...LoadAudit) http.Handler {
	return NewSession(host, report, func([]*engine.Entry) error {
		if err := report.Validate(); err != nil {
			return err
		}
		return save(report)
	}, audit...)
}

// NewSession takes a validated report and persists each edit as one batch.
// The queue serializes all writes and rolls back on a failed commit.
func NewSession(host string, report *engine.Report, save func([]*engine.Entry) error, audit ...LoadAudit) http.Handler {
	return Open(report, save).Handler(host, audit...)
}

func (s *Session) Handler(host string, audit ...LoadAudit) http.Handler {
	q := s.q
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", asset("index.html", "text/html"))
	commonAssets(mux)
	mux.HandleFunc("GET /i18n.js", asset("i18n.js", "text/javascript"))
	mux.HandleFunc("GET /api/reviews", q.reviews)
	if len(audit) > 0 {
		mux.HandleFunc("POST /api/reviews/rerun", func(w http.ResponseWriter, r *http.Request) { q.rerun(w, r, audit[0]) })
	}
	mux.HandleFunc("GET /api/reviews/detail/{id}", q.detail)
	mux.HandleFunc("POST /api/reviews", q.update)
	mux.HandleFunc("POST /api/reviews/batch", q.batch)
	mux.HandleFunc("POST /api/reviews/settlements", s.previewSettlements)
	mux.HandleFunc("POST /api/reviews/merchant", func(w http.ResponseWriter, r *http.Request) {
		var d MerchantDecision
		if !decodeDecision(w, r, &d, 4096) {
			return
		}
		if err := q.decideMerchant(d); err != nil {
			decisionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/reviews/contacts", q.contacts)
	mux.HandleFunc("POST /api/reviews/duplicate", q.duplicate)
	mux.HandleFunc("GET /api/reviews/suggestions", q.contactSuggestions)
	mux.HandleFunc("GET /api/export/{format}", q.export)

	return LocalOnly(host, mux)
}

func (s *Session) previewSettlements(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Draft *string `json:"draft"`
		Page  int     `json:"page"`
	}
	if !decodeDecision(w, r, &request, 64<<10) {
		return
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || request.Page < 0 {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	for k := range v {
		if k != "from" && k != "to" {
			http.Error(w, "invalid filter", http.StatusBadRequest)
			return
		}
	}
	result, err := s.settlements(v, request.Draft, max(1, request.Page))
	if err != nil {
		http.Error(w, "invalid date or merchant condition", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// WriteLanguageScript initializes the locale before deferred application
// scripts render any data. Only fixed, trusted script bytes are served.
func WriteLanguageScript(w http.ResponseWriter, language i18n.Language) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	if language == i18n.English {
		_, _ = io.WriteString(w, "document.documentElement.lang = \"en-US\";\n")
	}
	_, _ = w.Write(languageScript)
}

var languageScript, _ = assets.ReadFile("web/i18n.js")

func commonAssets(mux *http.ServeMux) {
	mux.HandleFunc("GET /settlements.js", asset("settlements.js", "text/javascript"))
	mux.HandleFunc("GET /app.css", asset("app.css", "text/css"))
	mux.HandleFunc("GET /audit.js", asset("audit.js", "text/javascript"))
	mux.HandleFunc("GET /app.js", asset("app.js", "text/javascript"))
	mux.HandleFunc("GET /transfers.js", asset("transfers.js", "text/javascript"))
	mux.HandleFunc("GET /desktop.js", asset("desktop.js", "text/javascript"))
}

// RegisterHome installs the embedded import page and shared review assets.
func RegisterHome(mux *http.ServeMux) {
	commonAssets(mux)
	mux.HandleFunc("GET /{$}", asset("home.html", "text/html"))
	mux.HandleFunc("GET /home.css", asset("home.css", "text/css"))
	mux.HandleFunc("GET /home.js", asset("home.js", "text/javascript"))
	mux.HandleFunc("GET /image-import.mjs", asset("image-import.mjs", "text/javascript"))
	mux.HandleFunc("GET /card-pdf.mjs", asset("card-pdf.mjs", "text/javascript"))
	mux.HandleFunc("GET /statement-pdf.mjs", asset("statement-pdf.mjs", "text/javascript"))
	mux.HandleFunc("GET /pdfjs/{file}", pdfResource)
	mux.HandleFunc("GET /pdfjs/cmaps/{file}", pdfResource)
}

// Serve the bundled PDF reader only on demand. Set MIME types explicitly
// because Windows does not always have a system association for .mjs.
func pdfResource(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if name == "" || strings.ContainsAny(name, "/\\") {
		http.NotFound(w, r)
		return
	}
	path := "web/pdfjs/"
	if strings.HasPrefix(r.URL.Path, "/pdfjs/cmaps/") {
		path += "cmaps/"
	}
	f, err := assets.Open(path + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	switch {
	case strings.HasSuffix(name, ".mjs"):
		w.Header().Set("Content-Type", "text/javascript")
	case strings.HasSuffix(name, ".bcmap"):
		w.Header().Set("Content-Type", "application/octet-stream")
	case name == "LICENSE":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	_, _ = io.Copy(w, f)
}

// LocalOnly checks the listener address and browser origin before routing.
func LocalOnly(host string, mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; worker-src 'self'; style-src 'self'; img-src data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Referrer-Policy", "no-referrer")
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		// Browsers omit the default HTTP port from Host and Origin.
		validHost := r.Host == host || (host == "127.0.0.1:80" && r.Host == "127.0.0.1")
		validOrigin := origin == "" || origin == "http://"+host || (host == "127.0.0.1:80" && origin == "http://127.0.0.1")
		if !validHost || !validOrigin ||
			(site != "" && site != "none" && site != "same-origin") {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func asset(name, mediaType string) http.HandlerFunc {
	data, err := assets.ReadFile("web/" + name)
	if err != nil {
		panic(err) // Missing build-time asset.
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", mediaType+"; charset=utf-8")
		_, _ = w.Write(data)
	}
}

func (q *queue) reviews(w http.ResponseWriter, r *http.Request) {
	values, period, err := parsePeriod(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "invalid date range", http.StatusBadRequest)
		return
	}
	f, err := parseFilter(values)
	if err != nil {
		http.Error(w, "invalid review filter", http.StatusBadRequest)
		return
	}
	// The ID index is immutable after newQueue.
	if _, ok := q.byID[f.anchor]; f.anchor != "" && !ok {
		http.Error(w, "unknown comparison", http.StatusBadRequest)
		return
	}
	p := q.query(f, period)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(p)
}

func decodeDecision(w http.ResponseWriter, r *http.Request, d any, limit int64) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if dec.Decode(d) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return false
	}
	return true
}

func (q *queue) update(w http.ResponseWriter, r *http.Request) {
	var d decision
	if !decodeDecision(w, r, &d, 2048) {
		return
	}
	if len(d.ID) != 64 || !d.Category.Valid() || d.Revision <= 0 {
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}
	if err := q.apply(d); err != nil {
		decisionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (q *queue) batch(w http.ResponseWriter, r *http.Request) {
	var d batchDecision
	if !decodeDecision(w, r, &d, 1<<20) {
		return
	}
	n, err := q.applyBatch(d)
	if err != nil {
		decisionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"updated": n})
}

func decisionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errInvalid):
		http.Error(w, "invalid decision", http.StatusBadRequest)
	case errors.Is(err, errConflict):
		http.Error(w, "refresh required", http.StatusConflict)
	default:
		http.Error(w, "cannot save report", http.StatusInternalServerError)
	}
}

func (q *queue) export(w http.ResponseWriter, r *http.Request) {
	_, period, err := parsePeriod(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "invalid date range", http.StatusBadRequest)
		return
	}
	format := r.PathValue("format")
	var name, mediaType string
	switch format {
	case "ledger":
		name, mediaType = "ledger.json", "application/json"
	case "json":
		name, mediaType = "transactions.json", "application/json"
	case "csv":
		name, mediaType = "transactions.csv", "text/csv; charset=utf-8"
	case "xlsx":
		name, mediaType = "transactions.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "beancount":
		name, mediaType = "transactions.bean", "text/plain; charset=utf-8"
	default:
		http.Error(w, "invalid format", http.StatusBadRequest)
		return
	}
	// Copy the selected effective set under the lock, then let the browser
	// download at its own pace without blocking new decisions.
	q.mu.RLock()
	lo, hi := period.indexes(q.report.Entries)
	view := engine.Report{Entries: q.report.Entries[lo:hi]}
	rows := view.Transactions()
	q.mu.RUnlock()
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := exporter.Write(w, format, rows); err != nil {
		// Never signal a successful download of a partial file.
		panic(http.ErrAbortHandler)
	}
}
