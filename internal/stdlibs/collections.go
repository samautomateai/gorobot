package stdlibs

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

var (
	k    = running.NewKeyword
	fail = running.Fail
)

func init() {
	running.RegisterLibrary("Collections", func(r *running.Runner, args []any) (*running.Library, error) {
		if len(args) > 0 {
			return nil, fail("Library 'Collections' expected 0 arguments, got %d.", len(args))
		}
		return running.NewLibrary("Collections", true, collectionsKeywords()), nil
	})
}

func asList(v any, what string) (*pyexpr.List, error) {
	switch x := v.(type) {
	case *pyexpr.List:
		return x, nil
	case *pyexpr.Dict:
		return pyexpr.NewList(x.Keys()...), nil
	}
	return nil, fail("Expected argument %s to be a list or list-like, got %s instead.", what, typeName(v))
}

func mutableList(v any, what string) (*pyexpr.List, error) {
	l, ok := v.(*pyexpr.List)
	if !ok || l.Tuple {
		return nil, fail("Expected argument %s to be a list, got %s instead.", what, typeName(v))
	}
	return l, nil
}

func asDict(v any, what string) (*pyexpr.Dict, error) {
	d, ok := v.(*pyexpr.Dict)
	if !ok {
		return nil, fail("Expected argument %s to be a dictionary or dictionary-like, got %s instead.", what, typeName(v))
	}
	return d, nil
}

func typeName(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case int64:
		return "integer"
	case float64:
		return "float"
	case bool:
		return "boolean"
	case nil:
		return "None"
	case *pyexpr.Dict:
		return "dictionary"
	}
	return pyexpr.TypeName(v)
}

func toIndex(v any) (int64, error) {
	if n, ok := v.(int64); ok {
		return n, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(pyexpr.Str(v)), 0, 64)
	if err != nil {
		return 0, fail("Cannot convert index '%s' to an integer.", pyexpr.Str(v))
	}
	return n, nil
}

func indexIn(l *pyexpr.List, v any) (int, error) {
	i, err := toIndex(v)
	if err != nil {
		return 0, err
	}
	n := int64(len(l.Items))
	j := i
	if j < 0 {
		j += n
	}
	if j < 0 || j >= n {
		return 0, fail("IndexError: Given index %d is out of the range 0-%d.", i, n-1)
	}
	return int(j), nil
}

// seq2str2 renders [ a | b ] like robot.utils.seq2str2.
func seq2str2(items []any) string {
	if len(items) == 0 {
		return "[ ]"
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = pyexpr.Str(it)
	}
	return "[ " + strings.Join(parts, " | ") + " ]"
}

func defaultMsg(msg any, def string) error {
	if msg != nil {
		return fail("%s", pyexpr.Str(msg))
	}
	return fail("%s", def)
}

func normalized(v any, ignoreCase bool) any {
	if !ignoreCase {
		return v
	}
	switch x := v.(type) {
	case string:
		return strings.ToLower(x)
	case *pyexpr.List:
		out := make([]any, len(x.Items))
		for i, it := range x.Items {
			out[i] = normalized(it, true)
		}
		return &pyexpr.List{Items: out, Tuple: x.Tuple}
	}
	return v
}

func ignoreCaseArg(a *running.Bound) bool { return running.IsTruthy(a.Get("ignore_case")) }

