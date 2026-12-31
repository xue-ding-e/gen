package field

import (
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/utils/tests"
)

func TestColumnOptions(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	c := clause.Column{Table: "entries", Name: "position", Alias: "rank"}
	plain := expr{col: c}
	cases := []struct {
		stored, call []BuildOpt
		want         string
	}{
		{nil, nil, "`position`"},
		{[]BuildOpt{WithTable}, nil, "`entries`.`position`"},
		{nil, []BuildOpt{WithAll}, "`entries`.`position` AS `rank`"},
		{[]BuildOpt{WithAll}, []BuildOpt{WithTable, WithAll}, "`entries`.`position` AS `rank`"},
		{[]BuildOpt{WithoutQuote}, []BuildOpt{WithTable}, "entries.position"},
		{[]BuildOpt{WithAll, WithoutQuote}, []BuildOpt{WithTable}, "entries.position AS rank"},
		{[]BuildOpt{^BuildOpt(0)}, []BuildOpt{WithTable, WithoutQuote, WithoutQuote}, "entries.position"},
	}
	for _, tc := range cases {
		col := plain.appendBuildOpts(tc.stored...)
		if got := col.BuildColumn(db.Statement, tc.call...).String(); got != tc.want {
			t.Errorf("stored %v, explicit %v: %q, want %q", tc.stored, tc.call, got, tc.want)
		}
		if plain.buildOpts != 0 || col.col != c {
			t.Fatal("options changed source column")
		}
	}
	raw := plain.appendBuildOpts(WithoutQuote)
	if _, ok := SelectColumns(db.Statement, []Expr{raw}); ok {
		t.Fatal("raw association entered the quoted projection path")
	}
	if _, ok := SelectColumns(db.Statement, []Expr{plain}); !ok {
		t.Fatal("plain column lost its fast path")
	}
}
