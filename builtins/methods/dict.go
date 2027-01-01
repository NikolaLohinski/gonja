package methods

import (
	"maps"
	"slices"
	"sort"

	"github.com/pkg/errors"

	"github.com/nikolalohinski/gonja/v2/exec"
)

var dictMethods = exec.NewMethodSet[map[string]any](map[string]exec.Method[map[string]any]{
	"keys": func(self map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if err := arguments.Take(); err != nil {
			return nil, exec.ErrInvalidCall(err)
		}
		keys := make([]string, 0, len(self))
		for key := range self {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return keys, nil
	},

	"values": func(self map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if err := arguments.Take(); err != nil {
			return nil, exec.ErrInvalidCall(err)
		}
		keys := make([]string, 0, len(self))
		for key := range self {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		values := make([]any, 0, len(keys))
		for _, key := range keys {
			values = append(values, self[key])
		}
		return values, nil
	},

	"items": func(self map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if err := arguments.Take(); err != nil {
			return nil, exec.ErrInvalidCall(err)
		}
		switch selfValue.Interface().(type) {
		case exec.Dict, *exec.Dict:
			pairs := selfValue.Items()
			items := make([]any, len(pairs))
			for i, pair := range pairs {
				items[i] = []any{pair.Key, pair.Value}
			}
			return items, nil
		}

		keys := make([]string, 0, len(self))
		for key := range self {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		items := make([]any, 0, len(keys))
		for _, key := range keys {
			items = append(items, []any{key, self[key]})
		}
		return items, nil
	},

	"get": func(self map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if len(arguments.Args) < 1 || len(arguments.Args) > 2 {
			return nil, exec.ErrInvalidCall(errors.New("get() takes 1 or 2 positional arguments"))
		}
		key := arguments.Args[0].String()
		if val, ok := self[key]; ok {
			return val, nil
		}
		if len(arguments.Args) == 2 {
			return arguments.Args[1].Interface(), nil
		}
		return nil, nil
	},

	"pop": func(_ map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if len(arguments.Args) < 1 || len(arguments.Args) > 2 {
			return nil, exec.ErrInvalidCall(errors.New("pop() takes 1 or 2 positional arguments"))
		}
		dict := mutableDict(selfValue)
		for i, pair := range dict.Pairs {
			if pair.Key.EqualValueTo(arguments.Args[0]) {
				// A new slice, as a loop may be going through the current one
				dict.Pairs = slices.Concat(dict.Pairs[:i], dict.Pairs[i+1:])
				return pair.Value, nil
			}
		}
		if len(arguments.Args) == 2 {
			return arguments.Args[1].Interface(), nil
		}
		return nil, nil
	},

	"setdefault": func(_ map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if len(arguments.Args) < 1 || len(arguments.Args) > 2 {
			return nil, exec.ErrInvalidCall(errors.New("setdefault() takes 1 or 2 positional arguments"))
		}
		dict := mutableDict(selfValue)
		for _, pair := range dict.Pairs {
			if pair.Key.EqualValueTo(arguments.Args[0]) {
				return pair.Value, nil
			}
		}
		value := exec.AsValue(nil)
		if len(arguments.Args) == 2 {
			value = arguments.Args[1]
		}
		dict.Set(arguments.Args[0], value)
		return value, nil
	},

	"update": func(_ map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if len(arguments.Args) > 1 {
			return nil, exec.ErrInvalidCall(errors.New("update() takes at most 1 positional argument"))
		}
		dict := mutableDict(selfValue)
		if len(arguments.Args) == 1 {
			arguments.Args[0].Iterate(func(_, _ int, k, v *exec.Value) bool {
				switch {
				case v != nil:
					dict.Set(k, v)
				case k.IsList() && k.Len() == 2:
					dict.Set(k.Index(0), k.Index(1))
				}
				return true
			}, func() {})
		}
		for _, k := range slices.Sorted(maps.Keys(arguments.KwArgs)) {
			dict.Set(exec.AsValue(k), arguments.KwArgs[k])
		}
		return nil, nil
	},

	"copy": func(self map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if err := arguments.Take(); err != nil {
			return nil, exec.ErrInvalidCall(err)
		}
		clone := make(map[string]any, len(self))
		for k, v := range self {
			clone[k] = v
		}
		return clone, nil
	},

	"clear": func(_ map[string]any, selfValue *exec.Value, arguments *exec.VarArgs) (any, error) {
		if err := arguments.Take(); err != nil {
			return nil, exec.ErrInvalidCall(err)
		}
		mutableDict(selfValue).Pairs = nil
		return nil, nil
	},
})

// mutableDict returns the dict to apply a change to. A Dict, such as a literal in
// the template, is changed in place. Go maps come from the caller and may be in use
// by another template at the same time, so the value is replaced with a copy.
func mutableDict(value *exec.Value) *exec.Dict {
	if dict, ok := value.Interface().(*exec.Dict); ok {
		return dict
	}
	dict := exec.NewDict()
	value.Iterate(func(_, _ int, k, v *exec.Value) bool {
		dict.Pairs = append(dict.Pairs, &exec.Pair{Key: k, Value: v})
		return true
	}, func() {})
	*value = *exec.AsValue(dict)
	return dict
}
