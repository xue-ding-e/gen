package field

import (
	"reflect"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/utils/tests"
)

func TestOrderedColumnContracts(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	c := clause.Column{Table: "entries", Name: "score", Alias: "total"}
	base := expr{col: c}
	for _, tc := range []struct {
		value Expr
		sql   string
	}{
		{base.Asc(), "? ASC"},
		{base.Desc(), "? DESC"},
	} {
		expected := clause.Expr{SQL: tc.sql, Vars: []interface{}{c}}
		for i, part := range []interface{}{tc.value.RawExpr(), tc.value.BeCond(), tc.value.(AssignExpr).AssignExpr()} {
			if !reflect.DeepEqual(part, expected) {
				t.Errorf("expression %d: got %#v, want %#v", i, part, expected)
			}
		}
		ref := base.setE(expected)
		actual := tc.value.(expr)
		alternatives := [][2]Expr{
			{actual, ref},
			{actual.As("test"), ref.As("test")},
			{actual.WithTable("other"), ref.WithTable("other")},
			{actual.Desc(), ref.Desc()},
			{actual.AddCol(base), ref.AddCol(base)},
			{actual.Count(), ref.Count()},
		}
		for i, pair := range alternatives {
			x, xs := pair[0].BuildWithArgs(db.Statement)
			y, ys := pair[1].BuildWithArgs(db.Statement)
			if x != y || !reflect.DeepEqual(xs, ys) || !reflect.DeepEqual(pair[0].RawExpr(), pair[1].RawExpr()) {
				t.Errorf("composition %d: got %s %v, want %s %v", i, x, xs, y, ys)
			}
		}
	}
	if !reflect.DeepEqual(base.RawExpr(), c) {
		t.Fatal("source column changed")
	}
}

func TestMixedOrderKeepsBindings(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	id := NewInt("entries", "id")
	terms := []Expr{id.Desc(), id.Add(7).Asc()}
	if _, ok := OrderColumns(db.Statement, terms); ok {
		t.Fatal("unexpected simple order")
	}
	s := &gorm.Statement{DB: db}
	terms[0].Build(s)
	if err := s.WriteByte(','); err != nil {
		t.Fatal(err)
	}
	terms[1].Build(s)
	if got := s.SQL.String(); got != "`entries`.`id` DESC,`entries`.`id`+? ASC" || len(s.Vars) != 1 {
		t.Fatalf("unexpected SQL or bindings: %q %v", got, s.Vars)
	}
}
