package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"pdfreader"
)

func main() {
	format := flag.String("format", "table", "table, csv or json")
	out := flag.String("out", "", "new output file (default stdout)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: pdfReader [-format table|csv|json] [-out file] input.pdf")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *format, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(path, format, out string) (err error) {
	if format != "table" && format != "csv" && format != "json" {
		return fmt.Errorf("unknown format %q", format)
	}
	rows, err := pdfreader.ReadFile(path)
	if err != nil {
		return err
	}
	w := os.Stdout
	if out != "" {
		w, err = os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
		if err != nil {
			return err
		}
		defer func() {
			if e := w.Close(); err == nil {
				err = e
			}
		}()
	}
	switch format {
	case "csv":
		// Excel detects UTF-8 reliably when a CSV file starts with a BOM.
		if out != "" {
			if _, err := w.WriteString("\ufeff"); err != nil {
				return err
			}
		}
		return pdfreader.WriteCSV(w, rows)
	case "json":
		return json.NewEncoder(w).Encode(rows)
	default:
		return pdfreader.WriteTable(w, rows)
	}
}
