package board

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"
	"unsafe"

	"github.com/ditrytus/acs/internal/eventlog"
)

// A StateDifference says where two states first differ.
type StateDifference struct {
	// Task is the ID of the first task that differs, "" for a difference in
	// the project or in the order of the tasks.
	Task string
	// Field is the path of the first field that differs in Task, such as
	// "Sessions[1].SpawnStatus".
	Field string
	// A and B are the two values, as text.
	A, B string
}

// Error returns the difference in one line.
func (d *StateDifference) Error() string {
	where := d.Field
	if d.Task != "" {
		where = d.Task + " " + d.Field
	}
	return fmt.Sprintf("the states differ at %s: %s and %s", where, d.A, d.B)
}

// DiffStates returns nil when a and b are equal in every field, and a
// [*StateDifference] for the first difference otherwise. It looks at the
// unexported fields too, but not at the raw events of the state and of its
// tasks: a state that was read from a saved file holds none. Two times are equal
// when they are the same instant, and an empty slice or map equals a nil one.
// The tasks are compared in the order of the first state.
func DiffStates(a, b *State) error {
	if !slices.Equal(a.Order, b.Order) {
		return &StateDifference{Field: "Order", A: fmt.Sprint(a.Order), B: fmt.Sprint(b.Order)}
	}
	if len(a.Tasks) != len(b.Tasks) {
		return &StateDifference{Field: "Tasks", A: fmt.Sprint(len(a.Tasks)), B: fmt.Sprint(len(b.Tasks))}
	}
	for _, id := range a.Order {
		ta, tb := a.Tasks[id], b.Tasks[id]
		if ta == nil || tb == nil {
			return &StateDifference{Task: id, Field: "Tasks", A: fmt.Sprint(ta != nil), B: fmt.Sprint(tb != nil)}
		}
		if path, va, vb, same := diffValue(reflect.ValueOf(ta).Elem(), reflect.ValueOf(tb).Elem(), "", skipRaw); !same {
			return &StateDifference{Task: id, Field: strings.TrimPrefix(path, "."), A: va, B: vb}
		}
	}
	pa, pb := reflect.ValueOf(a).Elem(), reflect.ValueOf(b).Elem()
	if path, va, vb, same := diffValue(pa, pb, "", func(p string) bool { return p == ".Tasks" || p == ".Order" || skipRaw(p) }); !same {
		return &StateDifference{Field: strings.TrimPrefix(path, "."), A: va, B: vb}
	}
	return nil
}

// skipRaw reports whether the field at path holds the raw events of a state or
// of a task, or the source that gives them.
func skipRaw(path string) bool { return path == ".events" || path == ".src" }

var (
	timeType  = reflect.TypeFor[time.Time]()
	eventType = reflect.TypeFor[eventlog.Event]()
)

// diffValue compares a and b, two values of one type, and returns the path of
// the first difference, the two values as text, and false. A path that skip
// accepts is not compared. The path of a field starts with ".".
func diffValue(a, b reflect.Value, path string, skip func(string) bool) (string, string, string, bool) {
	a, b = open(a), open(b)
	if a.Type() == timeType {
		ta, tb := a.Interface().(time.Time), b.Interface().(time.Time)
		if !ta.Equal(tb) {
			return path, ta.Format(time.RFC3339Nano), tb.Format(time.RFC3339Nano), false
		}
		return "", "", "", true
	}
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			name := a.Type().Field(i).Name
			// kept caches the decoded data of an event, which Data holds.
			if a.Type() == eventType && name == "kept" {
				continue
			}
			fp := path + "." + name
			if skip(fp) {
				continue
			}
			if p, va, vb, same := diffValue(a.Field(i), b.Field(i), fp, skip); !same {
				return p, va, vb, false
			}
		}
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return path, fmt.Sprintf("%d elements", a.Len()), fmt.Sprintf("%d elements", b.Len()), false
		}
		for i := 0; i < a.Len(); i++ {
			if p, va, vb, same := diffValue(a.Index(i), b.Index(i), fmt.Sprintf("%s[%d]", path, i), skip); !same {
				return p, va, vb, false
			}
		}
	case reflect.Map:
		if a.Len() != b.Len() {
			return path, fmt.Sprintf("%d entries", a.Len()), fmt.Sprintf("%d entries", b.Len()), false
		}
		keys := a.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			return fmt.Sprint(open(keys[i]).Interface()) < fmt.Sprint(open(keys[j]).Interface())
		})
		for _, k := range keys {
			kp := fmt.Sprintf("%s[%v]", path, open(k).Interface())
			vb := b.MapIndex(k)
			if !vb.IsValid() {
				return kp, "present", "missing", false
			}
			if p, va, vb, same := diffValue(copyOf(a.MapIndex(k)), copyOf(vb), kp, skip); !same {
				return p, va, vb, false
			}
		}
	case reflect.Pointer:
		if a.IsNil() != b.IsNil() {
			return path, fmt.Sprint(!a.IsNil()), fmt.Sprint(!b.IsNil()), false
		}
		if !a.IsNil() {
			return diffValue(a.Elem(), b.Elem(), path, skip)
		}
	case reflect.Interface:
		if a.IsNil() != b.IsNil() {
			return path, fmt.Sprint(!a.IsNil()), fmt.Sprint(!b.IsNil()), false
		}
		if !a.IsNil() {
			return diffValue(a.Elem(), b.Elem(), path, skip)
		}
	default:
		if va, vb := a.Interface(), b.Interface(); va != vb {
			return path, fmt.Sprintf("%v", va), fmt.Sprintf("%v", vb), false
		}
	}
	return "", "", "", true
}

// open returns v in a form that Interface accepts, when v came from an
// unexported field of an addressable value.
func open(v reflect.Value) reflect.Value {
	if v.CanInterface() || !v.CanAddr() {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

// copyOf returns an addressable copy of v, which came from a map.
func copyOf(v reflect.Value) reflect.Value {
	c := reflect.New(v.Type()).Elem()
	c.Set(v)
	return c
}