func collectionsKeywords() []*running.LibKeyword {
	return []*running.LibKeyword{
		k("Append To List", "list_, *values", "Adds values to the end of list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			l.Items = append(l.Items, a.VarArgs...)
			return nil, nil
		}),
		k("Insert Into List", "list_, index, value", "Inserts value into list to the given index.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			i, err := toIndex(a.Get("index"))
			if err != nil {
				return nil, err
			}
			_, err = pyexpr.Call(mustAttr(l, "insert"), []any{i, a.Get("value")}, nil)
			return nil, err
		}),
		k("Combine Lists", "*lists", "Combines the given lists together and returns the result.", func(r *running.Runner, a *running.Bound) (any, error) {
			var out []any
			for i, x := range a.VarArgs {
				l, err := asList(x, fmt.Sprintf("lists[%d]", i))
				if err != nil {
					return nil, err
				}
				out = append(out, l.Items...)
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Set List Value", "list_, index, value", "Sets the value of list specified by index to the given value.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			i, err := indexIn(l, a.Get("index"))
			if err != nil {
				return nil, err
			}
			l.Items[i] = a.Get("value")
			return nil, nil
		}),
		k("Remove Values From List", "list_, *values", "Removes all occurrences of given values from list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			var kept []any
			for _, it := range l.Items {
				remove := false
				for _, v := range a.VarArgs {
					if pyexpr.Equal(it, v) {
						remove = true
					}
				}
				if !remove {
					kept = append(kept, it)
				}
			}
			l.Items = kept
			return nil, nil
		}),
		k("Remove From List", "list_, index", "Removes and returns the value specified with an index from list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			i, err := indexIn(l, a.Get("index"))
			if err != nil {
				return nil, err
			}
			v := l.Items[i]
			l.Items = append(l.Items[:i], l.Items[i+1:]...)
			return v, nil
		}),
		k("Remove Duplicates", "list_", "Returns a list without duplicates based on the given list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			var out []any
			for _, it := range l.Items {
				dup := false
				for _, o := range out {
					if pyexpr.Equal(o, it) {
						dup = true
					}
				}
				if !dup {
					out = append(out, it)
				}
			}
			r.Log("INFO", fmt.Sprintf("%d duplicate%s removed.", len(l.Items)-len(out), plural(len(l.Items)-len(out))), false)
			return pyexpr.NewList(out...), nil
		}),
		k("Get From List", "list_, index", "Returns the value specified with an index from list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			i, err := indexIn(l, a.Get("index"))
			if err != nil {
				return nil, err
			}
			return l.Items[i], nil
		}),
		k("Get Slice From List", "list_, start=0, end=None", "Returns a slice of the given list between start and end indexes.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			var lo, hi any
			if s := a.Get("start"); s != nil && pyexpr.Str(s) != "" {
				n, err := toIndex(s)
				if err != nil {
					return nil, err
				}
				lo = n
			}
			if e := a.Get("end"); e != nil && pyexpr.Str(e) != "" {
				n, err := toIndex(e)
				if err != nil {
					return nil, err
				}
				hi = n
			}
			v, err := pyexpr.Slice(pyexpr.NewList(l.Items...), lo, hi, nil)
			return v, err
		}),
		k("Count Values In List", "list_, value, start=0, end=None", "Returns the number of occurrences of the given value in list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			n := int64(0)
			for _, it := range l.Items {
				if pyexpr.Equal(it, a.Get("value")) {
					n++
				}
			}
			return n, nil
		}),
		k("Get Index From List", "list_, value, start=0, end=None", "Returns the index of the first occurrence of the value on the list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			start, _ := toIndex(a.Get("start"))
			for i, it := range l.Items {
				if int64(i) >= start && pyexpr.Equal(it, a.Get("value")) {
					return int64(i), nil
				}
			}
			return int64(-1), nil
		}),
		k("Copy List", "list_, deepcopy=False", "Returns a copy of the given list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			if running.IsTruthy(a.Get("deepcopy")) {
				return deepCopy(l), nil
			}
			return pyexpr.NewList(append([]any{}, l.Items...)...), nil
		}),
		k("Reverse List", "list_", "Reverses the given list in place.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			for i, j := 0, len(l.Items)-1; i < j; i, j = i+1, j-1 {
				l.Items[i], l.Items[j] = l.Items[j], l.Items[i]
			}
			return nil, nil
		}),
		k("Sort List", "list_", "Sorts the given list in place.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := mutableList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			if err := pyexpr.SortValues(l.Items); err != nil {
				return nil, fail("%v", err)
			}
			return nil, nil
		}),
		k("List Should Contain Value", "list_, value, msg=None, ignore_case=False", "Fails if the value is not found from list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			ic := ignoreCaseArg(a)
			if ok, _ := pyexpr.Contains(normalized(l, ic), normalized(a.Get("value"), ic)); !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("%s does not contain value '%s'.", seq2str2(l.Items), pyexpr.Str(a.Get("value"))))
			}
			return nil, nil
		}),
		k("List Should Not Contain Value", "list_, value, msg=None, ignore_case=False", "Fails if the value is found from list.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			ic := ignoreCaseArg(a)
			if ok, _ := pyexpr.Contains(normalized(l, ic), normalized(a.Get("value"), ic)); ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("%s contains value '%s'.", seq2str2(l.Items), pyexpr.Str(a.Get("value"))))
			}
			return nil, nil
		}),
		k("List Should Not Contain Duplicates", "list_, msg=None, ignore_case=False", "Fails if any element in the list is found from it more than once.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			items := normalized(l, ignoreCaseArg(a)).(*pyexpr.List).Items
			var dupes []any
			for i, it := range items {
				count := 0
				seenBefore := false
				for j, o := range items {
					if pyexpr.Equal(o, it) {
						count++
						if j < i {
							seenBefore = true
						}
					}
				}
				if count > 1 && !seenBefore {
					r.Log("INFO", fmt.Sprintf("'%s' found %d times.", pyexpr.Str(l.Items[i]), count), false)
					dupes = append(dupes, l.Items[i])
				}
			}
			if len(dupes) > 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("%s found multiple times.", seq2str(dupes)))
			}
			return nil, nil
		}),
		k("Lists Should Be Equal", "list1, list2, msg=None, values=True, names=None, ignore_order=False, ignore_case=False", "Fails if given lists are unequal.", func(r *running.Runner, a *running.Bound) (any, error) {
			l1, err := asList(a.Get("list1"), "list1")
			if err != nil {
				return nil, err
			}
			l2, err := asList(a.Get("list2"), "list2")
			if err != nil {
				return nil, err
			}
			ic := ignoreCaseArg(a)
			x1 := append([]any{}, normalized(l1, ic).(*pyexpr.List).Items...)
			x2 := append([]any{}, normalized(l2, ic).(*pyexpr.List).Items...)
			if running.IsTruthy(a.Get("ignore_order")) {
				_ = pyexpr.SortValues(x1)
				_ = pyexpr.SortValues(x2)
			}
			if len(x1) != len(x2) {
				return nil, collMsg(a.Get("msg"), a.Get("values"), fmt.Sprintf("Lengths are different: %d != %d", len(x1), len(x2)))
			}
			var diffs []string
			names := map[int64]string{}
			if nd, ok := a.Get("names").(*pyexpr.Dict); ok {
				for _, key := range nd.Keys() {
					v, _ := nd.Get(key)
					if idx, err := toIndex(key); err == nil {
						names[idx] = pyexpr.Str(v)
					}
				}
			} else if nl, ok := a.Get("names").(*pyexpr.List); ok {
				for i, v := range nl.Items {
					names[int64(i)] = pyexpr.Str(v)
				}
			}
			for i := range x1 {
				if !pyexpr.Equal(x1[i], x2[i]) {
					label := fmt.Sprintf("Index %d", i)
					if n, ok := names[int64(i)]; ok {
						label += " (" + n + ")"
					}
					diffs = append(diffs, fmt.Sprintf("%s: %s != %s", label, pyexpr.Str(x1[i]), pyexpr.Str(x2[i])))
				}
			}
			if len(diffs) > 0 {
				return nil, collMsg(a.Get("msg"), a.Get("values"), "Lists are different:\n"+strings.Join(diffs, "\n"))
			}
			return nil, nil
		}),
		k("List Should Contain Sub List", "list1, list2, msg=None, values=True, ignore_case=False", "Fails if not all elements in list2 are found in list1.", func(r *running.Runner, a *running.Bound) (any, error) {
			l1, err := asList(a.Get("list1"), "list1")
			if err != nil {
				return nil, err
			}
			l2, err := asList(a.Get("list2"), "list2")
			if err != nil {
				return nil, err
			}
			ic := ignoreCaseArg(a)
			n1 := normalized(l1, ic)
			var missing []any
			for i, it := range normalized(l2, ic).(*pyexpr.List).Items {
				if ok, _ := pyexpr.Contains(n1, it); !ok {
					missing = append(missing, l2.Items[i])
				}
			}
			if len(missing) > 0 {
				return nil, collMsg(a.Get("msg"), a.Get("values"), "Following values were not found from first list: "+strings.Join(strs(missing), ", "))
			}
			return nil, nil
		}),
		k("Log List", "list_, level=INFO", "Logs the length and contents of the list using given level.", func(r *running.Runner, a *running.Bound) (any, error) {
			l, err := asList(a.Get("list_"), "list_")
			if err != nil {
				return nil, err
			}
			var msg string
			switch len(l.Items) {
			case 0:
				msg = "List is empty."
			case 1:
				msg = "List has one item:\n" + pyexpr.Str(l.Items[0])
			default:
				lines := []string{fmt.Sprintf("List length is %d and it contains following items:", len(l.Items))}
				for i, it := range l.Items {
					lines = append(lines, fmt.Sprintf("%d: %s", i, pyexpr.Str(it)))
				}
				msg = strings.Join(lines, "\n")
			}
			r.Log(a.Str("level"), msg, false)
			return nil, nil
		}),
		k("Convert To List", "item", "Converts the given item to a Python list type.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := pyexpr.Iterate(a.Get("item"))
			if err != nil {
				return nil, fail("TypeError: %s", strings.TrimPrefix(err.Error(), "TypeError: "))
			}
			return pyexpr.NewList(append([]any{}, items...)...), nil
		}),
		k("Convert To Dictionary", "item", "Converts the given item to a Python dict type.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("item"), "item")
			if err != nil {
				return nil, err
			}
			return d.Copy(), nil
		}),
		k("Set To Dictionary", "dictionary, *key_value_pairs, **items", "Adds the given key_value_pairs and items to the dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if len(a.VarArgs)%2 != 0 {
				return nil, fail("Adding data to a dictionary failed. There should be even number of key-value-pairs.")
			}
			for i := 0; i < len(a.VarArgs); i += 2 {
				d.Set(a.VarArgs[i], a.VarArgs[i+1])
			}
			if a.KwArgs != nil {
				for _, key := range a.KwArgs.Keys() {
					v, _ := a.KwArgs.Get(key)
					d.Set(key, v)
				}
			}
			return d, nil
		}),
		k("Remove From Dictionary", "dictionary, *keys", "Removes the given keys from the dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			for _, key := range a.VarArgs {
				if d.Delete(key) {
					r.Log("INFO", fmt.Sprintf("Removed item with key '%s' and value '%s'.", pyexpr.Str(key), "..."), false)
				} else {
					r.Log("INFO", fmt.Sprintf("Key '%s' not found.", pyexpr.Str(key)), false)
				}
			}
			return nil, nil
		}),
		k("Pop From Dictionary", "dictionary, key, default=", "Pops the given key from the dictionary and returns its value.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if v, ok := d.Get(a.Get("key")); ok {
				d.Delete(a.Get("key"))
				return v, nil
			}
			if a.Given("default") {
				return a.Get("default"), nil
			}
			return nil, fail("KeyError: %s", pyexpr.Repr(a.Get("key")))
		}),
		k("Keep In Dictionary", "dictionary, *keys", "Keeps the given keys in the dictionary and removes all other.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			for _, key := range d.Keys() {
				keep := false
				for _, kk := range a.VarArgs {
					if pyexpr.Equal(kk, key) {
						keep = true
					}
				}
				if !keep {
					d.Delete(key)
				}
			}
			return nil, nil
		}),
		k("Copy Dictionary", "dictionary, deepcopy=False", "Returns a copy of the given dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if running.IsTruthy(a.Get("deepcopy")) {
				return deepCopy(d), nil
			}
			return d.Copy(), nil
		}),
		k("Get Dictionary Keys", "dictionary, sort_keys=True", "Returns keys of the given dictionary as a list.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			keys := d.Keys()
			if running.IsTruthy(a.Get("sort_keys")) {
				_ = pyexpr.SortValues(keys)
			}
			return pyexpr.NewList(keys...), nil
		}),
		k("Get Dictionary Values", "dictionary, sort_keys=True", "Returns values of the given dictionary as a list.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			keys := d.Keys()
			if running.IsTruthy(a.Get("sort_keys")) {
				_ = pyexpr.SortValues(keys)
			}
			out := make([]any, len(keys))
			for i, key := range keys {
				out[i], _ = d.Get(key)
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Get Dictionary Items", "dictionary, sort_keys=True", "Returns items of the given dictionary as a list.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			keys := d.Keys()
			if running.IsTruthy(a.Get("sort_keys")) {
				_ = pyexpr.SortValues(keys)
			}
			var out []any
			for _, key := range keys {
				v, _ := d.Get(key)
				out = append(out, key, v)
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Get From Dictionary", "dictionary, key, default=", "Returns a value from the given dictionary based on the given key.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if v, ok := d.Get(a.Get("key")); ok {
				return v, nil
			}
			if a.Given("default") {
				return a.Get("default"), nil
			}
			return nil, fail("Dictionary does not contain key '%s'.", pyexpr.Str(a.Get("key")))
		}),
		k("Dictionary Should Contain Key", "dictionary, key, msg=None, ignore_case=False", "Fails if key is not found from dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if !hasKey(d, a.Get("key"), ignoreCaseArg(a)) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Dictionary does not contain key '%s'.", pyexpr.Str(a.Get("key"))))
			}
			return nil, nil
		}),
		k("Dictionary Should Not Contain Key", "dictionary, key, msg=None, ignore_case=False", "Fails if key is found from dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if hasKey(d, a.Get("key"), ignoreCaseArg(a)) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Dictionary contains key '%s'.", pyexpr.Str(a.Get("key"))))
			}
			return nil, nil
		}),
		k("Dictionary Should Contain Value", "dictionary, value, msg=None, ignore_case=False", "Fails if value is not found from dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if !hasValue(d, a.Get("value"), ignoreCaseArg(a)) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Dictionary does not contain value '%s'.", pyexpr.Str(a.Get("value"))))
			}
			return nil, nil
		}),
		k("Dictionary Should Not Contain Value", "dictionary, value, msg=None, ignore_case=False", "Fails if value is found from dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			if hasValue(d, a.Get("value"), ignoreCaseArg(a)) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Dictionary contains value '%s'.", pyexpr.Str(a.Get("value"))))
			}
			return nil, nil
		}),
		k("Dictionary Should Contain Item", "dictionary, key, value, msg=None, ignore_case=False", "An item of key / value must be found in a dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			v, ok := d.Get(a.Get("key"))
			if !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Dictionary does not contain key '%s'.", pyexpr.Str(a.Get("key"))))
			}
			ic := ignoreCaseArg(a)
			if !pyexpr.Equal(normalized(v, ic), normalized(a.Get("value"), ic)) {
				base := fmt.Sprintf("Value of dictionary key '%s' does not match: %s != %s", pyexpr.Str(a.Get("key")), pyexpr.Str(v), pyexpr.Str(a.Get("value")))
				return nil, defaultMsg(a.Get("msg"), base)
			}
			return nil, nil
		}),
		k("Dictionaries Should Be Equal", "dict1, dict2, msg=None, values=True, ignore_keys=None, ignore_case=False", "Fails if the given dictionaries are not equal.", func(r *running.Runner, a *running.Bound) (any, error) {
			d1, err := asDict(a.Get("dict1"), "dict1")
			if err != nil {
				return nil, err
			}
			d2, err := asDict(a.Get("dict2"), "dict2")
			if err != nil {
				return nil, err
			}
			return nil, compareDicts(d1, d2, a, true)
		}),
		k("Dictionary Should Contain Sub Dictionary", "dict1, dict2, msg=None, values=True, ignore_case=False", "Fails unless all items in dict2 are found from dict1.", func(r *running.Runner, a *running.Bound) (any, error) {
			d1, err := asDict(a.Get("dict1"), "dict1")
			if err != nil {
				return nil, err
			}
			d2, err := asDict(a.Get("dict2"), "dict2")
			if err != nil {
				return nil, err
			}
			return nil, compareDicts(d1, d2, a, false)
		}),
		k("Log Dictionary", "dictionary, level=INFO", "Logs the size and contents of the dictionary using given level.", func(r *running.Runner, a *running.Bound) (any, error) {
			d, err := asDict(a.Get("dictionary"), "dictionary")
			if err != nil {
				return nil, err
			}
			var msg string
			switch d.Len() {
			case 0:
				msg = "Dictionary is empty."
			case 1:
				key := d.Keys()[0]
				v, _ := d.Get(key)
				msg = "Dictionary has one item:\n" + pyexpr.Str(key) + ": " + pyexpr.Str(v)
			default:
				lines := []string{fmt.Sprintf("Dictionary size is %d and it contains following items:", d.Len())}
				for _, key := range d.Keys() {
					v, _ := d.Get(key)
					lines = append(lines, pyexpr.Str(key)+": "+pyexpr.Str(v))
				}
				msg = strings.Join(lines, "\n")
			}
			r.Log(a.Str("level"), msg, false)
			return nil, nil
		}),
		k("Should Contain Match", "list, pattern, msg=None, case_insensitive=False, whitespace_insensitive=False", "Fails if pattern is not found in list.", func(r *running.Runner, a *running.Bound) (any, error) {
			matches, err := getMatches(a)
			if err != nil {
				return nil, err
			}
			if len(matches) == 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("%s does not contain match for pattern '%s'.", seq2str2(mustItems(a.Get("list"))), a.Str("pattern")))
			}
			return nil, nil
		}),
		k("Should Not Contain Match", "list, pattern, msg=None, case_insensitive=False, whitespace_insensitive=False", "Fails if pattern is found in list.", func(r *running.Runner, a *running.Bound) (any, error) {
			matches, err := getMatches(a)
			if err != nil {
				return nil, err
			}
			if len(matches) > 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("%s contains match for pattern '%s'.", seq2str2(mustItems(a.Get("list"))), a.Str("pattern")))
			}
			return nil, nil
		}),
		k("Get Matches", "list, pattern, case_insensitive=False, whitespace_insensitive=False", "Returns a list of matches to pattern in list.", func(r *running.Runner, a *running.Bound) (any, error) {
			m, err := getMatches(a)
			return pyexpr.NewList(m...), err
		}),
		k("Get Match Count", "list, pattern, case_insensitive=False, whitespace_insensitive=False", "Returns the count of matches to pattern in list.", func(r *running.Runner, a *running.Bound) (any, error) {
			m, err := getMatches(a)
			return int64(len(m)), err
		}),
	}
}

