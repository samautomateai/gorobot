"""Robot Framework compatible argument conversion for Python keywords.

A port of Robot Framework's ``robot.running.arguments`` type information and
type converters (Apache License 2.0) used by the GoRobot Python keyword
provider. Robot Framework itself is not required.
"""
import ast
import collections
import collections.abc
import datetime
import decimal
import enum
import numbers
import os
import pathlib
import sys
import time
import typing

try:
    from types import UnionType
except ImportError:  # Python < 3.10
    UnionType = typing.Union
try:
    from typing import TypeAliasType
except ImportError:  # Python < 3.12
    TypeAliasType = type("TypeAliasType", (), {})
try:
    from typing import NoDefault
except ImportError:  # Python < 3.13
    NoDefault = None


class RecursiveAlias:

    def __init__(self, name):
        self.name = name
        self.value = None


def resolve_type_alias(alias, context=None):
    """robot.running.arguments.typealiasresolver.resolve_type_alias."""
    if context is None:
        context = {}
    if isinstance(alias, list):
        return [resolve_type_alias(a, context) for a in alias]
    aid = id(alias)
    if aid in context:
        return context[aid]
    if isinstance(alias, TypeAliasType):
        context[aid] = recursive = RecursiveAlias(alias.__name__)
    else:
        recursive = None
    origin = typing.get_origin(alias)
    if origin:
        value = _resolve_generic(origin, typing.get_args(alias), context)
    else:
        value = _resolve_alias(alias, context)
    if recursive:
        recursive.value = value
    context[aid] = value
    return value


def _resolve_alias(alias, context):
    value = _get_alias_value(alias)
    origin = typing.get_origin(value)
    if origin:
        origin = typing.Union if origin is UnionType else origin
        args = tuple(resolve_type_alias(a, context) for a in typing.get_args(value))
        return origin[args]
    return value


def _get_alias_value(alias):
    seen = set()
    while isinstance(alias, TypeAliasType):
        try:
            value = alias.__value__
            vid = id(value)
            if vid in seen:
                raise ValueError("Invalid recursion.")
        except Exception as err:
            raise ValueError(f"Resolving type alias '{alias}' failed: {err}") from None
        else:
            seen.add(vid)
            alias = value
    return alias


def _resolve_generic(alias, args, context):
    value = resolve_type_alias(alias, context)
    origin = typing.get_origin(value)
    if origin:
        type_vars = _get_type_var_mapping(value.__parameters__, args)
        args = [_resolve_type_var(arg, type_vars) for arg in typing.get_args(value)]
        return _resolve_generic(origin, args, context)
    if isinstance(alias, TypeAliasType):
        type_vars = _get_type_var_mapping(alias.__parameters__, args)
        return _resolve_type_var(value, type_vars)
    args = tuple(resolve_type_alias(a, context) for a in args)
    if origin is None and value is UnionType:
        value = typing.Union
    return value[args]


def _get_type_var_mapping(type_vars, values):
    mapping = dict(zip(type_vars, values))
    if len(type_vars) > len(values) and NoDefault is not None:
        for var in type_vars:
            if var not in mapping and getattr(var, "__default__", NoDefault) is not NoDefault:
                mapping[var] = var.__default__
    return mapping


def _resolve_type_var(arg, type_vars):
    if isinstance(arg, typing.TypeVar):
        try:
            return type_vars[arg]
        except KeyError:
            raise ValueError(f"Type variable '{arg.__name__}' has not value.")
    if isinstance(arg, list):
        return [_resolve_type_var(a, type_vars) for a in arg]
    origin = typing.get_origin(arg)
    if origin:
        args = tuple(_resolve_type_var(a, type_vars) for a in typing.get_args(arg))
        origin = typing.Union if origin is UnionType else origin
        return origin[args]
    return arg

NoneType = type(None)


class _NotSet:
    def __repr__(self):
        return "NOT_SET"


NOT_SET = _NotSet()

TRUE_STRINGS = {"True", "1", "Yes", "On"}
FALSE_STRINGS = {"False", "0", "None", "", "No", "Off"}


class DataError(Exception):
    """Invalid type information."""


def set_languages(true_strings, false_strings):
    TRUE_STRINGS.clear()
    TRUE_STRINGS.update(s.title() for s in true_strings)
    FALSE_STRINGS.clear()
    FALSE_STRINGS.update(s.title() for s in false_strings)


# --- robot.utils helpers -----------------------------------------------------

def type_name(item, capitalize=False):
    item = typing.get_origin(item) or item
    if isinstance(item, typing._SpecialForm):
        name = item.__name__ if hasattr(item, "__name__") else item._name
    else:
        typ = item if isinstance(item, type) else type(item)
        if issubclass(typ, __import__("io").IOBase):
            name = "file"
        else:
            named = {str: "string", bool: "boolean", int: "integer", NoneType: "None",
                     dict: "dictionary", UnionType: "Union"}
            name = named.get(typ, typ.__name__.strip("_"))
    return name.capitalize() if capitalize and name.islower() else name


def _get_type_name(typ):
    try:
        return typ.__name__
    except AttributeError:
        if getattr(typ, "__module__", None) in ("typing", "typing_extensions"):
            name = getattr(typ, "_name", None)
            if name:
                return name
            origin = typing.get_origin(typ)
            if origin:
                return _get_type_name(origin)
        return str(typ)


def type_repr(typ, nested=True):
    if typ is NoneType:
        return "None"
    if typ is Ellipsis:
        return "..."
    if typing.get_origin(typ) in (typing.Union, UnionType):
        return " | ".join(type_repr(a) for a in typing.get_args(typ)) if nested else "Union"
    name = _get_type_name(typ)
    if nested:
        args = [repr(a) if isinstance(a, str) else type_repr(a) for a in typing.get_args(typ)]
        if args:
            return f"{name}[{', '.join(args)}]"
    return name


def safe_str(item):
    try:
        return str(item)
    except Exception as err:
        return f"<Unrepresentable object {type(item).__name__}. Error: {get_error_message(err)}>"


def seq2str(sequence, quote="'", sep=", ", lastsep=" and "):
    sequence = [f"{quote}{safe_str(item)}{quote}" for item in sequence]
    if not sequence:
        return ""
    if len(sequence) == 1:
        return sequence[0]
    return sep.join(sequence[:-1]) + lastsep + sequence[-1]


def plural(item):
    count = item if isinstance(item, int) else len(item)
    return "" if count in (1, -1) else "s"


def normalize(string, ignore=()):
    string = "".join(string.split()).casefold()
    for ign in ignore:
        string = string.replace(ign.casefold(), "")
    return string


