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

func TestReadQueryGeneratedProjection(t *testing.T) {
	_, q := newSQLiteDB(t)
	u := q.User
	view := gen.NewReadQuery[fixture.User](u.WithContext(context.Background()).
		Select(u.ID, u.Name).Order(u.ID.Asc()).Limit(2), nil)
	page := func(ctx context.Context, after uint) ([]*fixture.User, error) {
		return view.WithContext(ctx).Where(u.ID.Gt(after)).Find()
	}
	ctx := context.Background()
	a, err := page(ctx, 0)
	assertUsers(t, a, err, "alice", "bob")
	b, err := page(ctx, 2)
	assertUsers(t, b, err, "carol")
	if a[0].Age != 0 || a[0].ID != 1 || b[0].ID != 3 {
		t.Fatal("unexpected projection")
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := page(stopped, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled page: %v", err)
	}
	again, err := page(ctx, 1)
	assertUsers(t, again, err, "bob", "carol")
	if _, err := view.Where(u.ID.Eq(99)).Take(); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("empty result: %v", err)
	}
}

func TestReadQueryGeneratedTransaction(t *testing.T) {
	db, q := newSQLiteDB(t)
	ctx := context.Background()
	stop := errors.New("rollback")
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&fixture.User{ID: 1}).Update("name", "temporary").Error; err != nil {
			return err
		}
		users := query.Use(tx).User
		view := gen.NewReadQuery[fixture.User](users.WithContext(ctx), func(*gorm.DB) *gorm.DB {
			t.Fatal("left transaction")
			return nil
		})
		row, err := view.WithContext(ctx).OnPrimary().Where(users.ID.Eq(1)).Take()
		if err != nil {
			return err
		}
		if row.Name != "temporary" {
			t.Error("transactional update not visible")
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	view := gen.NewReadQuery[fixture.User](q.User.WithContext(ctx), nil)
	row, err := view.Where(q.User.ID.Eq(1)).First()
	if err != nil || row.Name != "alice" {
		t.Fatal("rollback did not restore original value", err)
	}
}
