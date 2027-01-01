package gen

import (
	"sync"
	"testing"
	"time"

	"gorm.io/gen/field"
	"gorm.io/gorm"
)

type updateTemplateRow struct {
	ID        int
	Name      string
	UpdatedAt time.Time
	Notes     []string `gorm:"serializer:json"`
}

func newUpdateRoot(t *testing.T, typed bool, source *updateTemplateRow) *DO {
	t.Helper()
	db, err := gorm.Open(postgresDialector{}, &gorm.Config{DryRun: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	var d DO
	d.UseDB(db)
	if typed {
		UseModel(&d, source)
	} else {
		d.UseModel(source)
	}
	return &d
}

func TestUpdateModelDestinations(t *testing.T) {
	for _, mode := range []string{"generated", "dynamic"} {
		t.Run(mode, func(t *testing.T) {
			base := new(updateTemplateRow)
			d := newUpdateRoot(t, mode == "generated", base)
			base.ID = 7
			var received interface{}
			err := d.db.Callback().Update().After("gorm:update").Register("test:check_model", func(tx *gorm.DB) {
				received = tx.Statement.Model
			})
			if err != nil {
				t.Fatal(err)
			}
			name := field.NewString("", "name")
			if _, err := d.Updates(map[string]interface{}{"name": "first"}); err != nil {
				t.Fatal(err)
			}
			row, ok := received.(*updateTemplateRow)
			if !ok || row == base || row.ID != 7 || row.Name != "first" || row.UpdatedAt.IsZero() {
				t.Fatalf("unexpected model %#v", received)
			}
			if base.ID != 7 || base.Name != "" || !base.UpdatedAt.IsZero() {
				t.Fatalf("template changed: %+v", base)
			}
			// A model specified after binding belongs to the caller.
			replaced := &updateTemplateRow{ID: 8}
			other := *d
			other.ReplaceDB(d.db.Model(replaced))
			if _, err := other.Update(name, "explicit"); err != nil || received != replaced || replaced.Name != "explicit" {
				t.Fatalf("explicit model: %+v %v", replaced, err)
			}
			payload := &updateTemplateRow{ID: 9, Name: "payload"}
			if _, err := d.Updates(payload); err != nil || received != payload || payload.UpdatedAt.IsZero() {
				t.Fatalf("struct update: %+v %v", payload, err)
			}
			back := &updateTemplateRow{ID: 10}
			if _, err := d.Returning(back).UpdateColumn(name, "returned"); err != nil || received != back {
				t.Fatalf("returning: %+v %v", received, err)
			}
			if d.db.Statement.Model != base || d.db.Statement.Dest != nil {
				t.Fatal("root changed")
			}
		})
	}
}

func TestGeneratedUpdateModelChoice(t *testing.T) {
	source := &updateTemplateRow{ID: 41}
	model := typedModel[updateTemplateRow]{source: source}
	first := model.updateModel(source, map[string]interface{}{"id": 50}).(*updateTemplateRow)
	first.ID = 50
	source.ID = 7
	second := model.updateModel(source, nil).(*updateTemplateRow)
	if second == first || second == source || second.ID != 7 {
		t.Fatalf("expected the current key in an independent copy: %+v", second)
	}
	payload := updateTemplateRow{ID: 32, Notes: []string{"a"}}
	if v, ok := model.updateModel(source, payload).(updateTemplateRow); !ok || v.ID != 32 {
		t.Fatal("non-comparable struct value was replaced")
	}
	// A value model can contain non-comparable fields. Do not compare
	// arbitrary interface values to detect a registered pointer.
	if v, ok := model.updateModel(payload, nil).(updateTemplateRow); !ok || v.ID != 32 {
		t.Fatal("replacement value model was changed")
	}
}

func BenchmarkUpdateTemplate(b *testing.B) {
	row := &updateTemplateRow{ID: 7}
	for _, tc := range []struct {
		name  string
		model resultModel
	}{
		{"dynamic", dynamicModel{typ: typedModel[updateTemplateRow]{}.modelType(), source: row}},
		{"generated", typedModel[updateTemplateRow]{source: row}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				next := tc.model.updateModel(row, nil).(*updateTemplateRow)
				if next == row || next.ID != row.ID {
					b.Fatal("invalid model copy")
				}
			}
		})
	}
}

func TestUpdateModelConcurrentRoot(t *testing.T) {
	for _, mode := range []string{"generated", "dynamic"} {
		t.Run(mode, func(t *testing.T) {
			base := &updateTemplateRow{ID: 7}
			d := newUpdateRoot(t, mode == "generated", base)
			name := field.NewString("", "name")
			id := field.NewInt("", "id")
			shared := d.Where(id.Eq(7))
			var wg sync.WaitGroup
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					_, err := d.Where(id.Eq(7)).Updates(map[string]interface{}{"id": i + 1, "name": "update"})
					if err != nil {
						t.Error(err)
					}
					if _, err := d.UpdateColumn(name, "col"); err != nil {
						t.Error(err)
					}
					if _, err := d.Update(name, "name"); err != nil {
						t.Error(err)
					}
					if _, err := d.UpdateColumns(map[string]interface{}{"name": "columns"}); err != nil {
						t.Error(err)
					}
					if _, err := d.Where(id.Eq(7)).UpdateColumnSimple(name.Value("col")); err != nil {
						t.Error(err)
					}
					if _, err := shared.UpdateSimple(name.Value("simple")); err != nil {
						t.Error(err)
					}
				}(i)
			}
			wg.Wait()
			if base.ID != 7 || base.Name != "" || !base.UpdatedAt.IsZero() || d.db.Statement.Dest != nil || len(d.db.Statement.Clauses) != 0 {
				t.Fatalf("shared update state changed: %+v", base)
			}
		})
	}
}
