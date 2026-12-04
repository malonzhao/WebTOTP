package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestPlatformCRUD(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()

			created, err := db.CreatePlatform(ctx, "Notion")
			if err != nil {
				t.Fatal(err)
			}
			if !cuidPattern.MatchString(created.ID) || created.Name != "Notion" ||
				!created.CreatedAt.Equal(clock.Now()) || !created.UpdatedAt.Equal(clock.Now()) {
				t.Fatalf("created = %+v", created)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM "platforms" WHERE "id" = ? AND typeof("createdAt") = 'integer' AND typeof("updatedAt") = 'integer' AND "createdAt" = ?`, created.ID, clock.Now().UnixMilli()); n != 1 {
				t.Fatal("new platform timestamps are not stored as integer milliseconds")
			}

			byID, err := db.PlatformByID(ctx, created.ID)
			if err != nil || !reflect.DeepEqual(byID, created) {
				t.Fatalf("PlatformByID = %+v, %v", byID, err)
			}
			byName, err := db.PlatformByName(ctx, "Notion")
			if err != nil || byName.ID != created.ID {
				t.Fatalf("PlatformByName = %+v, %v", byName, err)
			}
			if _, err := db.PlatformByName(ctx, "notion"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("name lookup must be exact: %v", err)
			}

			if _, err := db.CreatePlatform(ctx, "Notion"); !errors.Is(err, ErrConflict) {
				t.Fatalf("duplicate create: err = %v, want ErrConflict", err)
			}
			if _, err := db.CreatePlatform(ctx, "GitHub"); !errors.Is(err, ErrConflict) {
				t.Fatalf("duplicate seeded name: err = %v, want ErrConflict", err)
			}

			clock.Advance(time.Minute)
			renamed, err := db.RenamePlatform(ctx, created.ID, "Notion 2")
			if err != nil {
				t.Fatal(err)
			}
			if renamed.Name != "Notion 2" || !renamed.UpdatedAt.Equal(clock.Now()) || !renamed.CreatedAt.Equal(created.CreatedAt) {
				t.Fatalf("renamed = %+v", renamed)
			}
			clock.Advance(time.Minute)
			same, err := db.RenamePlatform(ctx, created.ID, "Notion 2")
			if err != nil || !same.UpdatedAt.Equal(clock.Now()) {
				t.Fatalf("rename to same name: %+v, %v", same, err)
			}
			if _, err := db.RenamePlatform(ctx, created.ID, "Google"); !errors.Is(err, ErrConflict) {
				t.Fatalf("rename to existing: err = %v, want ErrConflict", err)
			}
			if p, _ := db.PlatformByID(ctx, created.ID); p.Name != "Notion 2" {
				t.Fatalf("conflicting rename changed the name to %q", p.Name)
			}
			if _, err := db.RenamePlatform(ctx, "cunknown000000000000000000", "X"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("rename unknown: err = %v, want ErrNotFound", err)
			}

			if err := db.DeletePlatform(ctx, created.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.PlatformByID(ctx, created.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted platform still found: %v", err)
			}
			if err := db.DeletePlatform(ctx, created.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("delete twice: err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestPlatformDeleteRefusedWhileBound(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	const github = "cmx69azdq0002y3e9o9acz906"
	if n := queryInt(t, db, `SELECT count(DISTINCT "userId") FROM "user_platforms" WHERE "platformId" = ?`, github); n < 2 {
		t.Fatalf("fixture: GitHub is bound by %d users, want several", n)
	}
	platformsBefore := snapshotTable(t, db, "platforms")
	bindingsBefore := snapshotTable(t, db, "user_platforms")
	if err := db.DeletePlatform(ctx, github); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete a platform with bindings: err = %v, want ErrInUse", err)
	}
	if !reflect.DeepEqual(snapshotTable(t, db, "platforms"), platformsBefore) || !reflect.DeepEqual(snapshotTable(t, db, "user_platforms"), bindingsBefore) {
		t.Fatal("a refused deletion changed platforms or bindings")
	}

	other := insertUser(t, db, clock, "other-owner")
	foreign, err := db.CreatePlatform(ctx, "Bound by another user")
	if err != nil {
		t.Fatal(err)
	}
	b := createBinding(t, db, other, foreign.ID, "only-binding")
	if err := db.DeletePlatform(ctx, foreign.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete a platform bound only by another user: err = %v, want ErrInUse", err)
	}
	if _, err := db.BindingByID(ctx, b.ID); err != nil {
		t.Fatalf("binding of another user after a refused deletion: %v", err)
	}
	if err := db.DeleteBinding(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.DeletePlatform(ctx, foreign.ID); err != nil {
		t.Fatalf("delete the platform once unused: %v", err)
	}
	if _, err := db.PlatformByID(ctx, foreign.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted platform still found: %v", err)
	}

	if err := db.DeletePlatform(ctx, "cunknown000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown: err = %v, want ErrNotFound", err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "user_platforms" WHERE "platformId" NOT IN (SELECT "id" FROM "platforms")`); n != 0 {
		t.Fatalf("%d orphaned bindings", n)
	}
}

