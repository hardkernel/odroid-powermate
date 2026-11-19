// SPDX-FileCopyrightText: 2026 Hardkernel Co., Ltd.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestRecorderWritesFixedWidthTimestamps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rec.csv")
	var r recorder
	if err := r.Start(path); err != nil {
		t.Fatal(err)
	}
	whole := time.Date(2026, 11, 19, 8, 0, 1, 0, time.UTC).UnixMilli()
	for _, ms := range []int64{whole, whole + 100, whole + 520} {
		if err := r.Write(sensorData{TimestampMS: uint64(ms), UptimeMS: 1000}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Stop(); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want a header and 3 samples", len(rows))
	}

	wantDevice := []string{"2026-11-19T08:00:01.000Z", "2026-11-19T08:00:01.100Z", "2026-11-19T08:00:01.520Z"}
	hostPattern := regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{9}Z$`)
	for i, row := range rows[1:] {
		if row[0] != wantDevice[i] {
			t.Errorf("row %d timestamp = %q, want %q", i+1, row[0], wantDevice[i])
		}
		if !hostPattern.MatchString(row[1]) {
			t.Errorf("row %d host_timestamp = %q, want a fixed 9-digit fraction", i+1, row[1])
		}
	}
}
