// Package data loads and saves OHLC candles as CSV so simulations can run
// offline and on data from any source.
package data

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Candle is one OHLC bar. Epoch is the bar's open time in Unix seconds.
type Candle struct {
	Epoch  int64
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// FileName returns the cache file name used for a symbol/granularity pair,
// e.g. "cryBTCUSD_300.csv".
func FileName(dir, symbol string, granularity int) string {
	return filepath.Join(dir, fmt.Sprintf("%s_%d.csv", symbol, granularity))
}

// LoadCSV reads candles from a CSV file.
//
// Columns: time,open,high,low,close[,volume]. "time" may be Unix seconds,
// Unix milliseconds, RFC3339, or "2006-01-02 15:04:05" (UTC). A header row is
// optional. Rows are returned sorted by time with duplicates removed.
func LoadCSV(path string) ([]Candle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	if len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe {
		raw = decodeUTF16LE(raw[2:]) // some MT5 builds export UTF-16
	}

	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	r.LazyQuotes = true
	r.Comma = sniffDelimiter(raw)

	var out []Candle
	line := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line+1, err)
		}
		line++
		// MetaTrader exports date and time as separate columns
		// (<DATE> <TIME> <OPEN> ...); merge them into one time field.
		if len(rec) >= 6 && !strings.Contains(rec[0], ":") && strings.Contains(rec[1], ":") {
			rec = append([]string{rec[0] + " " + rec[1]}, rec[2:]...)
		}
		if len(rec) < 5 {
			return nil, fmt.Errorf("%s line %d: need at least 5 columns (time,open,high,low,close)", path, line)
		}
		ts, terr := parseTime(rec[0])
		if terr != nil {
			if line == 1 {
				continue // header row
			}
			return nil, fmt.Errorf("%s line %d: %w", path, line, terr)
		}
		var vals [5]float64
		for i := 1; i <= 4; i++ {
			v, err := strconv.ParseFloat(strings.TrimSpace(rec[i]), 64)
			if err != nil {
				return nil, fmt.Errorf("%s line %d col %d: %w", path, line, i+1, err)
			}
			vals[i] = v
		}
		if len(rec) >= 6 {
			if v, err := strconv.ParseFloat(strings.TrimSpace(rec[5]), 64); err == nil {
				vals[0] = v
			}
		}
		c := Candle{Epoch: ts, Open: vals[1], High: vals[2], Low: vals[3], Close: vals[4], Volume: vals[0]}
		if c.High < c.Low || c.High < c.Open || c.High < c.Close || c.Low > c.Open || c.Low > c.Close {
			return nil, fmt.Errorf("%s line %d: inconsistent OHLC values", path, line)
		}
		out = append(out, c)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Epoch < out[j].Epoch })
	dedup := out[:0]
	for i, c := range out {
		if i > 0 && c.Epoch == out[i-1].Epoch {
			continue
		}
		dedup = append(dedup, c)
	}
	return dedup, nil
}

// SaveCSV writes candles with a header row, using Unix-second timestamps.
func SaveCSV(path string, candles []Candle) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"epoch", "open", "high", "low", "close", "volume"})
	for _, c := range candles {
		_ = w.Write([]string{
			strconv.FormatInt(c.Epoch, 10),
			strconv.FormatFloat(c.Open, 'f', -1, 64),
			strconv.FormatFloat(c.High, 'f', -1, 64),
			strconv.FormatFloat(c.Low, 'f', -1, 64),
			strconv.FormatFloat(c.Close, 'f', -1, 64),
			strconv.FormatFloat(c.Volume, 'f', -1, 64),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func parseTime(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e12 { // milliseconds
			return n / 1000, nil
		}
		return n, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006.01.02 15:04", "2006.01.02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, fmt.Errorf("unrecognised time %q", s)
}

// sniffDelimiter picks tab, semicolon or comma from the first line.
func sniffDelimiter(raw []byte) rune {
	first := raw
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		first = raw[:i]
	}
	switch {
	case bytes.Contains(first, []byte("\t")):
		return '\t'
	case bytes.Contains(first, []byte(";")) && !bytes.Contains(first, []byte(",")):
		return ';'
	}
	return ','
}

func decodeUTF16LE(b []byte) []byte {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return []byte(string(utf16.Decode(u)))
}
