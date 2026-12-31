package gen

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type queryTraceKey struct{}

type sliceContext struct {
	context.Context
	values []int
}

func TestReadQueryComparableAccessors(t *testing.T) {
	root := readQueryFixture(t)
	other := readQueryFixture(t)
	router := NewReadRouter(func(db *gorm.DB) *gorm.DB { return db })
	view := ReadQueryWithRouter[deleteReturningModel](root, router)
	if n := testing.AllocsPerRun(100, func() {
		if got := ReadQueryWithRouter[deleteReturningModel](root, router); got != view {
			t.Fatal("rebuilt a table accessor")
		}
	}); n != 0 {
		t.Fatalf("warm accessor allocated %v objects", n)
	}
	if ReadQueryWithRouter[deleteReturningModel](other, router) == view {
		t.Fatal("different databases returned the same view")
	}
	copy := view.WithContext(sliceContext{Context: context.Background(), values: []int{1}})
	alias := copy
	if copy != alias || copy == view {
		t.Fatal("unexpected context binding identity")
	}
	if _, err := copy.Take(); err != nil {
		t.Fatal(err)
	}
}

type queryTrace struct {
	query string
	args  []interface{}
}

func readQueryFixture(t *testing.T) *DO {
	t.Helper()
	db, err := gorm.Open(postgresDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Callback().Query().After("gorm:query").Register("test:read_query", func(tx *gorm.DB) {
		if tr, ok := tx.Statement.Context.Value(queryTraceKey{}).(*queryTrace); ok {
			tr.query = tx.Statement.SQL.String()
			tr.args = append([]interface{}(nil), tx.Statement.Vars...)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	var d DO
	d.UseDB(db)
	UseModel(&d, new(deleteReturningModel))
	return &d
}

func TestReadQueryEquivalence(t *testing.T) {
	d := readQueryFixture(t)
	id := field.NewInt64(d.TableName(), "id")
	root := NewReadQuery[deleteReturningModel](d, nil)
	var a, b queryTrace
	left := context.WithValue(context.Background(), queryTraceKey{}, &a)
	right := context.WithValue(context.Background(), queryTraceKey{}, &b)
	_, err := d.WithContext(left).Select(id).Where(id.Gt(3)).Not(id.Eq(12)).Or(id.Eq(1)).Order(id.Desc()).Offset(4).Limit(8).Find()
	if err != nil {
		t.Fatal(err)
	}
	_, err = root.WithContext(right).Select(id).Where(id.Gt(3)).Not(id.Eq(12)).Or(id.Eq(1)).Order(id.Desc()).Offset(4).Limit(8).Find()
	if err != nil {
		t.Fatal(err)
	}
	if a.query == "" || !reflect.DeepEqual(a, b) {
		t.Fatalf("different results: %#v %#v", a, b)
	}
	if _, err := root.Where(Cond(clause.Expr{SQL: "?"})...).Take(); err == nil {
		t.Fatal("expected condition error")
	}
	if _, err := root.Take(); err != nil {
		t.Fatal("error leaked into the root", err)
	}
}

func TestReadQueryPreservesPreparedRoot(t *testing.T) {
	d := readQueryFixture(t)
	id := field.NewInt64(d.TableName(), "id")
	prepared := d.Select(id).Order(id.Desc()).Limit(8)
	root := NewReadQuery[deleteReturningModel](prepared, nil)
	start := root.Where(nil).Or(nil).Not(nil).Group().Having(nil).Order()
	var wg sync.WaitGroup
	for i := int64(1); i <= 8; i++ {
		wg.Add(1)
		go func(i int64) {
			defer wg.Done()
			trace := new(queryTrace)
			ctx := context.WithValue(context.Background(), queryTraceKey{}, trace)
			scoped := start.WithContext(ctx)
			for j := int64(0); j < 10; j++ {
				key := i + j*100
				if _, err := scoped.Where(id.Gt(key)).Find(); err != nil {
					t.Error(err)
					return
				}
				if !reflect.DeepEqual(trace.args, []interface{}{key, 8}) {
					t.Errorf("unexpected parameters: %v", trace.args)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if _, ok := prepared.underlyingDB().Statement.Clauses["WHERE"]; ok {
		t.Fatal("prepared projection was modified")
	}
	if d.db.Error != nil || len(d.db.Statement.Clauses) != 0 {
		t.Fatal("source changed")
	}
}

type pinnedTx struct{ gorm.ConnPool }

func (pinnedTx) Commit() error   { return nil }
func (pinnedTx) Rollback() error { return nil }

func TestReadQueryRoutes(t *testing.T) {
	d := readQueryFixture(t)
	for _, fn := range []func(*gorm.DB) *gorm.DB{nil, func(*gorm.DB) *gorm.DB { return nil }} {
		q := NewReadQuery[deleteReturningModel](d, fn)
		if _, e := q.OnPrimary().First(); e == nil {
			t.Fatal("missing route should fail")
		}
		if _, e := q.First(); e != nil {
			t.Fatal("route error escaped its query", e)
		}
	}
	stop := errors.New("route")
	q := NewReadQuery[deleteReturningModel](d, func(db *gorm.DB) *gorm.DB {
		_ = db.AddError(stop)
		return db
	})
	if _, e := q.OnPrimary().Take(); !errors.Is(e, stop) {
		t.Fatal("primary error", e)
	}
	d.ReplaceConnPool(pinnedTx{})
	called := false
	q = NewReadQuery[deleteReturningModel](d, func(db *gorm.DB) *gorm.DB { called = true; return db })
	next := q.OnPrimary()
	if _, ok := next.start().Statement.ConnPool.(pinnedTx); !ok || called {
		t.Fatal("transaction connection changed")
	}
}

func TestReadQueryNoMutableHandle(t *testing.T) {
	typ := reflect.TypeOf(ReadQuery[deleteReturningModel]{})
	for _, name := range []string{"Update", "Create", "Delete", "Save", "ReplaceDB", "UnderlyingDB", "Clauses", "Scopes"} {
		if _, ok := typ.MethodByName(name); ok {
			t.Fatalf("read query exposed %s", name)
		}
	}
}
