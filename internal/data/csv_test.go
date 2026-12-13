package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCSVRoundTripAndFormats(t *testing.T) {
	dir := t.TempDir()
	path := FileName(dir, "R_75", 300)
	in := []Candle{
		{Epoch: 600, Open: 1, High: 2, Low: 0.5, Close: 1.5},
		{Epoch: 300, Open: 1, High: 1.2, Low: 0.9, Close: 1},
	}
	if err := SaveCSV(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Epoch != 300 || out[1].Close != 1.5 {
		t.Fatalf("unexpected %+v", out)
	}

	// Header, ISO times, milliseconds and a duplicate row.
	p2 := filepath.Join(dir, "x.csv")
	body := "time,open,high,low,close\n2024-09-01 00:00:00,1,2,0.5,1\n1725148800000,1,2,0.5,1\n2024-09-01T00:05:00Z,1,2,0.5,1.2\n"
	if err := os.WriteFile(p2, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = LoadCSV(p2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Epoch != 1725148800 || out[1].Close != 1.2 {
		t.Fatalf("unexpected %+v", out)
	}
}

func TestRejectsBadOHLC(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.csv")
	os.WriteFile(p, []byte("1,1,0.5,2,1\n"), 0o644)
	if _, err := LoadCSV(p); err == nil {
		t.Fatal("expected error for high < low")
	}
}

func TestMT5Export(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mt5.csv")
	body := "<DATE>\t<TIME>\t<OPEN>\t<HIGH>\t<LOW>\t<CLOSE>\t<TICKVOL>\t<VOL>\t<SPREAD>\n" +
		"2024.09.01\t00:00:00\t100\t101\t99\t100.5\t42\t0\t150\n" +
		"2024.09.01\t00:05:00\t100.5\t102\t100\t101\t40\t0\t150\n"
	os.WriteFile(p, []byte(body), 0o644)
	out, err := LoadCSV(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Epoch != 1725148800 || out[1].Epoch != 1725149100 || out[1].Close != 101 || out[0].Volume != 42 {
		t.Fatalf("unexpected %+v", out)
	}
}