func TestPlatformListOrderAndPagination(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openFresh(t, clock)
	ctx := context.Background()

	seeded, _, err := db.ListPlatforms(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	var created []Platform
	for i := range 8 {
		clock.Advance(time.Millisecond)
		p, err := db.CreatePlatform(ctx, fmt.Sprintf("P%02d", i))
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, p)
	}
	clock.Advance(time.Millisecond)
	tieA, err := db.CreatePlatform(ctx, "TieA")
	if err != nil {
		t.Fatal(err)
	}
	tieB, err := db.CreatePlatform(ctx, "TieB")
	if err != nil {
		t.Fatal(err)
	}

	var want []string
	want = append(want, tieA.ID, tieB.ID)
	for i := len(created) - 1; i >= 0; i-- {
		want = append(want, created[i].ID)
	}
	want = append(want, ids(seeded)...)

	all, total, err := db.ListPlatforms(ctx, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 14 || !reflect.DeepEqual(ids(all), want) {
		t.Fatalf("list = %v (total %d), want %v", ids(all), total, want)
	}
	page1, total1, err := db.ListPlatforms(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	page2, total2, err := db.ListPlatforms(ctx, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if total1 != 14 || total2 != 14 || !reflect.DeepEqual(ids(page1), want[:10]) || !reflect.DeepEqual(ids(page2), want[10:]) {
		t.Fatalf("pages = %v / %v", ids(page1), ids(page2))
	}
	beyond, totalBeyond, err := db.ListPlatforms(ctx, 10, 990)
	if err != nil {
		t.Fatal(err)
	}
	if beyond == nil || len(beyond) != 0 || totalBeyond != 14 {
		t.Fatalf("beyond end = %v (total %d), want empty non-nil slice and 14", beyond, totalBeyond)
	}
}

func TestPlatformTextTimestampIsReadable(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const slack = "cmx69b0cd0007y3ecsvdq5n5n"
	mustExec(t, db, `UPDATE "platforms" SET "createdAt" = '2025-11-20 09:05:34' WHERE "id" = ?`, slack)
	p, err := db.PlatformByID(ctx, slack)
	if err != nil {
		t.Fatal(err)
	}
	if !p.CreatedAt.Equal(time.Date(2025, 11, 20, 9, 5, 34, 0, time.UTC)) {
		t.Fatalf("createdAt = %v", p.CreatedAt)
	}
	list, _, err := db.ListPlatforms(ctx, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 12 {
		t.Fatalf("list length %d", len(list))
	}
	b, err := db.BindingByID(ctx, "cmx69b0if000ey3ecr8nojfam")
	if err != nil {
		t.Fatal(err)
	}
	if !b.Platform.CreatedAt.Equal(p.CreatedAt) {
		t.Fatalf("nested platform createdAt = %v", b.Platform.CreatedAt)
	}
}

// insertTextPlatform 用 SQL 直接插入一个 createdAt 与 updatedAt 以文本存储的平台并返回其 id。
func insertTextPlatform(t *testing.T, db *DB, name, createdAt string) string {
	t.Helper()
	id := NewID()
	mustExec(t, db, `INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES (?, ?, ?, ?)`, id, name, createdAt, createdAt)
	if n := queryInt(t, db, `SELECT count(*) FROM "platforms" WHERE "id" = ? AND typeof("createdAt") = 'text'`, id); n != 1 {
		t.Fatalf("platform %q: createdAt %q is not stored as text", name, createdAt)
	}
	return id
}

func TestPlatformListOrdersTextTimestampsByInstant(t *testing.T) {
	base := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: base}
	db := openFresh(t, clock)
	ctx := context.Background()

	seeded, _, err := db.ListPlatforms(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	createAt := func(name string, at time.Time) string {
		clock.Set(at)
		p, err := db.CreatePlatform(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	int1 := createAt("Int1", base.Add(time.Hour))
	int2 := createAt("Int2", base.Add(3*time.Hour))
	int3 := createAt("Int3", base.Add(5*time.Hour))
	textSQL := insertTextPlatform(t, db, "TextSQL", "2027-01-15 02:00:00")
	textGo := insertTextPlatform(t, db, "TextGo", base.Add(4*time.Hour).In(time.FixedZone("CET", 3600)).String())
	textTie := insertTextPlatform(t, db, "TextTie", "2027-01-15 01:00:00.000")
	textRFC := insertTextPlatform(t, db, "TextRFC", "2027-01-14T23:00:00Z")

	want := []string{int3, textGo, int2, textSQL, int1, textTie}
	want = append(want, ids(seeded)...)
	want = append(want, textRFC)

	list, total, err := db.ListPlatforms(ctx, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != len(want) || !reflect.DeepEqual(ids(list), want) {
		t.Fatalf("list = %v (total %d), want %v", ids(list), total, want)
	}
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.After(list[i-1].CreatedAt) {
			t.Fatalf("row %d (%v) is newer than row %d (%v)", i, list[i].CreatedAt, i-1, list[i-1].CreatedAt)
		}
	}
	page, _, err := db.ListPlatforms(ctx, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(page), want[3:6]) {
		t.Fatalf("page = %v, want %v", ids(page), want[3:6])
	}
}
