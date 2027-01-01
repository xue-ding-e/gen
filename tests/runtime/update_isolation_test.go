package runtime_test

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gen"
	fixture "gorm.io/gen/tests/fixture/model"
	"gorm.io/gen/tests/fixture/query"
	"gorm.io/gorm"
)

func TestGeneratedUpdatesIndependent(t *testing.T) {
	for _, mode := range []string{"map", "columns", "no match"} {
		t.Run(mode, func(t *testing.T) {
			db, q := newSQLiteDB(t)
			u := q.User
			ctx := context.Background()
			update := func(id uint, text string) int64 {
				t.Helper()
				w := u.WithContext(ctx).Where(u.ID.Eq(id))
				values := map[string]interface{}{"id": id, "name": text}
				var r gen.ResultInfo
				var err error
				if mode == "columns" {
					r, err = w.UpdateColumns(values)
				} else {
					r, err = w.Updates(values)
				}
				if err != nil {
					t.Fatal(err)
				}
				return r.RowsAffected
			}
			first, want := uint(1), int64(1)
			if mode == "no match" {
				first, want = 71, 0
			}
			if n := update(first, "changed"); n != want {
				t.Fatalf("first affected %d", n)
			}
			if n := update(2, "second"); n != 1 {
				t.Fatalf("second affected %d", n)
			}
			var row fixture.User
			if err := db.First(&row, 2).Error; err != nil || row.Name != "second" {
				t.Fatalf("stored name %q: %v", row.Name, err)
			}
			if _, err := u.WithContext(ctx).Updates(map[string]interface{}{"name": "missing predicate"}); !errors.Is(err, gorm.ErrMissingWhereClause) {
				t.Fatalf("unexpected global update result: %v", err)
			}
			got, err := u.WithContext(ctx).Where(u.ID.Eq(3)).Take()
			if err != nil || got.Name != "carol" {
				t.Fatalf("unexpected subsequent read: %#v %v", got, err)
			}
		})
	}
}

func TestGeneratedUpdateTransactionReturning(t *testing.T) {
	_, q := newSQLiteDB(t)
	ctx := context.Background()
	abort := errors.New("test rollback")
	err := q.Transaction(func(tx *query.Query) error {
		u := tx.User
		var back fixture.User
		info, err := u.WithContext(ctx).Returning(&back).Where(u.ID.Eq(1)).UpdateColumn(u.Name, "transient")
		if err != nil || info.RowsAffected != 1 || back.ID != 1 || back.Name != "transient" {
			t.Fatalf("returning %#v: %#v %v", back, info, err)
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	r, err := q.User.WithContext(ctx).Where(q.User.ID.Eq(1)).Take()
	if err != nil || r.Name != "alice" {
		t.Fatalf("rollback failed: %#v %v", r, err)
	}
}