func mustAttr(v any, name string) any {
	m, _ := pyexpr.GetAttr(v, name)
	return m
}

func mustItems(v any) []any {
	items, _ := pyexpr.Iterate(v)
	return items
}

func strs(items []any) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = pyexpr.Str(it)
	}
	return out
}

func seq2str(items []any) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = "'" + pyexpr.Str(it) + "'"
	}
	if len(q) <= 1 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func collMsg(msg, values any, base string) error {
	if msg == nil {
		return fail("%s", base)
	}
	if running.IsTruthy(values) {
		return fail("%s: %s", pyexpr.Str(msg), base)
	}
	return fail("%s", pyexpr.Str(msg))
}

func hasKey(d *pyexpr.Dict, key any, ic bool) bool {
	if _, ok := d.Get(key); ok {
		return true
	}
	if !ic {
		return false
	}
	for _, kk := range d.Keys() {
		if pyexpr.Equal(normalized(kk, true), normalized(key, true)) {
			return true
		}
	}
	return false
}

func hasValue(d *pyexpr.Dict, value any, ic bool) bool {
	for _, kk := range d.Keys() {
		v, _ := d.Get(kk)
		if pyexpr.Equal(normalized(v, ic), normalized(value, ic)) {
			return true
		}
	}
	return false
}