def eq(str1, str2, ignore=()):
    return normalize(str1, ignore) == normalize(str2, ignore)


def is_dict_like(item):
    try:
        return isinstance(item, collections.abc.Mapping)
    except AttributeError:
        return False


def is_list_like(item):
    try:
        if isinstance(item, (str, bytes, bytearray, collections.UserString, __import__("io").IOBase)):
            return False
    except AttributeError:
        return False
    return isinstance(item, collections.abc.Iterable)


def get_error_message(error):
    name = type(error).__name__
    message = safe_str(error)
    if name in ("AssertionError", "AssertionFailedError", "Exception", "Error", "RuntimeError",
                "RuntimeException") or getattr(error, "ROBOT_SUPPRESS_NAME", False):
        return message or name
    return f"{name}: {message}" if message else name


typeddict_types = (type(typing.TypedDict("Dummy", {})),)
try:
    from typing_extensions import TypedDict as _ExtTypedDict
    typeddict_types += (type(_ExtTypedDict("Dummy", {})),)
except ImportError:
    pass


class Secret:
    """Stand-in for ``robot.api.types.Secret`` when Robot Framework is not installed."""

    def __init__(self, value):
        self.value = value

    def __str__(self):
        return "<secret>"

    def __repr__(self):
        return f"{type(self).__name__}(value=<secret>)"


class KeywordName(str):
    """Name of a keyword executed by another keyword."""


class KeywordArgument:
    """Argument of a keyword executed by another keyword."""


def _is_secret_type(typ):
    return isinstance(typ, type) and typ.__name__ == "Secret" and (
        typ is Secret or "robot" in getattr(typ, "__module__", ""))


# --- DateTime conversions ------------------------------------------------------

def _timestr_to_secs(value):
    if isinstance(value, datetime.timedelta):
        return value.total_seconds()
    if isinstance(value, (int, float)):
        return float(value)
    if isinstance(value, str):
        try:
            return float(value)
        except ValueError:
            pass
        secs = _timer_to_secs(value)
        if secs is None:
            secs = _time_string_to_secs(value)
        if secs is not None:
            return secs
    raise ValueError(f"Invalid time string '{value}'.")


def _timer_to_secs(value):
    import re
    match = re.match(r"^([+-])?(\d+:)?(\d+):(\d+)(\.\d+)?$", value)
    if not match:
        return None
    prefix, hours, minutes, seconds, millis = match.groups()
    secs = float(minutes) * 60 + float(seconds)
    if hours:
        secs += float(hours[:-1]) * 60 * 60
    if millis:
        secs += float(millis[1:]) / 10 ** len(millis[1:])
    return -secs if prefix == "-" else secs


def _time_string_to_secs(value):
    value = normalize(value)
    if not value:
        return None
    seen = []
    for spec, aliases in [("n", ["nanosecond", "ns"]), ("u", ["microsecond", "us", "μs"]),
                          ("M", ["millisecond", "millisec", "millis", "msec", "ms"]),
                          ("s", ["second", "sec"]), ("m", ["minute", "min"]), ("h", ["hour"]),
                          ("d", ["day"]), ("w", ["week"])]:
        for alias in [a + "s" for a in aliases if not a.endswith("s")] + aliases:
            value = value.replace(alias, spec)
        if spec in value:
            seen.append(spec)
    if any(value.count(spec) > 1 for spec in seen):
        return None
    sign = 1
    if value[0] == "-":
        sign, value = -1, value[1:]
    parts = dict.fromkeys("nuMsmhdw", 0.0)
    temp = []
    for c in value:
        if c in parts:
            try:
                parts[c] = float("".join(temp))
            except ValueError:
                return None
            temp = []
        else:
            temp.append(c)
    if temp:
        return None
    return sign * (parts["n"] / 1e9 + parts["u"] / 1e6 + parts["M"] / 1e3 + parts["s"] + parts["m"] * 60
                   + parts["h"] * 60 * 60 + parts["d"] * 60 * 60 * 24 + parts["w"] * 60 * 60 * 24 * 7)


def _convert_date(value):
    if isinstance(value, datetime.datetime):
        return value
    if isinstance(value, datetime.date):
        return datetime.datetime(value.year, value.month, value.day)
    if isinstance(value, (int, float)):
        return datetime.datetime.fromtimestamp(value)
    if isinstance(value, str):
        if value.upper() in ("TODAY", "NOW"):
            return datetime.datetime.now()
        numbers_ = "".join(d for d in value if d.isdigit())
        if not 8 <= len(numbers_) <= 20:
            raise ValueError(f"Invalid timestamp '{value}'.")
        d, t = numbers_[:8], numbers_[8:].ljust(12, "0")
        value = f"{d[:4]}-{d[4:6]}-{d[6:8]} {t[:2]}:{t[2:4]}:{t[4:6]}.{t[6:]}"
        return datetime.datetime.strptime(value, "%Y-%m-%d %H:%M:%S.%f")
    raise ValueError(f"Unsupported input '{value}'.")


# --- Type information ----------------------------------------------------------

TYPE_NAMES = {
    "...": Ellipsis, "ellipsis": Ellipsis, "any": typing.Any, "object": object, "str": str, "string": str,
    "unicode": str, "bool": bool, "boolean": bool, "int": int, "integer": int, "long": int, "float": float,
    "double": float, "decimal": decimal.Decimal, "bytes": bytes, "bytearray": bytearray,
    "datetime": datetime.datetime, "date": datetime.date, "timedelta": datetime.timedelta,
    "path": pathlib.Path, "none": NoneType, "sequence": collections.abc.Sequence, "list": list,
    "tuple": tuple, "set": set, "frozenset": frozenset, "mapping": collections.abc.Mapping,
    "map": collections.abc.Mapping, "dictionary": dict, "dict": dict, "union": typing.Union,
    "literal": typing.Literal,
}
LITERAL_TYPES = (int, str, bytes, bool, enum.Enum, NoneType)


