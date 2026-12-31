package field

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Keep an ordinary column and its direction together until a general SQL
// expression is actually needed. This avoids creating Vars for a plain sort.
type orderedColumn struct {
	column clause.Column
	desc   bool
}

func orderSQL(desc bool) string {
	if desc {
		return "? DESC"
	}
	return "? ASC"
}

func (o orderedColumn) asExpr() clause.Expr {
	return clause.Expr{SQL: orderSQL(o.desc), Vars: []interface{}{o.column}}
}

func (o orderedColumn) Build(builder clause.Builder) {
	o.asExpr().Build(builder)
}

func (e expr) order(desc bool) Expr {
	c := e.col
	if e.e == nil && !c.Raw && c.Name != clause.PrimaryKey && c.Table != clause.CurrentTable {
		return e.setE(orderedColumn{column: c, desc: desc})
	}
	return e.setE(clause.Expr{SQL: orderSQL(desc), Vars: []interface{}{e.RawExpr()}})
}

// Preserve the clause.Expr returned by RawExpr, BeCond and AssignExpr.
func (e expr) expanded() clause.Expression {
	if order, ok := e.e.(orderedColumn); ok {
		return order.asExpr()
	}
	return e.e
}

// OrderColumns renders Asc and Desc on plain columns using the statement's
// quoting rules. More complex expressions require a separate statement.
func OrderColumns(stmt *gorm.Statement, columns []Expr) (string, bool) {
	if len(columns) == 0 {
		return "", false
	}

	// Check the whole list before calling the dialector. A mixed list must
	// run every expression through the original builder exactly once.
	var local [4]orderedColumn
	orders := local[:]
	if len(columns) > len(local) {
		orders = make([]orderedColumn, len(columns))
	}
	for i, column := range columns {
		e, ok := column.(expr)
		if !ok {
			return "", false
		}
		order, ok := e.e.(orderedColumn)
		if !ok {
			return "", false
		}
		orders[i] = order
	}

	var b strings.Builder
	b.Grow(32 * len(columns))
	for i, order := range orders[:len(columns)] {
		if i != 0 {
			b.WriteByte(',')
		}
		quoteColumn(stmt, &b, order.column)
		b.WriteString(orderSQL(order.desc)[1:])
	}
	return b.String(), true
}
