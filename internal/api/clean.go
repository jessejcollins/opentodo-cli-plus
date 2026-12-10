package api

import (
	"reflect"

	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
)

// Clean removes terminal control characters from every string in v, a
// pointer to what was decoded from the server: titles, names, notes and the
// rest are shown in a terminal, and could otherwise steer it. Newlines and
// tabs stay (notes have lines); the store keeps one-line fields on one line.
// Raw JSON (json.RawMessage) is left alone: whoever decodes it cleans it.
func Clean(v any) {
	clean(reflect.ValueOf(v))
}

func clean(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			clean(v.Elem())
		}
	case reflect.Interface:
		if v.IsNil() || !v.CanSet() {
			return
		}
		c := reflect.New(v.Elem().Type()).Elem()
		c.Set(v.Elem())
		clean(c)
		v.Set(c)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				clean(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return // bytes, such as json.RawMessage
		}
		for i := range v.Len() {
			clean(v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() {
			return
		}
		iter := v.MapRange()
		for iter.Next() {
			c := reflect.New(iter.Value().Type()).Elem()
			c.Set(iter.Value())
			clean(c)
			v.SetMapIndex(iter.Key(), c)
		}
	case reflect.String:
		if v.CanSet() {
			if s := safetext.Text(v.String()); s != v.String() {
				v.SetString(s)
			}
		}
	}
}
