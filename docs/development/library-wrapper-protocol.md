# Library wrapper protocol

GoRobot runs keyword libraries written in other languages through small
**library wrappers**. The engine (Go) owns all Robot Framework semantics:
argument binding, named-argument detection, type conversion, library scopes,
keyword naming, dynamic library API validation, variable file rules,
listener scopes, error reporting and logging. A wrapper only does what needs
the library's own language:

- import a library and list its keywords with their signatures,
- describe argument types (type hints) in a language-neutral form,
- create instances and call keywords with already converted values,
- run user-provided code such as custom converters and listeners,
- answer questions about foreign objects (length, items, attributes,
  coercion to a standard value).

The Python wrapper (`internal/pybridge/bridge.py`) is the reference
implementation. Future SDK wrappers (milestone M26) implement the same
contract.

## Transport

Newline-delimited JSON over the wrapper's standard input and output. The engine
sends requests (`{"id": 1, "method": "...", ...}`) and the wrapper answers with
`{"id": 1, "result": ..., "logs": [...]}` or `{"id": 1, "error": {...}}`.
While serving a request, the wrapper may send **callbacks**
(`{"callback": "run_keyword", ...}`) and the engine replies with
`{"callback_result": ...}` or `{"callback_error": "..."}`.

## Values

Plain JSON values map directly (string, number, boolean, null). Other values
use tagged objects:

| Tag | Meaning |
| --- | --- |
| `__list__` / `__tuple__` / `__set__` (+`frozen`) | sequences and sets; `oid` keeps identity within one request |
| `__dict__` (+`dot`) | mappings as key/value pairs |
| `__bytes__`, `__bytearray__` | base64 encoded bytes |
| `__bigint__` | integers outside the 64-bit range |
| `__decimal__` | decimal numbers in canonical string form |
| `__path__` (+`pure`) | file system paths |
| `__datetime__`, `__date__`, `__timedelta__` | dates and durations |
| `__enum__` | `[type handle, type name, member name, value, is_int]` |
| `__secret__` | secret values |
| `__ref__` | a foreign object kept by the wrapper, with `repr`, `type`, `kinds` (abstract base classes it implements, including `Iterable`, `IOBase` and `UserString`), `classes` (type identities for isinstance checks), `rftype` (Robot Framework type name) and `strerror` |

## Errors

Exceptions are reported as facts, and the engine formats the message like
Robot Framework's `ErrorDetails` (generic exception names, `*HTML*` prefix):

```json
{"name": "ValueError", "text": "bad value", "suppress_name": false,
 "continuable": false, "fatal": false, "skip": false, "traceback": "..."}
```

## Keyword specifications

The `import` result lists static keywords as `{"name", "method", "spec",
"doc", "robot_tags", "error"}`. `name` is empty unless the library gave one
explicitly; the engine creates the keyword name from `method`
(`printable_name`) and validates `robot_tags`.

A dynamic library (`get_keyword_names` and `run_keyword`) is reported under
`dynamic` with the raw result of every dynamic API call:

```json
{"library": "Lib", "run_keyword": "run_keyword", "named_support": true,
 "names": {"method": "get_keyword_names", "value": ["kw"]},
 "keywords": [{"name": "kw",
               "get_keyword_arguments": {"method": "...", "value": ["a", "b=1"]},
               "get_keyword_tags": {...}, "get_keyword_documentation": {...},
               "get_keyword_types": {...}, "default_types": {...}}]}
```

A call that raised has `error` (an error object) instead of `value`. The
engine validates return values, parses argument specifications and reports
errors exactly like Robot Framework.

Each keyword specification has `positional`, `defaults`, `varargs`, `kwargs`, `named_only`,
`positional_only`, and for conversion:

- `type_info`: `null` (no conversion), `{"kind": "dict", "items": [[name, descriptor]]}`
  or `{"kind": "list", "items": [descriptor | null]}`. The engine validates
  these like Robot Framework (`Type information given to non-existing argument ...`).
- `default_types`: descriptors of the types of default values that are not
  strings or null; the engine applies Robot Framework's default-value based
  conversion rules.

## Type descriptors

```json
{"kind": "int", "name": "int"}
{"kind": "list", "name": "List", "nested": [{"kind": "int", "name": "int"}]}
{"kind": "sequence", "name": "deque", "abc": "MutableSequence", "mutable": true, "class": "1402"}
{"kind": "union", "name": "Union", "nested": [...]}
{"kind": "literal", "name": "Literal", "nested": [{"kind": "literal_value", "name": "'a'", "value": "a"}]}
{"kind": "enum", "name": "Color", "type": "77", "int": false, "members": [["RED", 1]]}
{"kind": "typeddict", "name": "Movie", "items": [["title", {...}]], "required": ["title"]}
{"kind": "custom", "name": "Number", "converter": 0}
{"kind": "recursive", "name": "Tree", "id": "..."}
{"kind": "", "name": "MyClass", "class": "1503"}
{"string": "list[int] | None"}
```

Standard kinds are `any`, `object`, `str`, `bool`, `int`, `float`, `decimal`,
`bytes`, `bytearray`, `datetime`, `date`, `timedelta`, `path`, `none`,
`sequence`, `list`, `tuple`, `mapping`, `dict`, `set`, `frozenset`, `secret`
and `ellipsis`. String hints are parsed by the engine. Aliases add `alias` and
`alias_id`.

## Engine callbacks used by wrappers

- `run_keyword` / `run_keyword_raw`: run a keyword (BuiltIn use from libraries).
- `arguments`: before calling a library initializer, variable file function
  or listener initializer, the wrapper sends its specification (`spec`,
  `kind`, `name`) and the engine replies with bound and converted
  `{"args": [...], "kwargs": [[name, value]]}`.

## Wrapper methods called by the engine

`import`, `copy`, `scope`, `instance`, `call`, `convert` (custom converters:
`{"status": "ok" | "rejected" | "error", "result", "message"}`), `coerce`
(foreign object to `float`, `int`, `str`, `list` or `dict`), `len`,
`getattr`/`setattr`/`getitem`/`setitem` and `evaluate`.

Variable files: `variables` returns `{"yaml": data}` for YAML files,
`{"getter": name, "value": result}` when the file has `get_variables`, or
`{"getter": null, "items": [[name, value]]}` with the public attributes. The
engine checks the result type, arguments and `LIST__`/`DICT__` prefixes.

Listeners: `listener` and `library_listeners` receive `candidates`, the method
names the engine may call, and answer
`{"handle", "name", "has_version", "version", "methods"}` with the candidates
the listener has (library listeners given as strings are returned as
`{"string": "..."}` and imported by the engine). `event` calls method `attr`
with arguments built from `call`: `"payload"` (the value as is), `"name"` (its
`name` item) or `"model"` (one model object built from the payload).
