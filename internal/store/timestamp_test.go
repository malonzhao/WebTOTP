package store

import (
	"context"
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
