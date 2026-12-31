//go:build !desktop

package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/exporter"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
)

const version = "0.1.0-dev"

const usage = `bill-cleaner — offline CNY statement cleaner

  bill-cleaner                         Open the local import page
  bill-cleaner ui [-no-open]
  bill-cleaner clean -out REPORT.json [-rules RULES.json] STATEMENT [MORE ...]
  bill-cleaner inspect [-pending] REPORT.json
  bill-cleaner serve [-port 0] REPORT.json
  bill-cleaner export -out FILE [-format json|csv|xlsx|beancount|ledger] REPORT.json
  bill-cleaner --version

Input is detected by content (delimited text, Excel, ODS, HTML, DOCX, JSON,
OFX/QFX or ZIP). For text-based PDF statements use bill-cleaner ui.
Place flags before input files. -o is an alias for -out. JSON is the default
export format. A successful write replaces FILE. Amounts in summaries are cents.
serve listens on 127.0.0.1 only (0 picks a free port) and saves edits to REPORT.
`

func cliMain() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "bill-cleaner:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	return runWithBrowser(args, out, openDesktop)
}

func runWithBrowser(args []string, out io.Writer, open func(string) error) error {
	if len(args) == 1 && (args[0] == "--no-open" || args[0] == "-no-open") {
		args = []string{"ui", "-no-open"}
	}
	if len(args) == 0 {
		args = []string{"ui"}
	}
	cmd := args[0]
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var dest, rulesPath, format string
	var pending bool
	var port int
	writesFile := cmd == "clean" || cmd == "export"
	switch cmd {
	case "--version", "-v":
		_, err := fmt.Fprintln(out, "bill-cleaner", version)
		return err
	case "--help", "-h", "help":
		_, err := io.WriteString(out, usage)
		return err
	case "ui":
		noOpen := flags.Bool("no-open", false, "print the local address without opening a browser")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
			if errors.Is(err, flag.ErrHelp) {
				_, err = io.WriteString(out, usage)
				return err
			}
			return errors.New(usage)
		}
		if *noOpen {
			open = nil
		}
		return desktop(out, open)
	case "clean":
		flags.StringVar(&rulesPath, "rules", "", "JSON rule array")
	case "serve":
		flags.IntVar(&port, "port", 0, "IPv4 loopback port")
	case "inspect":
		flags.BoolVar(&pending, "pending", false, "list pending reviews")
	case "export":
		flags.StringVar(&format, "format", "json", "export format")
	default:
		return errors.New(usage)
	}
	if writesFile {
		flags.StringVar(&dest, "out", "", "output path")
		flags.StringVar(&dest, "o", "", "output path")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err = io.WriteString(out, usage)
			return err
		}
		return errors.New(usage)
	}
	inputs := flags.Args()
	if len(inputs) == 0 || (cmd != "clean" && len(inputs) != 1) || (writesFile && dest == "") {
		return errors.New(usage)
	}

	if cmd == "serve" {
		return serve(inputs[0], port, out)
	}

	var report *engine.Report
	var err error
	if cmd == "clean" {
		report, err = clean(inputs, rulesPath)
	} else {
		report, err = loadReport(inputs[0])
	}
	if err != nil {
		return err
	}
	stats, err := report.Summary()
	if err != nil {
		return err
	}
	if writesFile {
		if rulesPath != "" {
			inputs = append(inputs, rulesPath)
		}
		err = publish(dest, inputs, func(w io.Writer) error {
			if cmd == "clean" {
				return report.WriteJSON(w)
			}
			return exporter.Write(w, format, report.Transactions())
		})
		if err != nil {
			return fmt.Errorf("write output: %w", err)
		}
	}
	if pending {
		return printPending(out, report)
	}
	return json.NewEncoder(out).Encode(stats)
}

func clean(paths []string, rulesPath string) (*engine.Report, error) {
	var rules []engine.Rule
	if rulesPath != "" {
		f, err := os.Open(rulesPath)
		if err != nil {
			return nil, err
		}
		rules, err = engine.ReadRules(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("rules: %w", err)
		}
	}
	// Bound the initial reservation even for very large files. Compressed
	// workbook lengths don't predict their row counts.
	var estimated int64
	for _, path := range paths {
		if strings.EqualFold(filepath.Ext(path), ".csv") {
			if info, err := os.Stat(path); err == nil {
				estimated = min(128<<10, estimated+info.Size()/40)
			}
		}
	}
	rows := make([]model.Transaction, 0, estimated)
	for i, path := range paths {
		err := parser.ParseFile(path, func(t model.Transaction) error {
			rows = append(rows, t)
			return nil
		})
		if err != nil {
			// XML and numeric decoder errors may quote untrusted cell text.
			var syntax *xml.SyntaxError
			if errors.As(err, &syntax) {
				return nil, fmt.Errorf("statement %d: invalid statement XML at line %d", i+1, syntax.Line)
			}
			return nil, fmt.Errorf("statement %d: %w", i+1, err)
		}
	}
	return engine.Clean(rows, rules)
}

// Show only review metadata. Inspect never prints statement text.
func printPending(out io.Writer, report *engine.Report) error {
	type item struct {
		ID         string          `json:"fingerprint"`
		Source     model.Source    `json:"source"`
		Line       int             `json:"line"`
		Category   model.Category  `json:"category"`
		Confidence int             `json:"confidence"`
		Reasons    []engine.Reason `json:"reasons"`
		Excluded   bool            `json:"excluded"`
	}
	items := make([]item, 0)
	for i := range report.Entries {
		e := &report.Entries[i]
		if e.Pending() {
			items = append(items, item{e.Fingerprint, e.Source, e.Line, e.Category, e.Confidence, e.Reasons, e.Excluded()})
		}
	}
	return json.NewEncoder(out).Encode(items)
}