class TypeInfo:
    is_typed_dict = False

    def __init__(self, name=None, type=NOT_SET, nested=None, alias=None):
        if type is NOT_SET:
            type = TYPE_NAMES.get(name.lower()) if name else None
        self.name = name
        self.type = type
        self.alias = alias
        self._nested = None
        self.nested = nested

    @property
    def nested(self):
        return self._nested

    @nested.setter
    def nested(self, nested):
        self._nested = self._validate_nested(nested)

    def _validate_nested(self, nested):
        typ = self.type
        if self.is_union:
            return tuple(nested or ())
        if nested is None:
            return None
        if typ is None:
            return tuple(nested)
        if typ is typing.Literal:
            if not nested:
                raise DataError("Literal cannot be empty.")
            for info in nested:
                if not isinstance(info.type, LITERAL_TYPES):
                    raise DataError(f"Literal supports only integers, strings, bytes, Booleans, enums "
                                    f"and None, value {info.name} is {type_name(info.type)}.")
            return tuple(nested)
        if isinstance(typ, type):
            if issubclass(typ, tuple):
                if nested[-1].type is Ellipsis:
                    return self._validate_count(nested, 2, "Homogenous tuple", offset=-1)
                return tuple(nested)
            if issubclass(typ, collections.abc.Sequence) and not issubclass(typ, (str, bytes, bytearray, memoryview)):
                return self._validate_count(nested, 1)
            if issubclass(typ, collections.abc.Set):
                return self._validate_count(nested, 1)
            if issubclass(typ, collections.abc.Mapping):
                return self._validate_count(nested, 2)
        if typ in TYPE_NAMES.values():
            self._nested_error(nested)
        return tuple(nested)

    def _validate_count(self, nested, expected, kind=None, offset=0):
        if len(nested) != expected:
            self._nested_error(nested, expected, kind, offset)
        return tuple(nested)

    def _nested_error(self, nested, expected=0, kind=None, offset=0):
        expected += offset
        actual = len(nested) + offset
        args = ", ".join(str(n) for n in nested)
        kind = kind or f"'{self.name}{'[]' if expected > 0 else ''}'"
        if expected == 0:
            raise DataError(f"{kind} does not accept parameters, '{self.name}[{args}]' has {actual}.")
        raise DataError(f"{kind} requires exactly {expected} parameter{plural(expected)}, "
                        f"'{self.name}[{args}]' has {actual}.")

    @property
    def is_union(self):
        return bool(self.name and self.name.title() == "Union")

    @classmethod
    def from_type_hint(cls, hint, sequence_is_union=False):
        alias = None
        if hint is NOT_SET:
            return cls()
        if isinstance(hint, cls):
            return hint
        if isinstance(hint, TypeAliasType):
            alias = hint.__name__
            hint = cls._resolve_type_alias(hint)
        if isinstance(hint, typing.ForwardRef):
            hint = hint.__forward_arg__
        if isinstance(hint, typeddict_types):
            return TypedDictInfo(hint.__name__, hint, alias=alias)
        origin = typing.get_origin(hint)
        if origin:
            args = typing.get_args(hint)
            if isinstance(origin, TypeAliasType):
                info = cls.from_type_hint(cls._resolve_type_alias(hint), sequence_is_union)
                info.alias = f"{hint.__name__}[{', '.join(type_repr(a) for a in args)}]"
                return info
            if origin is UnionType or origin is typing.Union:
                origin = NOT_SET
                nested = cls._union_params([cls.from_type_hint(a) for a in args])
            elif origin is typing.Literal:
                nested = [cls(a.name if isinstance(a, enum.Enum) else repr(a), a) for a in args]
            elif args:
                nested = [cls.from_type_hint(a) for a in args]
            else:
                nested = None
            return cls(type_repr(hint, nested=False), origin, nested, alias=alias)
        if isinstance(hint, str):
            return cls.from_string(hint)
        if isinstance(hint, RecursiveAlias):
            return cls(hint.name, RecursiveAlias, nested=[hint.value])
        if isinstance(hint, collections.abc.Sequence):
            if sequence_is_union:
                return cls.from_sequence(cls._union_params(hint))
            if isinstance(hint, list):
                items = [t.__name__ if isinstance(t, type) else repr(t) for t in hint]
                return cls(f"[{', '.join(items)}]")
        if hint is typing.Any:
            name = "Any"
        elif hint is None:
            name, hint = "None", NoneType
        elif hint is Ellipsis:
            name = "..."
        elif hint is typing.Union:
            raise DataError("Union cannot be empty.")
        elif isinstance(hint, type):
            name = type_repr(hint)
        else:
            name, hint = str(hint), NOT_SET
        return cls(name, hint, alias=alias)

    @classmethod
    def _resolve_type_alias(cls, alias):
        try:
            return resolve_type_alias(alias)
        except ValueError as err:
            raise DataError(str(err))

    @classmethod
    def _union_params(cls, nested):
        if not nested:
            raise DataError("Union cannot be empty.")
        return tuple(nested)

    @classmethod
    def from_type(cls, hint):
        return cls(type_repr(hint), hint)

    @classmethod
    def from_string(cls, hint):
        try:
            return TypeInfoParser(hint).parse()
        except ValueError as err:
            raise DataError(str(err))

    @classmethod
    def from_sequence(cls, sequence):
        infos = []
        for typ in sequence:
            info = cls.from_type_hint(typ, sequence_is_union=True)
            if info.is_union:
                infos.extend(info.nested)
            else:
                infos.append(info)
        if len(infos) == 1:
            return infos[0]
        return cls("Union", nested=infos)

    def get_converter(self, custom_converters=None, allow_unknown=False):
        converter = TypeConverter.converter_for(self, custom_converters)
        if not allow_unknown:
            converter.validate()
        return converter

    def convert(self, value, name=None, custom_converters=None, kind="Argument", allow_unknown=False):
        return self.get_converter(custom_converters, allow_unknown).convert(value, name, kind)

    def __str__(self):
        if self.alias:
            return self.alias
        if self.is_union:
            return " | ".join(str(n) for n in self.nested)
        name = self.name or ""
        if self.nested is None or self.type is RecursiveAlias:
            return name
        return f"{name}[{', '.join(str(n) for n in self.nested)}]"

    def __bool__(self):
        return self.name is not None


class TypedDictInfo(TypeInfo):
    is_typed_dict = True

    def __init__(self, name, type, alias=None):
        super().__init__(name, type, alias=alias)
        try:
            hints = typing.get_type_hints(type)
        except Exception:
            hints = dict(type.__annotations__)
        self.required = getattr(type, "__required_keys__", frozenset())
        self.annotations = {name: TypeInfo.from_type_hint(hint) for name, hint in hints.items()}


class _Token:
    def __init__(self, type, value, position):
        self.type, self.value, self.position = type, value, position


