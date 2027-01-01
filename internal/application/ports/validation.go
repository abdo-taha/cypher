package ports

import "reflect"

// Missing detects both nil interfaces and typed nil implementations.
func Missing(provider any) bool {
	v := reflect.ValueOf(provider)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return v.IsNil()
	default:
		return false
	}
}