func compareDicts(d1, d2 *pyexpr.Dict, a *running.Bound, equal bool) error {
	ic := running.IsTruthy(a.Get("ignore_case"))
	ignore := map[string]bool{}
	if ik, ok := a.Get("ignore_keys").(*pyexpr.List); ok && equal {
		for _, key := range ik.Items {
			ignore[pyexpr.Repr(key)] = true
		}
	}
	keys := func(d *pyexpr.Dict) []any {
		var out []any
		for _, key := range d.Keys() {
			if !ignore[pyexpr.Repr(key)] {
				out = append(out, key)
			}
		}
		return out
	}
	k1, k2 := keys(d1), keys(d2)
	var missing1, missing2 []string
	for _, key := range k2 {
		if !hasKey(d1, key, ic) {
			missing1 = append(missing1, pyexpr.Repr(key))
		}
	}
	if equal {
		for _, key := range k1 {
			if !hasKey(d2, key, ic) {
				missing2 = append(missing2, pyexpr.Repr(key))
			}
		}
	}
	var errs []string
	if len(missing1) > 0 {
		errs = append(errs, "Following keys missing from first dictionary: "+strings.Join(missing1, ", "))
	}
	if len(missing2) > 0 {
		errs = append(errs, "Following keys missing from second dictionary: "+strings.Join(missing2, ", "))
	}
	if len(errs) > 0 {
		return collMsg(a.Get("msg"), a.Get("values"), strings.Join(errs, "\n"))
	}
	var diffs []string
	for _, key := range k2 {
		v1 := getKey(d1, key, ic)
		v2, _ := d2.Get(key)
		if !pyexpr.Equal(normalized(v1, ic), normalized(v2, ic)) {
			diffs = append(diffs, fmt.Sprintf("Key %s: %s != %s", pyexpr.Str(key), pyexpr.Str(v1), pyexpr.Str(v2)))
		}
	}
	if len(diffs) > 0 {
		return collMsg(a.Get("msg"), a.Get("values"), "Following keys have different values:\n"+strings.Join(diffs, "\n"))
	}
	return nil
}