class TypeInfoParser:
    markers = {"[": "LEFT", "]": "RIGHT", "|": "PIPE", ",": "COMMA"}

    def __init__(self, source):
        self.source = source
        self.tokens = []
        self.current = 0

    def _tokenize(self):
        source, tokens, current = self.source, [], 0
        while current < len(source):
            start = current
            char = source[current]
            current += 1
            if char in self.markers:
                tokens.append(_Token(self.markers[char], char, start))
            elif char.strip():
                end_at = set(self.markers) | {None}
                closing = None
                if char in ('"', "'"):
                    end_at, closing = {None}, char
                elif char == "b" and current < len(source) and source[current] in ('"', "'"):
                    end_at, closing = {None}, source[current]
                    current += 1
                while True:
                    peek = source[current] if current < len(source) else None
                    if peek in end_at:
                        break
                    current += 1
                    if peek == closing:
                        break
                tokens.append(_Token("NAME", source[start:current].strip(), start))
        return tokens

    def parse(self):
        self.tokens = self._tokenize()
        info = self._type()
        if self._peek():
            self._error(f"Extra content after '{info}'.")
        if info.is_union and len(info.nested) < 2:
            if not info.nested:
                self._error("Union cannot be empty.")
            return info.nested[0]
        return info

    def _type(self):
        if not self._check("NAME"):
            self._error("Type name missing.")
        info = TypeInfo(self._advance().value)
        if self._match("LEFT"):
            info.nested = self._params(literal=info.type is typing.Literal)
        if self._match("PIPE"):
            info = TypeInfo("Union", nested=[info, *self._union()])
        return info

    def _params(self, literal=False):
        params, prev = [], None
        while True:
            token = self._peek()
            if not token:
                self._error("Closing ']' missing.")
            if token.type == "RIGHT":
                self._advance()
                break
            if token.type == "COMMA":
                if not prev or prev.type == "COMMA":
                    self._error("Type missing before ','.")
                self._advance()
                prev = token
                continue
            if token.type == "NAME":
                param = self._type()
            elif token.type == "LEFT":
                self._advance()
                param = TypeInfo()
                param.nested = self._params()
            else:
                self._error("Type name missing.")
            if literal:
                param = self._literal_param(param)
            params.append(param)
            prev = token
        if literal and not params:
            self._error("Literal cannot be empty.")
        return params

    def _literal_param(self, param):
        try:
            if param.name is None:
                raise ValueError
            try:
                value = ast.literal_eval(param.name)
            except ValueError:
                if param.name.isidentifier():
                    return TypeInfo(param.name, None)
                raise
            if not isinstance(value, LITERAL_TYPES):
                raise ValueError
        except (ValueError, SyntaxError):
            self._error(f"Invalid literal value {str(param)!r}.")
        return TypeInfo(repr(value), value)

    def _union(self):
        types = []
        while not types or self._match("PIPE"):
            info = self._type()
            types.extend(info.nested if info.is_union else [info])
        return types

    def _match(self, typ):
        if self._check(typ):
            self._advance()
            return True
        return False

    def _check(self, typ):
        token = self._peek()
        return bool(token and token.type == typ)

    def _advance(self):
        token = self._peek()
        if token:
            self.current += 1
        return token

    def _peek(self):
        return self.tokens[self.current] if self.current < len(self.tokens) else None

    def _error(self, message):
        token = self._peek()
        position = f"index {token.position}" if token else "end"
        raise ValueError(f"Parsing type {self.source!r} failed: Error at {position}: {message}")


# --- Converters ------------------------------------------------------------------

class TypeConverter:
    type = None
    type_name = None
    abc = None
    value_types = (str,)
    _converters = collections.OrderedDict()

    def __init__(self, type_info, custom_converters=None, reraise_fatal=False):
        self.type_info = type_info
        self.custom_converters = custom_converters
        self.nested = self._get_nested(type_info, custom_converters)
        self.type_name = self._get_type_name()
        self.reraise_fatal = reraise_fatal

    def _get_nested(self, type_info, custom_converters):
        if not type_info.nested:
            return None
        return [self.converter_for(info, custom_converters, reraise_fatal=True) for info in type_info.nested]

    def _get_type_name(self):
        if self.type_name and not self.nested:
            return self.type_name
        return str(self.type_info)

    @classmethod
    def register(cls, converter):
        cls._converters[converter.type] = converter
        return converter

    @classmethod
    def converter_for(cls, type_info, custom_converters=None, reraise_fatal=False):
        if type_info.type is None:
            return UnknownConverter(type_info)
        if custom_converters:
            info = custom_converters.get_converter_info(type_info.type)
            if info:
                return CustomConverter(type_info, info)
        if _is_secret_type(type_info.type):
            return SecretConverter(type_info, custom_converters, reraise_fatal)
        try:
            known = type_info.type in cls._converters
        except TypeError:
            known = False
        if known:
            return cls._converters[type_info.type](type_info, custom_converters, reraise_fatal)
        for converter in cls._converters.values():
            if converter.handles(type_info):
                return converter(type_info, custom_converters, reraise_fatal)
        return UnknownConverter(type_info)

    @classmethod
    def handles(cls, type_info):
        handled = (cls.type, cls.abc) if cls.abc else cls.type
        return isinstance(type_info.type, type) and isinstance(handled, (type, tuple)) and issubclass(type_info.type, handled)

    def convert(self, value, name=None, kind="Argument"):
        if self.no_conversion_needed(value):
            return value
        if not self._handles_value(value):
            return self._handle_error(value, name, kind)
        try:
            if not isinstance(value, str):
                return self._non_string_convert(value)
            return self._string_convert(value)
        except ValueError as error:
            self._handle_error(value, name, kind, error)
        except (RecursionError, MemoryError) as error:
            if self.reraise_fatal:
                raise
            self._handle_error(value, name, kind, error)
        except Exception as error:
            self._handle_error(value, name, kind, error)

    def no_conversion_needed(self, value):
        try:
            return isinstance(value, self.type_info.type)
        except (TypeError, AttributeError):
            if self.type and self.type is not self.type_info.type:
                try:
                    return isinstance(value, self.type)
                except (TypeError, AttributeError):
                    return False
            return False

    def validate(self):
        if self.nested:
            self._validate(self.nested)

    def _validate(self, nested):
        for converter in nested:
            converter.validate()

    def _handles_value(self, value):
        try:
            return isinstance(value, self.value_types)
        except (AttributeError, TypeError):
            return False

    def _non_string_convert(self, value):
        return self._convert(value)

    def _string_convert(self, value):
        return self._convert(value)

    def _convert(self, value):
        raise NotImplementedError

    def _handle_error(self, value, name, kind, error=None):
        typ = "" if isinstance(value, str) else f" ({type_name(value)})"
        value = safe_str(value)
        kind = kind.capitalize() if kind.islower() else kind
        if error is None:
            ending = "."
        elif isinstance(error, ValueError):
            ending = f": {error}" if error.args else "."
        else:
            err_name = type_name(error)
            ending = f": {err_name}: {error}" if error.args else f": {err_name}"
        cannot = f"cannot be converted to {self.type_name}{ending}"
        if name is None:
            raise ValueError(f"{kind} '{value}'{typ} {cannot}")
        raise ValueError(f"{kind} '{name}' got value '{value}'{typ} that {cannot}")

    def _literal_eval(self, value, expected, name=None):
        try:
            value = ast.literal_eval(value)
        except (ValueError, SyntaxError):
            raise ValueError("Invalid expression.")
        except TypeError as err:
            raise ValueError(f"Evaluating expression failed: {err}")
        if not isinstance(value, expected):
            raise ValueError(f"Value is {type_name(value)}, not {name or expected.__name__}.")
        return value

    def _remove_number_separators(self, value):
        if isinstance(value, str):
            for sep in (" ", "_"):
                if sep in value:
                    value = value.replace(sep, "")
        return value


