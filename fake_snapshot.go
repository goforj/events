package events

import "reflect"

// snapshotEvent preserves the original Go types and fields omitted by JSON.
// Failed publishes are recorded too, so a codec round trip cannot substitute for copying.
func snapshotEvent(event any) any {
	if event == nil {
		return nil
	}
	return snapshots{}.copy(reflect.ValueOf(event)).Interface()
}

// reference distinguishes overlapping slices of different lengths and typed pointers.
type reference struct {
	typ     reflect.Type
	address uintptr
	length  int
}

// snapshots tracks references for one event, including cycles rejected by the bus.
type snapshots map[reference]reflect.Value

// copy follows exported data fields without invoking application serialization hooks.
func (seen snapshots) copy(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		return seen.copy(v.Elem())
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if v.IsNil() {
			return v
		}
		key := reference{typ: v.Type(), address: v.Pointer()}
		if v.Kind() == reflect.Slice {
			key.length = v.Len()
		}
		if prev, ok := seen[key]; ok {
			return prev
		}
		switch v.Kind() {
		case reflect.Pointer:
			out := reflect.New(v.Type().Elem()).Convert(v.Type())
			seen[key] = out
			out.Elem().Set(seen.copy(v.Elem()))
			return out
		case reflect.Map:
			out := reflect.MakeMapWithSize(v.Type(), v.Len())
			seen[key] = out
			iter := v.MapRange()
			for iter.Next() {
				out.SetMapIndex(iter.Key(), seen.copy(iter.Value()))
			}
			return out
		default:
			out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			seen[key] = out
			seen.copyElements(out, v)
			return out
		}
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		seen.copyElements(out, v)
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := range v.NumField() {
			if out.Field(i).CanSet() {
				out.Field(i).Set(seen.copy(v.Field(i)))
			}
		}
		return out
	default:
		return v
	}
}

// copyElements avoids per-byte reflection for binary payloads.
func (seen snapshots) copyElements(out, v reflect.Value) {
	if v.Type().Elem().Kind() == reflect.Uint8 {
		reflect.Copy(out, v)
		return
	}
	for i := range v.Len() {
		out.Index(i).Set(seen.copy(v.Index(i)))
	}
}