func deepCopy(v any) any {
	switch x := v.(type) {
	case *pyexpr.List:
		out := make([]any, len(x.Items))
		for i, it := range x.Items {
			out[i] = deepCopy(it)
		}
		return &pyexpr.List{Items: out, Tuple: x.Tuple}
	case *pyexpr.Dict:
		d := pyexpr.NewDict()
		for _, key := range x.Keys() {
			val, _ := x.Get(key)
			d.Set(key, deepCopy(val))
		}
		return d
	}
	return v
}

func getMatches(a *running.Bound) ([]any, error) {
	items, err := pyexpr.Iterate(a.Get("list"))
	if err != nil {
		return nil, fail("Expected argument list to be a list or list-like, got %s instead.", typeName(a.Get("list")))
	}
	pattern := a.Str("pattern")
	ci := running.IsTruthy(a.Get("case_insensitive"))
	wi := running.IsTruthy(a.Get("whitespace_insensitive"))
	norm := func(s string) string {
		if ci {
			s = strings.ToLower(s)
		}
		if wi {
			s = strings.Join(strings.Fields(s), "")
		}
		return s
	}
	var out []any
	if strings.HasPrefix(pattern, "regexp=") {
		flags := int64(0)
		if ci {
			flags = 2
		}
		re, err := pyexpr.CompileRegexp(`\A(?:`+pattern[7:]+`)\z`, flags)
		if err != nil {
			return nil, fail("%v", err)
		}
		for _, it := range items {
			if s, ok := it.(string); ok && re.MatchString(s) {
				out = append(out, it)
			}
		}
		return out, nil
	}
	p := norm(strings.TrimPrefix(pattern, "glob="))
	for _, it := range items {
		if s, ok := it.(string); ok && running.GlobMatch(p, norm(s)) {
			out = append(out, it)
		}
	}
	return out, nil
}

func getKey(d *pyexpr.Dict, key any, ic bool) any {
	if v, ok := d.Get(key); ok || !ic {
		return v
	}
	for _, kk := range d.Keys() {
		if pyexpr.Equal(normalized(kk, true), normalized(key, true)) {
			v, _ := d.Get(kk)
			return v
		}
	}
	return nil
}