@TypeConverter.register
class EnumConverter(TypeConverter):
    type = enum.Enum

    @property
    def value_types(self):
        return (str, int) if issubclass(self.type_info.type, int) else (str,)

    def _non_string_convert(self, value):
        return self._find_by_int_value(self.type_info.type, value)

    def _string_convert(self, value):
        enum_ = self.type_info.type
        try:
            return enum_[value]
        except KeyError:
            return self._find_by_normalized_name_or_int_value(enum_, value)

    def _find_by_normalized_name_or_int_value(self, enum_, value):
        members = sorted(enum_.__members__)
        matches = [m for m in members if eq(m, value, ignore="_-")]
        if len(matches) == 1:
            return getattr(enum_, matches[0])
        if len(matches) > 1:
            raise ValueError(f"{self.type_name} has multiple members matching '{value}'. "
                             f"Available: {seq2str(matches)}")
        try:
            if issubclass(self.type_info.type, int):
                return self._find_by_int_value(enum_, value)
        except ValueError:
            members = [f"{m} ({getattr(enum_, m)})" for m in members]
        raise ValueError(f"{self.type_name} does not have member '{value}'. Available: {seq2str(members)}")

    def _find_by_int_value(self, enum_, value):
        value = int(value)
        for member in enum_:
            if member.value == value:
                return member
        values = sorted(member.value for member in enum_)
        raise ValueError(f"{self.type_name} does not have value '{value}'. Available: {seq2str(values)}")


@TypeConverter.register
class AnyConverter(TypeConverter):
    type = typing.Any
    type_name = "Any"
    value_types = (object,)

    @classmethod
    def handles(cls, type_info):
        return type_info.type is cls.type

    def no_conversion_needed(self, value):
        return True

    def _convert(self, value):
        return value

    def _handles_value(self, value):
        return True


@TypeConverter.register
class ObjectConverter(AnyConverter):
    type = object
    type_name = "object"


@TypeConverter.register
class StringConverter(TypeConverter):
    type = str
    type_name = "string"
    value_types = (object,)

    def _handles_value(self, value):
        return True

    def _string_convert(self, value):
        return value

    def _non_string_convert(self, value):
        if _is_secret_type(type(value)):
            raise ValueError
        if isinstance(value, (bytes, bytearray)):
            return value.decode("latin-1")
        try:
            return str(value)
        except Exception as err:
            raise ValueError(get_error_message(err))


@TypeConverter.register
class BooleanConverter(TypeConverter):
    type = bool
    type_name = "boolean"
    value_types = (str, int, float, NoneType)

    def _non_string_convert(self, value):
        return value

    def _string_convert(self, value):
        normalized = value.title()
        if normalized == "None":
            return None
        if normalized in TRUE_STRINGS:
            return True
        if normalized in FALSE_STRINGS:
            return False
        return value


@TypeConverter.register
class IntegerConverter(TypeConverter):
    type = int
    abc = numbers.Integral
    type_name = "integer"
    value_types = (str, float)

    def _non_string_convert(self, value):
        if value.is_integer():
            return int(value)
        raise ValueError("Conversion would lose precision.")

    def _string_convert(self, value):
        value = self._remove_number_separators(value)
        value, base = self._get_base(value)
        try:
            return int(value, base)
        except ValueError:
            if base == 10:
                try:
                    value, denominator = decimal.Decimal(value).as_integer_ratio()
                except (decimal.InvalidOperation, ValueError, OverflowError):
                    pass
                else:
                    if denominator != 1:
                        raise ValueError("Conversion would lose precision.")
                    return value
            raise ValueError

    def _get_base(self, value):
        value = value.lower()
        for prefix, base in [("0x", 16), ("0o", 8), ("0b", 2)]:
            if prefix in value:
                parts = value.split(prefix)
                if len(parts) == 2 and parts[0] in ("", "-", "+"):
                    return "".join(parts), base
        return value, 10


@TypeConverter.register
class FloatConverter(TypeConverter):
    type = float
    abc = numbers.Real
    type_name = "float"
    value_types = (str, numbers.Real)

    def _convert(self, value):
        try:
            return float(self._remove_number_separators(value))
        except ValueError:
            raise ValueError


@TypeConverter.register
class DecimalConverter(TypeConverter):
    type = decimal.Decimal
    type_name = "decimal"
    value_types = (str, int, float)

    def _convert(self, value):
        try:
            return decimal.Decimal(self._remove_number_separators(value))
        except decimal.InvalidOperation:
            raise ValueError


@TypeConverter.register
class BytesConverter(TypeConverter):
    type = bytes
    type_name = "bytes"
    value_types = (str, bytearray, collections.abc.Sequence, int)

    def _non_string_convert(self, value):
        if isinstance(value, bytearray):
            return bytes(value)
        if isinstance(value, int):
            value = [value]
        return bytes([self._validate_int(v) for v in value])

    def _validate_int(self, value):
        try:
            value = int(value)
        except Exception:
            raise ValueError(f"{value!r} is not an integer.")
        if value < 0 or value > 255:
            raise ValueError(f"{value} is not in range 0-255.")
        return value

    def _string_convert(self, value):
        try:
            return value.encode("latin-1")
        except UnicodeEncodeError as err:
            invalid = value[err.start:err.start + 1]
            raise ValueError(f"Character '{invalid}' cannot be mapped to a byte.")


@TypeConverter.register
class ByteArrayConverter(BytesConverter):
    type = bytearray
    type_name = "bytearray"
    value_types = (str, bytes, collections.abc.Sequence, int)

    def _non_string_convert(self, value):
        if not isinstance(value, bytes):
            value = super()._non_string_convert(value)
        return bytearray(value)

    def _string_convert(self, value):
        return bytearray(super()._string_convert(value))


