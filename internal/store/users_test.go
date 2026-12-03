package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestUserLookups(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()

	alice, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if alice.Username != "alice" || !alice.IsActive || alice.RefreshToken == nil || alice.PasswordHash == "" {
		t.Fatalf("alice = %+v", alice)
	}
	if !alice.CreatedAt.Equal(time.UnixMilli(1796223853548)) || !alice.UpdatedAt.Equal(time.UnixMilli(1796223855501)) {
		t.Fatalf("alice timestamps = %v / %v", alice.CreatedAt, alice.UpdatedAt)
	}
	carol, err := db.UserByUsername(ctx, "carol")
	if err != nil {
		t.Fatal(err)
	}
	if carol.IsActive {
		t.Fatalf("carol must be inactive: %+v", carol)
	}
	bob, err := db.UserByUsername(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if bob.RefreshToken != nil {
		t.Fatalf("bob refresh token = %q, want nil", *bob.RefreshToken)
	}
	if _, err := db.UserByID(ctx, "cunknown000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
	if _, err := db.UserByUsername(ctx, "ALICE"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("username lookup must be exact: err = %v", err)
	}
}

func TestUserUpdatesBumpUpdatedAt(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			token := "refresh-token"
			steps := []struct {
				name  string
				apply func() error
				check func(User) bool
			}{
				{"set refresh token", func() error { return db.SetRefreshToken(ctx, admin.ID, &token) },
					func(u User) bool { return u.RefreshToken != nil && *u.RefreshToken == token }},
				{"clear refresh token", func() error { return db.SetRefreshToken(ctx, admin.ID, nil) },
					func(u User) bool { return u.RefreshToken == nil }},
				{"update password", func() error { return db.UpdatePassword(ctx, admin.ID, "new-hash") },
					func(u User) bool { return u.PasswordHash == "new-hash" }},
				{"update username", func() error {
					u, err := db.UpdateUsername(ctx, admin.ID, "root")
					if err == nil && (u.Username != "root" || !u.UpdatedAt.Equal(clock.Now())) {
						return errors.New("returned user does not reflect the update")
					}
					return err
				}, func(u User) bool { return u.Username == "root" }},
			}
			for _, step := range steps {
				clock.Advance(time.Minute)
				if err := step.apply(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				u, err := db.UserByID(ctx, admin.ID)
				if err != nil {
					t.Fatal(err)
				}
				if !step.check(u) {
					t.Errorf("%s: user = %+v", step.name, u)
				}
				if !u.UpdatedAt.Equal(clock.Now()) {
					t.Errorf("%s: updatedAt = %v, want %v", step.name, u.UpdatedAt, clock.Now())
				}
				if !u.CreatedAt.Equal(admin.CreatedAt) {
					t.Errorf("%s: createdAt changed from %v to %v", step.name, admin.CreatedAt, u.CreatedAt)
				}
				if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "id" = ? AND typeof("updatedAt") = 'integer' AND typeof("createdAt") = 'integer' AND typeof("isActive") = 'integer'`, admin.ID); n != 1 {
					t.Errorf("%s: stored types are not integer", step.name)
				}
			}
		})
	}
}

func TestUserUpdatesUnknownAndConflict(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const unknown = "cunknown000000000000000000"
	token := "x"
	for name, err := range map[string]error{
		"set refresh token": db.SetRefreshToken(ctx, unknown, &token),
		"update password":   db.UpdatePassword(ctx, unknown, "h"),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s on unknown user: err = %v", name, err)
		}
	}
	if _, err := db.UpdateUsername(ctx, unknown, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("update username on unknown user: err = %v", err)
	}

	before := snapshotTable(t, db, "users")
	if _, err := db.UpdateUsername(ctx, legacyAdminID, "alice"); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename to taken username: err = %v, want ErrConflict", err)
	}
	if after := snapshotTable(t, db, "users"); len(after) != len(before) || after[0] != before[0] {
		t.Fatal("conflicting rename changed the user")
	}
	if u, err := db.UpdateUsername(ctx, legacyAdminID, "admin"); err != nil || u.Username != "admin" {
		t.Fatalf("rename to own name: %+v, %v", u, err)
	}
}

func TestReplaceRefreshToken(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	alice, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if alice.RefreshToken == nil {
		t.Fatal("legacy alice has no refresh token")
	}
	current := *alice.RefreshToken
	bob, err := db.UserByUsername(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}

	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	for name, tc := range map[string]struct{ id, current string }{
		"stale token":        {legacyAliceID, current + "x"},
		"other user":         {legacyAdminID, current},
		"unknown user":       {"cunknown000000000000000000", current},
		"null stored, empty": {bob.ID, ""},
		"null stored, token": {bob.ID, current},
	} {
		ok, err := db.ReplaceRefreshToken(ctx, tc.id, tc.current, "next-token")
		if err != nil || ok {
			t.Errorf("%s: ReplaceRefreshToken = %v, %v; want false, nil", name, ok, err)
		}
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a missed replacement changed the users table:\n%v\n%v", before, after)
	}

	ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, current, "next-token")
	if err != nil || !ok {
		t.Fatalf("ReplaceRefreshToken = %v, %v; want true, nil", ok, err)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if u.RefreshToken == nil || *u.RefreshToken != "next-token" {
		t.Fatalf("refresh token = %v", u.RefreshToken)
	}
	if !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("updatedAt = %v, want %v", u.UpdatedAt, clock.Now())
	}
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, current, "again"); err != nil || ok {
		t.Fatalf("second replacement with the old token = %v, %v; want false, nil", ok, err)
	}

	clock.Advance(time.Minute)
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, "next-token", "next-token"); err != nil || !ok {
		t.Fatalf("replacement with an identical token = %v, %v; want true, nil", ok, err)
	}
	if u, err := db.UserByID(ctx, legacyAliceID); err != nil || !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("identical replacement: updatedAt = %v, %v", u.UpdatedAt, err)
	}
}
