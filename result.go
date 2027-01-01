package gen

import (
	"reflect"

	"gorm.io/gorm"
)

// resultModel occupies the same two words as the reflect.Type it replaces.
// A generated binding keeps the original model pointer to distinguish its
// template from an explicit replacement supplied by the caller.
type resultModel interface {
	modelType() reflect.Type
	updateModel(current, value interface{}) interface{}
	newResult() interface{}
	find(*gorm.DB) (interface{}, error)
}

type typedModel[T any] struct{ source *T }

// Copy at execution time. The caller may have supplied a key after binding.
// Generated templates start empty. This is a shallow copy of the struct.
func (m typedModel[T]) updateModel(current, value interface{}) interface{} {
	switch value.(type) {
	case T, *T:
		// Struct updates use their own keys and receive timestamp changes.
		return value
	}
	if m.source == nil || current != m.source {
		return current
	}
	row := *m.source
	return &row
}

func (typedModel[T]) modelType() reflect.Type { return reflect.TypeFor[T]() }
func (typedModel[T]) newResult() interface{}  { return new(T) }
func (typedModel[T]) find(db *gorm.DB) (interface{}, error) {
	var rows []*T
	err := db.Find(&rows).Error
	return rows, err
}

// UseModel lets generated DAOs provide their concrete model type. DO.UseModel
// remains available for code which only knows the model at runtime.
func UseModel[T any](d *DO, model *T) {
	d.useModel(model, typedModel[T]{source: model})
}

type dynamicModel struct {
	typ    reflect.Type
	source interface{}
}

func (m dynamicModel) updateModel(current, value interface{}) interface{} {
	if typ := reflect.TypeOf(value); typ != nil && (typ == m.typ || (typ.Kind() == reflect.Pointer && typ.Elem() == m.typ)) {
		return value
	}
	v := reflect.ValueOf(current)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct || current != m.source {
		return current
	}
	row := reflect.New(m.typ)
	row.Elem().Set(v.Elem())
	return row.Interface()
}

func (m dynamicModel) modelType() reflect.Type { return m.typ }
func (m dynamicModel) newResult() interface{}  { return reflect.New(m.typ).Interface() }
func (m dynamicModel) find(db *gorm.DB) (interface{}, error) {
	rows := reflect.New(reflect.SliceOf(reflect.PointerTo(m.typ)))
	err := db.Find(rows.Interface()).Error
	return rows.Elem().Interface(), err
}