@TypeConverter.register
class DateTimeConverter(TypeConverter):
    type = datetime.datetime
    type_name = "datetime"
    value_types = (str, int, float)

    def _convert(self, value):
        if isinstance(value, str) and value.lower() in ("now", "today"):
            return datetime.datetime.now()
        return _convert_date(value)


@TypeConverter.register
class DateConverter(TypeConverter):
    type = datetime.date
    type_name = "date"

    def _convert(self, value):
        if isinstance(value, str) and value.lower() in ("now", "today"):
            return datetime.date.today()
        dt = _convert_date(value)
        if dt.hour or dt.minute or dt.second or dt.microsecond:
            raise ValueError("Value is datetime, not date.")
        return dt.date()


@TypeConverter.register
class TimeDeltaConverter(TypeConverter):
    type = datetime.timedelta
    type_name = "timedelta"
    value_types = (str, int, float)

    def _convert(self, value):
        return datetime.timedelta(seconds=_timestr_to_secs(value))


@TypeConverter.register
class PathConverter(TypeConverter):
    type = pathlib.Path
    abc = os.PathLike
    type_name = "Path"
    value_types = (str, pathlib.PurePath)

    def _convert(self, value):
        return pathlib.Path(value)


@TypeConverter.register
class NoneConverter(TypeConverter):
    type = NoneType
    type_name = "None"

    @classmethod
    def handles(cls, type_info):
        return type_info.type in (NoneType, None)

    def _string_convert(self, value):
        if value.upper() in ("NONE", ""):
            return None
        raise ValueError


@TypeConverter.register
class SequenceConverter(TypeConverter):
    type = collections.abc.Sequence
    type_name = "Sequence"
    value_types = (str, collections.abc.Sequence)

    def no_conversion_needed(self, value):
        if isinstance(value, str) or not super().no_conversion_needed(value) or self._must_make_mutable(value):
            return False
        if not self.nested:
            return True
        return all(self.nested[0].no_conversion_needed(v) for v in value)

    def _must_make_mutable(self, value):
        return not isinstance(value, self.type_info.type)

    def _string_convert(self, value):
        return self._convert(self._literal_eval(value, collections.abc.Sequence))

    def _convert(self, value):
        if self._must_make_mutable(value):
            value = list(value)
        if self.nested:
            value = self._convert_nested(value)
        return value

    def _convert_nested(self, value):
        result_type = type(value)
        convert = self.nested[0].convert
        value = [convert(v, name=str(i), kind="Item") for i, v in enumerate(value)]
        try:
            return result_type(value)
        except Exception:
            raise ValueError("Cannot recreate object after converting items.")


@TypeConverter.register
class ListConverter(SequenceConverter):
    type = list
    type_name = "list"

    def _string_convert(self, value):
        value = self._literal_eval(value, collections.abc.Sequence, name="list")
        return self._convert(list(value))

    def _non_string_convert(self, value):
        return self._convert(list(value))


@TypeConverter.register
class TupleConverter(TypeConverter):
    type = tuple
    type_name = "tuple"
    value_types = (str, collections.abc.Sequence)

    @property
    def homogenous(self):
        nested = self.type_info.nested
        return bool(nested and nested[-1].type is Ellipsis)

    def no_conversion_needed(self, value):
        if isinstance(value, str) or not super().no_conversion_needed(value):
            return False
        if not self.nested:
            return True
        if self.homogenous:
            return all(self.nested[0].no_conversion_needed(v) for v in value)
        if len(value) != len(self.nested):
            return False
        return all(c.no_conversion_needed(v) for c, v in zip(self.nested, value))

    def _string_convert(self, value):
        value = self._literal_eval(value, collections.abc.Sequence, name="tuple")
        return self._convert_nested(tuple(value))

    def _non_string_convert(self, value):
        return self._convert_nested(tuple(value))

    def _convert_nested(self, value):
        if not self.nested:
            return value
        if self.homogenous:
            convert = self.nested[0].convert
            return tuple(convert(v, name=str(i), kind="Item") for i, v in enumerate(value))
        if len(value) != len(self.nested):
            raise ValueError(f"Expected {len(self.nested)} item{plural(self.nested)}, got {len(value)}.")
        return tuple(c.convert(v, name=str(i), kind="Item") for i, (c, v) in enumerate(zip(self.nested, value)))

    def _validate(self, nested):
        if self.homogenous:
            nested = nested[:-1]
        super()._validate(nested)


@TypeConverter.register
class TypedDictConverter(TypeConverter):
    type = "TypedDict"
    value_types = (str, collections.abc.Mapping)

    def _get_nested(self, type_info, custom_converters):
        return {name: self.converter_for(info, custom_converters, reraise_fatal=True)
                for name, info in type_info.annotations.items()}

    @classmethod
    def handles(cls, type_info):
        return type_info.is_typed_dict

    def no_conversion_needed(self, value):
        try:
            if not isinstance(value, collections.abc.Mapping):
                return False
        except AttributeError:
            return False
        for key in value:
            try:
                converter = self.nested[key]
            except KeyError:
                return False
            if not converter.no_conversion_needed(value[key]):
                return False
        return set(value).issuperset(self.type_info.required)

    def _non_string_convert(self, value):
        return self._convert_items(value)

    def _string_convert(self, value):
        return self._convert_items(self._literal_eval(value, dict))

    def _convert_items(self, value):
        not_allowed = []
        for key in value:
            try:
                converter = self.nested[key]
            except KeyError:
                not_allowed.append(key)
            else:
                if converter:
                    value[key] = converter.convert(value[key], name=key, kind="Item")
        if not_allowed:
            error = f"Item{plural(not_allowed)} {seq2str(sorted(not_allowed))} not allowed."
            available = [key for key in self.nested if key not in value]
            if available:
                error += f" Available item{plural(available)}: {seq2str(sorted(available))}"
            raise ValueError(error)
        missing = [key for key in self.type_info.required if key not in value]
        if missing:
            raise ValueError(f"Required item{plural(missing)} {seq2str(sorted(missing))} missing.")
        return value

    def _validate(self, nested):
        super()._validate(nested.values())


