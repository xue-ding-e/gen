package gen

import (
	"context"
	"errors"

	"gorm.io/gen/field"
	"gorm.io/gorm"
)

// ReadRouter holds an immutable routing function. Prepare one router for a
// set of table accessors that share the same routing policy.
type ReadRouter struct {
	primary func(*gorm.DB) *gorm.DB
}

// NewReadRouter stores a routing policy without binding a database.
func NewReadRouter(primary func(*gorm.DB) *gorm.DB) *ReadRouter {
	if primary == nil {
		return nil
	}
	return &ReadRouter{primary: primary}
}

// A Context can contain a non-comparable value. Keep comparisons of read
// handles independent of that value and of the router's closure.
type readContext struct{ ctx context.Context }

// ReadQuery is a read-only view of a Gen query. Keep a clean root for each
// database and start a new chain per operation. A filtered chain belongs to
// its caller. A view created from a transaction must stay in that transaction.
type ReadQuery[T any] struct {
	db      *gorm.DB
	binding *readContext
	router  *ReadRouter
	fresh   bool
}

// NewReadQuery takes a generated DAO or a prepared projection. The caller
// must not modify the source query after sharing the view. The optional
// primary function chooses the write pool. It is never called inside a
// transaction. Without a primary function, OnPrimary returns a query error.
func NewReadQuery[T any](root SubQuery, primary func(*gorm.DB) *gorm.DB) ReadQuery[T] {
	return ReadQueryWithRouter[T](root, NewReadRouter(primary))
}

// ReadQueryWithRouter reuses a prepared router. Calling this accessor on
// the same source and router yields equal roots without allocating a policy.
func ReadQueryWithRouter[T any](root SubQuery, router *ReadRouter) ReadQuery[T] {
	return ReadQuery[T]{db: root.underlyingDB(), router: router, fresh: true}
}

// Defer context binding until the operation needs a statement. Initialized
// gives this operation a private copy, including its clauses and connection.
func (q ReadQuery[T]) start() *gorm.DB {
	if !q.fresh {
		return q.db
	}
	tx := q.db.Session(&gorm.Session{Initialized: true})
	if q.binding != nil {
		tx.Statement.Context = q.binding.ctx
	}
	return tx
}

func (q ReadQuery[T]) next(db *gorm.DB) ReadQuery[T] {
	return ReadQuery[T]{db: db, router: q.router}
}

// WithContext derives a reusable starting point without changing its source.
func (q ReadQuery[T]) WithContext(ctx context.Context) ReadQuery[T] {
	if ctx != nil {
		q.binding = &readContext{ctx: ctx}
	}
	q.fresh = true
	return q
}

// OnPrimary selects the configured primary route, preserving a transaction.
func (q ReadQuery[T]) OnPrimary() ReadQuery[T] {
	if _, ok := q.db.Statement.ConnPool.(gorm.TxCommitter); ok {
		return q
	}
	if q.router != nil && q.router.primary != nil {
		if tx := q.router.primary(q.start()); tx != nil {
			return ReadQuery[T]{db: tx, router: q.router, fresh: true}
		}
	}
	tx := q.db.Session(&gorm.Session{})
	_ = tx.AddError(errors.New("gen: primary read route unavailable"))
	q.db = tx
	return q
}

// Select chooses the projected columns.
func (q ReadQuery[T]) Select(columns ...field.Expr) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.next(d.selectDB(columns))
}

// Where adds filters to the query.
func (q ReadQuery[T]) Where(conds ...Condition) ReadQuery[T] {
	d := DO{db: q.start()}
	next, changed := d.filtered(conds)
	if !changed {
		return q
	}
	return q.next(next.db)
}

// Keep no-op modifiers on their original root.
func (q ReadQuery[T]) derive(d *DO, next Dao) ReadQuery[T] {
	if next == d {
		return q
	}
	return q.next(next.underlyingDB())
}

// Or combines the given filters as an alternative.
func (q ReadQuery[T]) Or(conds ...Condition) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.derive(&d, d.Or(conds...))
}

// Not negates the given filters.
func (q ReadQuery[T]) Not(conds ...Condition) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.derive(&d, d.Not(conds...))
}

// Distinct selects unique results.
func (q ReadQuery[T]) Distinct(columns ...field.Expr) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.derive(&d, d.Distinct(columns...))
}

// Group specifies grouping columns.
func (q ReadQuery[T]) Group(columns ...field.Expr) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.derive(&d, d.Group(columns...))
}

// Having filters groups.
func (q ReadQuery[T]) Having(conds ...Condition) ReadQuery[T] {
	d := DO{db: q.start()}
	return q.derive(&d, d.Having(conds...))
}

// Order sets the result order.
func (q ReadQuery[T]) Order(columns ...field.Expr) ReadQuery[T] {
	if len(columns) == 0 {
		return q
	}
	d := DO{db: q.start()}
	return q.next(d.orderDB(columns))
}

// Limit bounds the number of rows.
func (q ReadQuery[T]) Limit(n int) ReadQuery[T] { return q.next(q.start().Limit(n)) }

// Offset skips the first n rows.
func (q ReadQuery[T]) Offset(n int) ReadQuery[T] { return q.next(q.start().Offset(n)) }

// Count counts the matching rows.
func (q ReadQuery[T]) Count() (int64, error) { return (&DO{db: q.start()}).Count() }

// Scan reads into a caller-provided destination.
func (q ReadQuery[T]) Scan(dest any) error { return q.start().Scan(dest).Error }

// Pluck reads one column into dest.
func (q ReadQuery[T]) Pluck(column field.Expr, dest any) error {
	return (&DO{db: q.start()}).Pluck(column, dest)
}

// Take reads one matching row.
func (q ReadQuery[T]) Take() (*T, error) {
	row := new(T)
	if err := q.start().Take(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// First reads the first row ordered by primary key.
func (q ReadQuery[T]) First() (*T, error) {
	row := new(T)
	if err := q.start().First(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// Find reads the matching rows.
func (q ReadQuery[T]) Find() ([]*T, error) {
	var rows []*T
	err := q.start().Find(&rows).Error
	return rows, err
}
