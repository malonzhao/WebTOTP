package store

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestTimestampScan(t *testing.T) {
	want := time.Date(2025, 11, 20, 9, 5, 34, 111_000_000, time.UTC)
	wholeSecond := want.Truncate(time.Second)
	berlin := time.FixedZone("CET", 3600)
	tests := []struct {
		name string
		src  any
		want time.Time
	}{
		{"integer milliseconds", int64(1763629534111), want},
		{"sqlite text", "2025-11-20 09:05:34", wholeSecond},
		{"sqlite text with fraction", "2025-11-20 09:05:34.111", want},
		{"rfc3339", "2025-11-20T09:05:34Z", wholeSecond},
		{"rfc3339 with fraction and offset", "2025-11-20T10:05:34.111+01:00", want},
		{"bytes", []byte("2025-11-20 09:05:34.111"), want},
		{"driver time", want.In(berlin), want},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var ts Timestamp
			if err := ts.Scan(tc.src); err != nil {
				t.Fatal(err)
			}
			if !ts.Time.Equal(tc.want) || ts.Time.Location() != time.UTC {
				t.Fatalf("got %v, want %v in UTC", ts.Time, tc.want)
			}
		})
	}
}

func TestTimestampScanRejectsUnknown(t *testing.T) {
	for _, src := range []any{"yesterday", []byte("2025/11/20"), nil, 1.5, true} {
		var ts Timestamp
		if err := ts.Scan(src); err == nil {
			t.Errorf("Scan(%#v) succeeded with %v, want error", src, ts.Time)
		}
	}
}

func TestTimestampValueWritesMilliseconds(t *testing.T) {
	v, err := Timestamp{Time: time.Date(2025, 11, 20, 9, 5, 34, 111_999_999, time.UTC)}.Value()
	if err != nil {
		t.Fatal(err)
	}
	if v != int64(1763629534111) {
		t.Fatalf("Value() = %#v, want int64 1763629534111", v)
	}
}

func TestTimestampScanFromDatabaseColumns(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const id = "cmx69azdq0002y3e9o9acz906"
	tests := []struct {
		stored any
		want   time.Time
	}{
		{int64(1763629534111), time.UnixMilli(1763629534111)},
		{"2025-11-20 09:05:34", time.Date(2025, 11, 20, 9, 5, 34, 0, time.UTC)},
		{"2025-11-20 09:05:34.111", time.UnixMilli(1763629534111)},
		{"2025-11-20T09:05:34.111Z", time.UnixMilli(1763629534111)},
	}
	for _, tc := range tests {
		mustExec(t, db, `UPDATE "platforms" SET "createdAt" = ? WHERE "id" = ?`, tc.stored, id)
		p, err := db.PlatformByID(ctx, id)
		if err != nil {
			t.Fatalf("stored %#v: %v", tc.stored, err)
		}
		if !p.CreatedAt.Equal(tc.want) {
			t.Errorf("stored %#v: got %v, want %v", tc.stored, p.CreatedAt, tc.want)
		}
	}
}

func TestInstantFunctionAcceptsExactlyTheReaderFormats(t *testing.T) {
	db := openFresh(t, nil)
	ctx := context.Background()
	github, err := db.PlatformByName(ctx, "GitHub")
	if err != nil {
		t.Fatal(err)
	}
	cet := time.FixedZone("CET", 3600)
	stored := []string{
		"2025-11-20 09:05:34",
		"2025-11-20 09:05:34.111",
		"2025-11-20T09:05:34.111",
		"2025-11-20T09:05:34Z",
		"2025-11-20T10:05:34.111+01:00",
		"2025-11-20 10:05:34.111+01:00",
		"2025-11-20 09:05:34.111Z",
		"2025-11-20T10:05:34.111+01:00Z",
		"2025-11-20 09:05",
		"2025-11-20T09:05",
		"2025-11-20",
		time.UnixMilli(1763629534111).In(cet).String(),
		time.UnixMilli(1763629534111).UTC().String() + " m=+0.000000001",
		"yesterday",
		"2025/11/20",
		"2025-11-20 25:00:00",
		" 2025-11-20 09:05:34",
		"1763629534111x",
	}
	accepted := 0
	for _, s := range stored {
		mustExec(t, db, `UPDATE "platforms" SET "createdAt" = ? WHERE "id" = ?`, s, github.ID)
		if n := queryInt(t, db, `SELECT count(*) FROM "platforms" WHERE "id" = ? AND typeof("createdAt") = 'text'`, github.ID); n != 1 {
			t.Fatalf("%q is not stored as text", s)
		}
		var instant sql.NullInt64
		if err := db.sql.QueryRowContext(ctx, `SELECT webtotp_instant("createdAt") FROM "platforms" WHERE "id" = ?`, github.ID).Scan(&instant); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		p, readErr := db.PlatformByID(ctx, github.ID)
		switch {
		case readErr != nil && instant.Valid:
			t.Errorf("%q: reader rejects it (%v) but webtotp_instant returns %d", s, readErr, instant.Int64)
		case readErr == nil && !instant.Valid:
			t.Errorf("%q: reader accepts it as %v but webtotp_instant returns NULL", s, p.CreatedAt)
		case readErr == nil && p.CreatedAt.UnixMilli() != instant.Int64:
			t.Errorf("%q: reader gives %d, webtotp_instant gives %d", s, p.CreatedAt.UnixMilli(), instant.Int64)
		case readErr == nil:
			accepted++
		}
	}
	if accepted != 13 {
		t.Fatalf("accepted %d stored texts, want 13", accepted)
	}
}

func TestInstantFunctionValues(t *testing.T) {
	db := openFresh(t, nil)
	tests := []struct {
		arg  any
		want sql.NullFloat64
	}{
		{int64(1763629534111), sql.NullFloat64{Float64: 1763629534111, Valid: true}},
		{1763629534111.5, sql.NullFloat64{Float64: 1763629534111.5, Valid: true}},
		{"2025-11-20 09:05:34.111", sql.NullFloat64{Float64: 1763629534111, Valid: true}},
		{[]byte("2025-11-20 09:05:34.111"), sql.NullFloat64{Float64: 1763629534111, Valid: true}},
		{"yesterday", sql.NullFloat64{}},
		{nil, sql.NullFloat64{}},
	}
	for _, tc := range tests {
		var got sql.NullFloat64
		if err := db.sql.QueryRowContext(context.Background(), `SELECT webtotp_instant(?)`, tc.arg).Scan(&got); err != nil {
			t.Fatalf("webtotp_instant(%#v): %v", tc.arg, err)
		}
		if got != tc.want {
			t.Errorf("webtotp_instant(%#v) = %+v, want %+v", tc.arg, got, tc.want)
		}
	}
}