@TypeConverter.register
class MappingConverter(TypeConverter):
    type = collections.abc.Mapping
    type_name = "Mapping"
    value_types = (str, collections.abc.Mapping)

    def no_conversion_needed(self, value):
        if isinstance(value, str) or not super().no_conversion_needed(value) or self._must_make_mutable(value):
            return False
        if not self.nested:
            return True
        no_key, no_value = self.nested[0].no_conversion_needed, self.nested[1].no_conversion_needed
        return all(no_key(k) and no_value(value[k]) for k in value)

    def _must_make_mutable(self, value):
        return not isinstance(value, self.type_info.type)

    def _string_convert(self, value):
        return self._convert(self._literal_eval(value, collections.abc.Mapping))

    def _convert(self, value):
        if self._must_make_mutable(value):
            value = dict(value)
        if self.nested:
            value = self._convert_nested(value)
        return value

    def _convert_nested(self, value):
        result_type = type(value)
        key_conv, value_conv = self.nested
        value = {key_conv.convert(k, None, kind="Key"): value_conv.convert(value[k], k, kind="Item") for k in value}
        try:
            return result_type(value)
        except Exception:
            raise ValueError("Cannot recreate object after converting items.")


@TypeConverter.register
class DictionaryConverter(MappingConverter):
    type = dict
    type_name = "dictionary"

    def _string_convert(self, value):
        return self._convert(self._literal_eval(value, dict))

    def _non_string_convert(self, value):
        return self._convert(dict(value))


@TypeConverter.register
class SetConverter(TypeConverter):
    type = set
    abc = collections.abc.Set
    type_name = "set"
    value_types = (str, collections.abc.Collection)

    def no_conversion_needed(self, value):
        if isinstance(value, str) or not super().no_conversion_needed(value):
            return False
        if not self.nested:
            return True
        return all(self.nested[0].no_conversion_needed(v) for v in value)

    def _string_convert(self, value):
        if value == "set()":
            return set()
        value = self._literal_eval(value, (set, collections.abc.Sequence), name="set")
        return self._convert_nested(set(value))

    def _non_string_convert(self, value):
        return self._convert_nested(set(value))

    def _convert_nested(self, value):
        if self.nested:
            convert = self.nested[0].convert
            value = {convert(v, kind="Item") for v in value}
        return value


@TypeConverter.register
class FrozenSetConverter(SetConverter):
    type = frozenset
    type_name = "frozenset"

    def _string_convert(self, value):
        if value == "frozenset()":
            return frozenset()
        return frozenset(super()._string_convert(value))

    def _non_string_convert(self, value):
        return frozenset(super()._non_string_convert(value))


@TypeConverter.register
class UnionConverter(TypeConverter):
    type = typing.Union

    def _get_type_name(self):
        return seq2str([c.type_name for c in self.nested], quote="", lastsep=" or ")

    @classmethod
    def handles(cls, type_info):
        return type_info.is_union

    def _handles_value(self, value):
        return True

    def no_conversion_needed(self, value):
        for converter in self.nested:
            if converter.no_conversion_needed(value) and not isinstance(converter, ObjectConverter):
                return True
        return False

    def _convert(self, value):
        unknown = False
        for converter in self.nested:
            if converter:
                try:
                    return converter.convert(value)
                except ValueError:
                    pass
            else:
                unknown = True
        if unknown:
            return value
        raise ValueError


@TypeConverter.register
class LiteralConverter(TypeConverter):
    type = typing.Literal
    type_name = "Literal"
    value_types = (object,)

    def _get_type_name(self):
        return seq2str([info.name for info in self.type_info.nested], quote="", lastsep=" or ")

    @classmethod
    def converter_for(cls, type_info, custom_converters=None, reraise_fatal=False):
        info = type(type_info)(type_info.name, type(type_info.type))
        return super().converter_for(info, custom_converters, reraise_fatal)

    @classmethod
    def handles(cls, type_info):
        return type_info.type is typing.Literal

    def no_conversion_needed(self, value):
        for info in self.type_info.nested:
            expected = info.type
            if value == expected and type(value) is type(expected):
                return True
        return False

    def _handles_value(self, value):
        return True

    def _convert(self, value):
        matches = []
        for info, converter in zip(self.type_info.nested, self.nested):
            expected = info.type
            if value == expected and type(value) is type(expected):
                return expected
            try:
                converted = converter.convert(value)
            except ValueError:
                pass
            else:
                if (isinstance(expected, str) and eq(converted, expected, ignore="_-")
                        or converted == expected):
                    matches.append(expected)
        if len(matches) == 1:
            return matches[0]
        if matches:
            raise ValueError("No unique match found.")
        raise ValueError


@TypeConverter.register
class RecursiveConverter(TypeConverter):
    type = RecursiveAlias

    def _get_type_name(self):
        return self.type_info.name

    def _handles_value(self, value):
        return True

    def _get_nested(self, type_info, custom_converters):
        return None

    def _convert(self, value):
        info = TypeInfo.from_type_hint(self.type_info.nested[0])
        converter = TypeConverter.converter_for(info, reraise_fatal=True)
        return converter.convert(value)


class SecretConverter(TypeConverter):
    type_name = "Secret"

    def _convert(self, value):
        raise ValueError

    def _handle_error(self, value, name, kind, error=None):
        kind = kind.capitalize() if kind.islower() else kind
        if name is None:
            raise ValueError(f"{kind} must have type 'Secret', got {type_name(value)}.")
        raise ValueError(f"{kind} '{name}' must have type 'Secret', got {type_name(value)}.")


class CustomConverter(TypeConverter):

    def __init__(self, type_info, converter_info):
        self.converter_info = converter_info
        super().__init__(type_info)

    def _get_type_name(self):
        return self.converter_info.name

    @property
    def value_types(self):
        return self.converter_info.value_types

    def _handles_value(self, value):
        return not self.value_types or isinstance(value, self.value_types)

    def _convert(self, value):
        return self.converter_info.convert(value)


class UnknownConverter(TypeConverter):

    def convert(self, value, name=None, kind="Argument"):
        return value

    def validate(self):
        raise TypeError(f"Unrecognized type '{self.type_name}'.")

    def __bool__(self):
        return False


# --- Custom converters -----------------------------------------------------------

class CustomArgumentConverters:

    def __init__(self, converters):
        self.converters = converters

    @classmethod
    def from_dict(cls, converters, library=None, report_error=None):
        valid = []
        for type_, conv in converters.items():
            try:
                info = ConverterInfo.for_converter(type_, conv, library)
            except TypeError as err:
                if report_error is None:
                    raise
                report_error(str(err))
            else:
                valid.append(info)
        return cls(valid)

    def get_converter_info(self, type_):
        if isinstance(type_, type):
            for conv in self.converters:
                if issubclass(type_, conv.type):
                    return conv
        return None

    def __len__(self):
        return len(self.converters)


class ConverterInfo:

    def __init__(self, type, converter, value_types, library=None):
        self.type = type
        self.converter = converter
        self.value_types = value_types
        self.library = library

    @property
    def name(self):
        return type_name(self.type)

    @classmethod
    def for_converter(cls, type_, converter, library):
        if not isinstance(type_, type):
            raise TypeError(f"Custom converters must be specified using types, got {type_name(type_)} {type_!r}.")
        if converter is None:
            def converter(arg):
                raise TypeError(f"Only {type_.__name__} instances are accepted, got {type_name(arg)}.")
        if not callable(converter):
            raise TypeError(f"Custom converters must be callable, converter for {type_name(type_)} "
                            f"is {type_name(converter)}.")
        spec = ArgumentSpec.from_function(converter, "Converter")
        if spec.minargs > 2:
            required = seq2str([a for a in spec.positional if a not in spec.defaults])
            raise TypeError(f"Custom converters cannot have more than two mandatory arguments, "
                            f"'{converter.__name__}' has {required}.")
        if not spec.maxargs:
            raise TypeError(f"Custom converters must accept one positional argument, "
                            f"'{converter.__name__}' accepts none.")
        if spec.named_only and set(spec.named_only) - set(spec.defaults):
            required = seq2str(sorted(set(spec.named_only) - set(spec.defaults)))
            raise TypeError(f"Custom converters cannot have mandatory keyword-only arguments, "
                            f"'{converter.__name__}' has {required}.")
        info = (spec.types or {}).get(spec.positional[0] if spec.positional else spec.var_positional)
        if info is None:
            accepts = ()
        elif info.is_union:
            accepts = info.nested
        else:
            accepts = (info,)
        accepts = tuple(i.type for i in accepts)
        pass_library = spec.minargs == 2 or spec.var_positional
        return cls(type_, converter, accepts, library if pass_library else None)

    def convert(self, value):
        if not self.library:
            return self.converter(value)
        return self.converter(value, self.library())


# --- Argument specification and conversion --------------------------------------

class ArgumentSpec:

    def __init__(self, positional=(), var_positional=None, named_only=(), var_named=None, defaults=None,
                 positional_only=0):
        self.positional = list(positional)
        self.var_positional = var_positional
        self.named_only = list(named_only)
        self.var_named = var_named
        self.defaults = defaults or {}
        self.positional_only = positional_only
        self.types = {}

    @property
    def argument_names(self):
        names = list(self.positional)
        if self.var_positional:
            names.append(self.var_positional)
        names.extend(self.named_only)
        if self.var_named:
            names.append(self.var_named)
        return names

    @property
    def minargs(self):
        return len([a for a in self.positional if a not in self.defaults])

    @property
    def maxargs(self):
        return len(self.positional) if not self.var_positional else sys.maxsize

    @classmethod
    def from_function(cls, func, kind="Keyword"):
        import inspect
        try:
            sig = inspect.signature(func)
        except ValueError:
            spec = cls(var_positional="args")
            spec.types = {}
            return spec
        params = list(sig.parameters.values())
        if getattr(func, "__name__", None) == "__init__":
            params = params[1:]
        spec = cls()
        for p in params:
            if p.kind == p.POSITIONAL_ONLY:
                spec.positional.append(p.name)
                spec.positional_only += 1
            elif p.kind == p.POSITIONAL_OR_KEYWORD:
                spec.positional.append(p.name)
            elif p.kind == p.VAR_POSITIONAL:
                spec.var_positional = p.name
            elif p.kind == p.KEYWORD_ONLY:
                spec.named_only.append(p.name)
            elif p.kind == p.VAR_KEYWORD:
                spec.var_named = p.name
            if p.default is not p.empty:
                spec.defaults[p.name] = p.default
        spec.set_types(_get_types(func))
        return spec

    def set_types(self, types):
        if types is None:
            self.types = None
            return
        if not types:
            self.types = {}
            return
        if is_dict_like(types):
            types = dict(types)
            types.pop("return", None)
            extra = [t for t in types if t not in self.argument_names]
            if extra:
                raise DataError(f"Type information given to non-existing argument{plural(extra)} "
                                f"{seq2str(sorted(extra))}.")
        elif is_list_like(types):
            types = list(types)
            names = self.argument_names
            if len(types) > len(names):
                raise DataError(f"Type information given to {len(types)} argument{plural(types)} "
                                f"but keyword has only {len(names)} argument{plural(names)}.")
            types = {name: value for name, value in zip(names, types) if value}
        else:
            raise DataError(f"Type information must be given as a dictionary or a list, "
                            f"got {type_name(types)}.")
        self.types = {k: TypeInfo.from_type_hint(v, sequence_is_union=True) for k, v in types.items()}


def _get_types(func):
    import inspect
    if inspect.isclass(func):
        func = func.__init__
    types = getattr(func, "robot_types", ())
    if types or types is None:
        return types
    try:
        return typing.get_type_hints(func)
    except Exception:
        try:
            return dict(getattr(func, "__annotations__", {}))
        except Exception:
            return {}


def convert_arguments(spec, positional, named, custom_converters=None):
    """ArgumentConverter.convert: returns converted (positional, named)."""
    names = spec.positional
    converted = [_convert(spec, n, v, custom_converters) for n, v in zip(names, positional)]
    if spec.var_positional:
        converted.extend(_convert(spec, spec.var_positional, v, custom_converters)
                         for v in positional[len(names):])
    else:
        converted.extend(positional[len(names):])
    known = set(spec.positional) | set(spec.named_only)
    converted_named = {}
    for name, value in named.items():
        converted_named[name] = _convert(spec, name if name in known else spec.var_named, value, custom_converters)
    return converted, converted_named


def _convert(spec, name, value, custom_converters):
    if spec.types is None:
        return value
    error = None
    if value is None and name in spec.defaults and spec.defaults[name] is None:
        return value
    if name in spec.types:
        converter = spec.types[name].get_converter(custom_converters, allow_unknown=True)
        if not isinstance(converter, UnknownConverter):
            try:
                return converter.convert(value, name)
            except ValueError as err:
                error = err
    if name in spec.defaults:
        typ = type(spec.defaults[name])
        if typ is str:
            info = TypeInfo()
        elif typ is int:
            info = TypeInfo.from_sequence([int, float])
        elif typ is NoneType and isinstance(value, str) and value == "":
            info = TypeInfo()
        else:
            info = TypeInfo.from_type(typ)
        try:
            return info.convert(value, name)
        except (ValueError, TypeError):
            pass
    if error:
        raise error
    return value
