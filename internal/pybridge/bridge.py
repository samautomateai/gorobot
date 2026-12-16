"""GoRobot Python keyword provider bridge.

Runs as a subprocess of the native GoRobot engine and serves keywords from
Python libraries over a JSON-lines protocol on stdin/stdout. Robot Framework
itself is never imported or required: a minimal `robot.api` shim provides the
decorators and logger commonly used by keyword libraries.
"""
import base64
import typing
import numbers
import decimal
import pathlib
import enum
import collections
import datetime
import collections.abc
import importlib
import importlib.util
import functools
import inspect
import io
import json
import os
import sys
import traceback
import types


PROTOCOL_OUT = sys.stdout
sys.stdout = io.StringIO()

_LOGS = []
_REFS = {}


def _log(message, level="INFO", html=False):
    _LOGS.append({"level": level.upper(), "message": str(message), "html": bool(html)})


_LOG_LEVELS = ("TRACE", "DEBUG", "INFO", "WARN", "ERROR")


def _logger_write(msg, level="INFO", html=False, console=None):
    """robot.api.logger.write semantics (HTML and CONSOLE pseudo levels)."""
    if not isinstance(msg, str):
        msg = _safe_str(msg)
    upper = str(level).upper()
    if upper == "HTML":
        upper, html = "INFO", True
    elif upper == "CONSOLE":
        upper, console = "INFO", True
    if upper not in _LOG_LEVELS:
        raise ValueError(f"Invalid log level '{level}'.")
    _log(msg, upper, html)
    if console and upper not in ("WARN", "ERROR"):
        _logger_console(msg)


def _logger_console(msg, newline=True, stream="stdout"):
    target = sys.__stderr__
    target.write(str(msg) + ("\n" if newline else ""))
    target.flush()


def _install_logger(module):
    module.write = _logger_write
    module.trace = lambda msg, html=False: _logger_write(msg, "TRACE", html)
    module.debug = lambda msg, html=False: _logger_write(msg, "DEBUG", html)
    module.info = lambda msg, html=False, also_console=False, console=False: \
        _logger_write(msg, "INFO", html, console or also_console)
    module.warn = lambda msg, html=False, console=True: _logger_write(msg, "WARN", html, console)
    module.error = lambda msg, html=False, console=True: _logger_write(msg, "ERROR", html, console)
    module.console = _logger_console


class ExecutionFailed(Exception):
    """robot.errors.ExecutionFailed raised by BuiltIn().run_keyword failures."""

    ROBOT_SUPPRESS_NAME = True

    def __init__(self, message):
        super().__init__(message)
        self.message = message


def _callback(callback_name, **payload):
    """Ask the GoRobot engine to do something (for example run a keyword)."""
    payload["callback"] = callback_name
    _write(payload)
    while True:
        reply = json.loads(sys.stdin.readline())
        if "method" not in reply:
            break
        # The engine may call back into Python while serving this callback.
        _write(_dispatch(reply))
    if "callback_error" in reply:
        raise ExecutionFailed(reply["callback_error"])
    return decode(reply.get("callback_result"))


def _register_run_keyword(library, keyword, args_to_process=0, deprecation_warning=True):
    """robot.libraries.BuiltIn.register_run_keyword: accepted for compatibility."""


class _BuiltInShim:
    """Forwards robot.libraries.BuiltIn calls to the native BuiltIn library."""

    def __getattr__(self, name):
        if name.startswith("_"):
            raise AttributeError(name)
        keyword = name.replace("_", " ").title()

        def call(*args, **kwargs):
            return _callback("run_keyword", name="BuiltIn." + keyword,
                             args=[encode(a) for a in args],
                             kwargs=[[k, encode(v)] for k, v in kwargs.items()])
        return call

    def run_keyword(self, name, *args, **kwargs):
        return _callback("run_keyword_raw", name=name, args=[encode(a) for a in args],
                         kwargs=[[k, encode(v)] for k, v in kwargs.items()])


def _patch_real_robot():
    """Use an installed Robot Framework for its utilities, but route logging
    and BuiltIn access to the native GoRobot engine."""
    import robot.libraries.BuiltIn as builtin_module
    from robot.output import librarylogger

    builtin_module.BuiltIn = _BuiltInShim

    _install_logger(librarylogger)
    import robot.api.logger as api_logger
    _install_logger(api_logger)


_EVENT_LOOP = None


def _loop_running():
    import asyncio
    try:
        asyncio.get_running_loop()
    except RuntimeError:
        return False
    return True


def _run_async(coroutine):
    """Asynchronous.run_until_complete: one event loop for the whole run so
    background tasks keep running between keywords."""
    import asyncio
    global _EVENT_LOOP
    if _EVENT_LOOP is None:
        _EVENT_LOOP = asyncio.new_event_loop()
    task = _EVENT_LOOP.create_task(coroutine)
    return _EVENT_LOOP.run_until_complete(task)


def _error_message(error):
    name = type(error).__name__
    message = str(error)
    return f"{name}: {message}" if message else name


def _safe_str(value):
    """robot.utils.safe_str with the unrepresentable object fallback."""
    try:
        return str(value)
    except Exception as error:
        return f"<Unrepresentable object {type(value).__name__}. Error: {_error_message(error)}>"


def _install_shim():
    if "robot" in sys.modules:
        return
    if not os.environ.get("GOROBOT_ROBOT_SHIM") and importlib.util.find_spec("robot") is not None:
        try:
            _patch_real_robot()
            return
        except Exception:  # fall back to the minimal shim if the installed RF is unusable
            for name in [m for m in sys.modules if m == "robot" or m.startswith("robot.")]:
                del sys.modules[name]
    robot = types.ModuleType("robot")
    api = types.ModuleType("robot.api")
    deco = types.ModuleType("robot.api.deco")
    logger = types.ModuleType("robot.api.logger")
    exceptions = types.ModuleType("robot.api.exceptions")

    def keyword(name=None, tags=(), types=()):
        if callable(name):
            func = name
            func.robot_name = None
            func.robot_tags = ()
            func.robot_types = ()
            return func

        def decorator(func):
            func.robot_name = name
            func.robot_tags = tags
            func.robot_types = types
            return func
        return decorator

    def not_keyword(func):
        func.robot_not_keyword = True
        return func

    def library(cls=None, scope=None, version=None, converters=None, doc_format=None, listener=None, auto_keywords=False):
        def decorator(c):
            c.ROBOT_AUTO_KEYWORDS = auto_keywords
            if scope:
                c.ROBOT_LIBRARY_SCOPE = scope
            if converters is not None:
                c.ROBOT_LIBRARY_CONVERTERS = converters
            return c
        return decorator(cls) if cls is not None else decorator

    for func in (keyword, not_keyword, library):
        func.robot_not_keyword = True
    deco.keyword, deco.not_keyword, deco.library = keyword, not_keyword, library
    _install_logger(logger)

    class Failure(AssertionError):
        ROBOT_SUPPRESS_NAME = True

    class ContinuableFailure(Failure):
        ROBOT_CONTINUE_ON_FAILURE = True

    class Error(RuntimeError):
        ROBOT_SUPPRESS_NAME = True

    class FatalError(Error):
        ROBOT_EXIT_ON_FAILURE = True

    class SkipExecution(Exception):
        ROBOT_SKIP_EXECUTION = True
        ROBOT_SUPPRESS_NAME = True

    for cls in (Failure, ContinuableFailure, Error, FatalError, SkipExecution):
        setattr(exceptions, cls.__name__, cls)
    api.keyword, api.not_keyword, api.library, api.logger = keyword, not_keyword, library, logger
    for cls in (Failure, ContinuableFailure, Error, FatalError, SkipExecution):
        setattr(api, cls.__name__, cls)
    api.deco, api.exceptions = deco, exceptions
    api_types = types.ModuleType("robot.api.types")
    api_types.Secret = Secret
    api_types.KeywordName = KeywordName
    api_types.KeywordArgument = KeywordArgument
    api.types = api_types
    sys.modules["robot.api.types"] = api_types
    robot.api = api
    errors = types.ModuleType("robot.errors")
    errors.ExecutionFailed = ExecutionFailed
    robot.errors = errors
    sys.modules["robot.errors"] = errors
    libraries = types.ModuleType("robot.libraries")
    builtin = types.ModuleType("robot.libraries.BuiltIn")
    builtin.BuiltIn = _BuiltInShim
    builtin.register_run_keyword = _register_run_keyword
    builtin.RobotNotRunningError = type("RobotNotRunningError", (AttributeError,), {})
    builtin.RobotNotRunningError = type("RobotNotRunningError", (AttributeError,), {})
    libraries.BuiltIn = builtin
    robot.libraries = libraries
    sys.modules.update({"robot": robot, "robot.api": api, "robot.api.deco": deco,
                        "robot.api.logger": logger, "robot.api.exceptions": exceptions,
                        "robot.libraries": libraries, "robot.libraries.BuiltIn": builtin})


def encode(value):
    try:
        return _encode(value)
    except Exception:  # noqa: BLE001 - e.g. objects whose attribute access fails
        return _encode_ref(value)


def _encode_ref(value):
    ref = str(id(value))
    _REFS[ref] = value
    encoded = {"__ref__": ref, "repr": _safe_str(value), "type": type(value).__name__, "pyrepr": _safe_repr(value)}
    try:
        encoded["classes"] = [str(id(c)) for c in type(value).__mro__]
        encoded["kinds"] = [name for name, base in _ABC_NAMES if isinstance(value, base)]
    except Exception:  # noqa: BLE001
        pass
    try:
        str(value)
    except Exception as error:  # noqa: BLE001
        encoded["strerror"] = _error_message(error)
    try:
        encoded["mapping"] = _is_dict_like(value)
        encoded["getitem"] = hasattr(value, "__getitem__")
        encoded["setitem"] = callable(getattr(value, "__setitem__", None))
        encoded["rftype"] = _type_name(value)
    except Exception:  # noqa: BLE001
        pass
    return encoded


def _safe_repr(value):
    try:
        return repr(value)
    except Exception as error:  # noqa: BLE001
        return f"<Unrepresentable object {type(value).__name__}. Error: {_error_message(error)}>"


def _encode(value):
    if isinstance(value, enum.Enum):
        type_ref = str(id(type(value)))
        _REFS[type_ref] = type(value)
        return {"__enum__": [type_ref, type(value).__name__, value.name, encode(value.value),
                             isinstance(value, int)]}
    if type(value) in (pathlib.Path, pathlib.PosixPath, pathlib.WindowsPath):
        return {"__path__": str(value)}
    if type(value) in (pathlib.PurePath, pathlib.PurePosixPath, pathlib.PureWindowsPath):
        return {"__path__": str(value), "pure": True}
    if type(value) is decimal.Decimal:
        return {"__decimal__": str(value)}
    if type(value) is bytearray:
        return {"__bytearray__": base64.b64encode(bytes(value)).decode("ascii")}
    if type(value) is int and not -2**63 <= value < 2**63:
        return {"__bigint__": str(value)}  # Python integers are unbounded.
    if value is None or isinstance(value, (bool, int, float, str)):
        if isinstance(value, float) and value != value:
            return {"__float__": "nan"}
        if isinstance(value, float) and value in (float("inf"), float("-inf")):
            return {"__float__": "inf" if value > 0 else "-inf"}
        return value
    if type(value) is bytes:
        return {"__bytes__": base64.b64encode(value).decode("ascii")}
    if isinstance(value, tuple):
        return {"__tuple__": [encode(v) for v in value]}
    if _is_secret_type(type(value)):
        return {"__secret__": encode(value.value)}
    if type(value) in (set, frozenset):
        return {"__set__": [encode(v) for v in value], "frozen": type(value) is frozenset}
    if type(value) is datetime.datetime and value.tzinfo is None:
        return {"__datetime__": [value.year, value.month, value.day, value.hour, value.minute,
                                 value.second, value.microsecond]}
    if type(value) is datetime.date:
        return {"__date__": [value.year, value.month, value.day]}
    if type(value) is datetime.timedelta:
        return {"__timedelta__": (value.days * 86400 + value.seconds) * 1000000 + value.microseconds}
    try:
        if isinstance(value, (list, set, frozenset, type({}.keys()), type({}.values()), type({}.items()),
                              collections.abc.KeysView, collections.abc.ValuesView)):
            return [encode(v) for v in value]
        if isinstance(value, dict):
            encoded = {"__dict__": [[encode(k), encode(v)] for k, v in value.items()]}
            if type(value).__name__ in ("DotDict", "_DotDict"):
                encoded["dot"] = True
            return encoded
    except Exception:  # noqa: BLE001 - objects that fail to iterate stay Python objects
        pass
    return _encode_ref(value)


_DECODED = {}


def _secret_class():
    try:
        return sys.modules["robot.api.types"].Secret
    except (KeyError, AttributeError):
        try:
            from robot.api.types import Secret
            return Secret
        except ImportError:
            return Secret


def decode(value):
    if isinstance(value, dict) and "oid" in value:
        # The same Go object is decoded to the same Python object within one request.
        oid = value["oid"]
        if oid not in _DECODED:
            if "__list__" in value:
                _DECODED[oid] = result = []
                result.extend(decode(v) for v in value["__list__"])
            elif "__tuple__" in value:
                _DECODED[oid] = tuple(decode(v) for v in value["__tuple__"])
            elif "__set__" in value:
                items = [decode(v) for v in value["__set__"]]
                _DECODED[oid] = frozenset(items) if value.get("frozen") else set(items)
            else:
                items = [(decode(k), decode(v)) for k, v in value["__dict__"]]
                _DECODED[oid] = _DotDict(items) if value.get("dot") else dict(items)
        return _DECODED[oid]
    if isinstance(value, dict) and "__slice__" in value:
        return slice(*[decode(v) for v in value["__slice__"]])
    if isinstance(value, list):
        return [decode(v) for v in value]
    if isinstance(value, dict):
        if "__ref__" in value:
            return _REFS[value["__ref__"]]
        if "__bytes__" in value:
            return base64.b64decode(value["__bytes__"])
        if "__tuple__" in value:
            return tuple(decode(v) for v in value["__tuple__"])
        if "__bigint__" in value:
            return int(value["__bigint__"])
        if "__enum__" in value:
            return getattr(_REFS[value["__enum__"][0]], value["__enum__"][1])
        if "__path__" in value:
            return (pathlib.PurePath if value.get("pure") else pathlib.Path)(value["__path__"])
        if "__decimal__" in value:
            return decimal.Decimal(value["__decimal__"])
        if "__bytearray__" in value:
            return bytearray(base64.b64decode(value["__bytearray__"]))
        if "__secret__" in value:
            return _secret_class()(decode(value["__secret__"]))
        if "__generator__" in value:
            return eval("(item for item in items)", {"items": [decode(v) for v in value["__generator__"]]})
        if "__set__" in value:
            items = [decode(v) for v in value["__set__"]]
            return frozenset(items) if value.get("frozen") else set(items)
        if "__datetime__" in value:
            return datetime.datetime(*value["__datetime__"])
        if "__date__" in value:
            return datetime.date(*value["__date__"])
        if "__timedelta__" in value:
            return datetime.timedelta(microseconds=value["__timedelta__"])
        if "__float__" in value:
            return float(value["__float__"])
        if "__dict__" in value:
            items = [(decode(k), decode(v)) for k, v in value["__dict__"]]
            return _DotDict(items) if value.get("dot") else dict(items)
    return value


class _DotDict(dict):
    """Robot Framework DotDict stand-in: nested dictionaries are DotDicts too."""

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        for key, value in self.items():
            dict.__setitem__(self, key, _dot_nested(value))

    def __getattr__(self, key):
        try:
            return self[key]
        except KeyError:
            raise AttributeError(key)

    def __setattr__(self, key, value):
        self[key] = value


def _dot_nested(value):
    if isinstance(value, _DotDict) or type(value).__name__ == "DotDict":
        return value
    if isinstance(value, dict):
        return _DotDict(value)
    if isinstance(value, list):
        value[:] = [_dot_nested(item) for item in value]
    return value


def _dot_tree(value):
    if isinstance(value, dict):
        return _DotDict((k, _dot_tree(v)) for k, v in value.items())
    if isinstance(value, (list, tuple)):
        return [_dot_tree(v) for v in value]
    return value


def _import_by_path(path):
    """robot.utils.Importer._import_by_path: the module's directory is on
    sys.path while the module is imported."""
    if path.endswith(os.sep + "__init__.py"):
        path = os.path.dirname(path)
    module_dir, module_file = os.path.split(path)
    module_name = os.path.splitext(module_file)[0]
    if "." in module_name:
        raise _PlainImportError("Module name cannot contain dots when importing by path.")
    existing = sys.modules.get(module_name)
    if existing is not None:
        source = getattr(existing, "__file__", None)
        imported_from = os.path.dirname(source) if source else None
        if source and os.path.basename(source).startswith("__init__."):
            imported_from = os.path.dirname(imported_from)
        if not source or os.path.normcase(os.path.normpath(imported_from)) != os.path.normcase(module_dir):
            del sys.modules[module_name]
    sys.path.insert(0, module_dir)
    try:
        return importlib.import_module(module_name)
    finally:
        try:
            sys.path.remove(module_dir)
        except ValueError:
            pass


class _PlainImportError(Exception):
    ROBOT_SUPPRESS_NAME = True


def _possible_class(module, name=None):
    """Importer._get_possible_class: a class matching the module name or the
    only @library decorated class defined in the module."""
    if not inspect.ismodule(module):
        return module
    cls = getattr(module, name or module.__name__, None)
    if inspect.isclass(cls):
        return cls
    classes = [c for _, c in inspect.getmembers(
        module, lambda item: inspect.isclass(item) and hasattr(item, "ROBOT_AUTO_KEYWORDS")
        and item.__module__ == module.__name__)]
    return classes[0] if len(classes) == 1 else module


def _import(name, args, base_dirs):
    for d in base_dirs:
        if d and d not in sys.path:
            sys.path.insert(0, d)
    if name.endswith(".py") or os.sep in name or "/" in name:
        target = _possible_class(_import_by_path(os.path.normpath(os.path.abspath(name))))
    elif "." not in name:
        target = _possible_class(importlib.import_module(name))
    else:
        # DottedImporter: the last part is an attribute of the parent.
        parent_name, lib_name = name.rsplit(".", 1)
        parent = __import__(parent_name, fromlist=[lib_name])
        try:
            imported = getattr(parent, lib_name)
        except AttributeError:
            raise _PlainImportError(f"Module '{parent_name}' does not contain '{lib_name}'.")
        target = _possible_class(imported, lib_name)
    if not (inspect.isclass(target) or inspect.ismodule(target)):
        raise _PlainImportError(f"Expected class or module, got {_type_name(target)}.")
    if inspect.isclass(target):
        pos, named = _init_arguments(target, args)
        return target(*pos, **named), (target, pos, named)
    return target, None


def _init_arguments(target, args):
    """Library init arguments are resolved and converted by the engine."""
    return _arguments(target, "Library")


def _library_scope(factory):
    """TestLibrary.scope: module libraries are always GLOBAL."""
    if factory is None:
        return "GLOBAL"
    scope = str(getattr(factory[0], "ROBOT_LIBRARY_SCOPE", "TEST") or "TEST").upper()
    if scope == "GLOBAL":
        return "GLOBAL"
    if scope in ("SUITE", "TESTSUITE", "TEST SUITE"):
        return "SUITE"
    return "TEST"


def _instance(handle):
    """TestLibrary.instance: a cleared instance is recreated on access."""
    libraries = _STATE["libraries"]
    lib = libraries[handle]
    info = _STATE["scopes"].get(handle)
    if lib is None and info is not None:
        cls, pos, named = info["factory"]
        lib = libraries[handle] = cls(*pos, **named)
    return lib


def _scope_event(handle, event):
    """Scope managers of robot.running.libraryscopes. Returns library listener
    actions ("register", "unregister" and "error") for the engine."""
    actions = []
    info = _STATE["scopes"].get(handle)
    scope = info["scope"] if info is not None else "GLOBAL"
    libraries = _STATE["libraries"]
    if scope == "GLOBAL":
        if event == "start_suite":
            _register_listeners(handle, actions)
        elif event == "end_suite":
            _unregister_listeners(handle, actions)
        elif event == "close_global":
            _register_listeners(handle, actions)
            _unregister_listeners(handle, actions, close=True)
        return actions
    if event == "start_suite":
        info["cache"].append(libraries[handle])
        libraries[handle] = None
        _register_listeners(handle, actions)
    elif event == "end_suite":
        _unregister_listeners(handle, actions, close=True)
        if info["cache"]:
            libraries[handle] = info["cache"].pop()
    elif scope == "TEST" and event == "start_test":
        _unregister_listeners(handle, actions)
        info["cache"].append(libraries[handle])
        libraries[handle] = None
        _register_listeners(handle, actions)
    elif scope == "TEST" and event == "end_test":
        _unregister_listeners(handle, actions, close=True)
        if info["cache"]:
            libraries[handle] = info["cache"].pop()
        _register_listeners(handle, actions)
    return actions


def _library_listeners(handle):
    """TestLibrary.listeners: whether the library has listeners is checked
    from the first instance."""
    state = _STATE["listeners"].setdefault(handle, {"has": None})
    if state["has"] is None:
        state["has"] = getattr(_instance(handle), "ROBOT_LIBRARY_LISTENER", None) is not None
    if not state["has"]:
        return []
    listener = _instance(handle).ROBOT_LIBRARY_LISTENER
    return list(listener) if _is_list_like(listener) else [listener]


def _register_listeners(handle, actions):
    try:
        listeners = _library_listeners(handle)
        descriptors = [_listener_descriptor(listener, library=True) for listener in listeners]
    except Exception as err:
        _STATE["listeners"][handle] = {"has": False}
        actions.append(["error", f"Registering listeners failed: {_error(err)['message']}"])
        return
    if descriptors:
        actions.append(["register", descriptors])


def _unregister_listeners(handle, actions, close=False):
    try:
        has = bool(_library_listeners(handle))
    except Exception:
        has = False
    if has:
        actions.append(["unregister", close])


_LISTENER_EVENTS = ("start_suite", "end_suite", "start_test", "end_test", "start_keyword", "end_keyword",
                    "log_message", "message", "output_file", "log_file", "report_file", "xunit_file", "close")


def _listener_descriptor(listener, library=False, args=(), paths=()):
    """ListenerFacade: import string listeners and describe the events."""
    if isinstance(listener, str):
        name, largs = _split_args_from_name_or_path(listener)
        listener, _ = _import(name, largs, [])
    libraries = _STATE["libraries"]
    handle = str(len(libraries) + 1)
    libraries[handle] = listener
    version = getattr(listener, "ROBOT_LISTENER_API_VERSION", 3)
    try:
        version = int(version)
    except (TypeError, ValueError):
        raise ValueError(f"Listener '{_listener_name(listener)}' uses unsupported API version '{version}'.")
    if version not in (2, 3):
        raise ValueError(f"Listener '{_listener_name(listener)}' uses unsupported API version '{version}'.")
    events = []
    for event in _LISTENER_EVENTS:
        method = None
        candidates = [event, "".join([event.split("_")[0]] + [t.capitalize() for t in event.split("_")[1:]])]
        if library:
            candidates += ["_" + c for c in candidates]
        for candidate in candidates:
            attr = getattr(listener, candidate, None)
            if callable(attr):
                method = candidate
                break
        if method:
            events.append(event)
            _STATE["listener_methods"][(handle, event)] = method
    return {"handle": handle, "version": version, "events": events}


def _split_args_from_name_or_path(name):
    """robot.utils.split_args_from_name_or_path."""
    if os.path.exists(name):
        return name, []
    sep = ";" if ";" in name else ":"
    if sep == ":" and len(name) > 2 and name[1] == ":" and name[2] in "/\\":
        head, *args = name[2:].split(sep)
        return name[:2] + head, args
    head, *args = name.split(sep)
    return head, args


def _listener_name(listener):
    return getattr(listener, "__name__", None) or type(listener).__name__


def _printable_name(string, code_style=False):
    """robot.utils.printable_name."""
    if code_style and "_" in string:
        string = string.replace("_", " ")
    parts = string.split()
    if code_style and len(parts) == 1 and not (string.isalpha() and string.islower()):
        parts = _split_camel_case(parts[0])
    return " ".join(part[0].upper() + part[1:] for part in parts)


def _split_camel_case(string):
    tokens, token = [], []
    for prev, char, nxt in zip(" " + string, string, string[1:] + " "):
        if prev.isdigit():
            boundary = not char.isdigit()
        elif char.isupper():
            boundary = nxt.islower() or prev.isalpha() and not prev.isupper()
        else:
            boundary = char.isdigit()
        if boundary:
            if token:
                tokens.append("".join(token))
            token = [char]
        else:
            token.append(char)
    if token:
        tokens.append("".join(token))
    return tokens


def _static_candidate(owner, name):
    """Return the attribute without triggering properties, or raise."""
    try:
        candidate = inspect.getattr_static(owner, name)
    except AttributeError:
        candidate = getattr(owner, name)
    if isinstance(candidate, (classmethod, staticmethod)):
        candidate = candidate.__func__
    return candidate


def _is_included(owner, name):
    """ClassLibrary/ModuleLibrary keyword selection (_is_included)."""
    auto = getattr(owner, "ROBOT_AUTO_KEYWORDS", True)
    if auto and name[:1] != "_":
        return True
    try:
        return hasattr(_static_candidate(owner, name), "robot_name")
    except BaseException:
        return False


def _is_keyword(owner, name, attr):
    if getattr(attr, "robot_not_keyword", False):
        return False
    if not (inspect.isroutine(attr) or isinstance(attr, functools.partial)):
        return False
    if inspect.ismodule(owner):
        # ModuleLibrary: __all__ limits the names, but imported functions
        # are keywords too.
        allowed = getattr(owner, "__all__", None)
        return allowed is None or name in allowed
    return True


def _spec(func):
    try:
        sig = inspect.signature(func)
    except (TypeError, ValueError):
        return {"positional": [], "defaults": [], "varargs": "args", "kwargs": "", "named_only": [], "types": {}}
    spec = {"positional": [], "defaults": [], "varargs": "", "kwargs": "", "named_only": [], "types": {},
            "positional_only": 0}
    for p in sig.parameters.values():
        if p.kind == p.POSITIONAL_ONLY:
            spec["positional_only"] += 1
        if p.kind in (p.POSITIONAL_ONLY, p.POSITIONAL_OR_KEYWORD):
            spec["positional"].append(p.name)
        elif p.kind == p.VAR_POSITIONAL:
            spec["varargs"] = p.name
        elif p.kind == p.KEYWORD_ONLY:
            spec["named_only"].append(p.name)
        elif p.kind == p.VAR_KEYWORD:
            spec["kwargs"] = p.name
        if p.default is not p.empty:
            spec["defaults"].append([p.name, encode(p.default) if isinstance(p.default, (str, int, float, bool, type(None))) else str(p.default)])
        if p.annotation is not p.empty:
            ann = p.annotation
            spec["types"][p.name] = ann if isinstance(ann, str) else getattr(ann, "__name__", str(ann))
    return spec


def _type_name(value):
    """robot.utils.type_name."""
    typ = value if isinstance(value, type) else type(value)
    if issubclass(typ, io.IOBase):
        return "file"
    names = {str: "string", bool: "boolean", int: "integer", type(None): "None", dict: "dictionary"}
    return names.get(typ, typ.__name__.strip("_"))


def _is_list_like(item):
    try:
        if isinstance(item, (str, bytes, bytearray, collections.UserString, io.IOBase)):
            return False
    except AttributeError:
        return False
    return isinstance(item, collections.abc.Iterable)


def _is_dict_like(item):
    try:
        return isinstance(item, collections.abc.Mapping)
    except AttributeError:
        return False


def _static_tags(attr):
    """StaticKeywordCreator.get_tags: returns (tags, error)."""
    tags = getattr(attr, "robot_tags", ())
    if isinstance(tags, (str, bytes)) or not hasattr(tags, "__iter__"):
        return [], "Expected tags to be list-like, got %s." % _type_name(tags)
    return [str(t) for t in tags], None


# --- Type descriptions (introspection only; conversion happens in the engine) ---

try:
    from types import UnionType as _UnionType
except ImportError:  # Python < 3.10
    _UnionType = typing.Union
try:
    from typing import TypeAliasType as _TypeAliasType
except ImportError:  # Python < 3.12
    _TypeAliasType = type("TypeAliasType", (), {})
try:
    from typing import NoDefault as _NoDefault
except ImportError:  # Python < 3.13
    _NoDefault = None

_TYPEDDICT_TYPES = (type(typing.TypedDict("_Dummy", {})),)
try:
    from typing_extensions import TypedDict as _ExtTypedDict
    _TYPEDDICT_TYPES += (type(_ExtTypedDict("_Dummy", {})),)
except ImportError:
    pass


class Secret:
    """Stand-in for robot.api.types.Secret when Robot Framework is not installed."""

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


# Exact types and the engine's standard kinds, then abstract base classes in
# the order Robot Framework's converters check them.
_EXACT_KINDS = {
    typing.Any: "any", object: "object", str: "str", bool: "bool", int: "int", float: "float",
    decimal.Decimal: "decimal", bytes: "bytes", bytearray: "bytearray", datetime.datetime: "datetime",
    datetime.date: "date", datetime.timedelta: "timedelta", pathlib.Path: "path", type(None): "none",
    collections.abc.Sequence: "sequence", list: "list", tuple: "tuple", collections.abc.Mapping: "mapping",
    dict: "dict", set: "set", frozenset: "frozenset", typing.Union: "union", typing.Literal: "literal",
}
_ABC_KINDS = [
    (str, "str"), (numbers.Integral, "int"), (numbers.Real, "float"), (decimal.Decimal, "decimal"),
    (bytes, "bytes"), (bytearray, "bytearray"), (datetime.datetime, "datetime"), (datetime.date, "date"),
    (datetime.timedelta, "timedelta"), (os.PathLike, "path"), (collections.abc.Sequence, "sequence"),
    (list, "list"), (tuple, "tuple"), (collections.abc.Mapping, "mapping"), (dict, "dict"),
    (collections.abc.Set, "set"), (frozenset, "frozenset"),
]


_ABC_NAMES = [
    ("Integral", numbers.Integral), ("Rational", numbers.Rational), ("Real", numbers.Real),
    ("Complex", numbers.Complex), ("Number", numbers.Number), ("Sequence", collections.abc.Sequence),
    ("MutableSequence", collections.abc.MutableSequence), ("Mapping", collections.abc.Mapping),
    ("MutableMapping", collections.abc.MutableMapping), ("Set", collections.abc.Set),
    ("MutableSet", collections.abc.MutableSet), ("Collection", collections.abc.Collection),
    ("PathLike", os.PathLike), ("PurePath", pathlib.PurePath),
]


def _coerce(value, kind):
    """Converts a foreign object to a standard value (float(), list(), ...)."""
    if kind == "float":
        return float(value)
    if kind == "int":
        return int(value)
    if kind == "str":
        return str(value)
    if kind == "list":
        return list(value)
    if kind == "dict":
        return dict(value)
    raise TypeError(f"Cannot coerce to {kind}.")


def _type_repr(typ, nested=True):
    if typ is type(None):
        return "None"
    if typ is Ellipsis:
        return "..."
    if typing.get_origin(typ) in (typing.Union, _UnionType):
        return " | ".join(_type_repr(a) for a in typing.get_args(typ)) if nested else "Union"
    name = getattr(typ, "__name__", None)
    if name is None:
        name = getattr(typ, "_name", None) or (
            _type_repr(typing.get_origin(typ), False) if typing.get_origin(typ) else str(typ))
    if nested:
        args = [repr(a) if isinstance(a, str) else _type_repr(a) for a in typing.get_args(typ)]
        if args:
            return f"{name}[{', '.join(args)}]"
    return name


class _Describer:
    """Describes Python type hints for the engine's TypeInfo."""

    def __init__(self, converters=None):
        self.converters = converters or []
        self.aliases = {}

    def hint(self, hint, sequence_is_union=False):
        if isinstance(hint, str):
            return {"string": hint}
        if isinstance(hint, typing.ForwardRef):
            return {"string": hint.__forward_arg__}
        if isinstance(hint, _TypeAliasType):
            return self.alias(hint, ())
        origin = typing.get_origin(hint)
        if isinstance(origin, _TypeAliasType):
            return self.alias(origin, typing.get_args(hint))
        if isinstance(hint, (list, tuple)) and not origin:
            if sequence_is_union:
                return {"kind": "union", "name": "Union", "nested": [self.hint(h, True) for h in hint]}
            if isinstance(hint, list):
                items = [t.__name__ if isinstance(t, type) else repr(t) for t in hint]
                return {"kind": "", "name": f"[{', '.join(items)}]"}
        if hint is None:
            hint = type(None)
        custom = self.custom(hint)
        if custom:
            return custom
        if isinstance(hint, _TYPEDDICT_TYPES):
            try:
                hints = typing.get_type_hints(hint)
            except Exception:
                hints = dict(getattr(hint, "__annotations__", {}))
            return {"kind": "typeddict", "name": hint.__name__,
                    "items": [[k, self.hint(v)] for k, v in hints.items()],
                    "required": sorted(getattr(hint, "__required_keys__", ()))}
        if origin:
            args = typing.get_args(hint)
            if origin in (typing.Union, _UnionType):
                return {"kind": "union", "name": "Union", "nested": [self.hint(a) for a in args]}
            if origin is typing.Literal:
                return {"kind": "literal", "name": "Literal", "nested": [self.literal(a) for a in args]}
            desc = self.hint(origin)
            desc["name"] = _type_repr(hint, nested=False)
            desc["nested"] = [self.hint(a) for a in args] if args else None
            return desc
        if hint is Ellipsis:
            return {"kind": "ellipsis", "name": "..."}
        if hint is typing.Union:
            return {"kind": "union", "name": "Union", "nested": []}
        if _is_secret_type(hint):
            return {"kind": "secret", "name": "Secret"}
        if isinstance(hint, type) and issubclass(hint, enum.Enum):
            type_ref = str(id(hint))
            _REFS[type_ref] = hint
            return {"kind": "enum", "name": hint.__name__, "type": type_ref, "int": issubclass(hint, int),
                    "members": [[name, encode(member.value)] for name, member in hint.__members__.items()]}
        try:
            kind = _EXACT_KINDS.get(hint)
        except TypeError:
            kind = None
        desc = {}
        if hint in (collections.abc.Sequence, collections.abc.Mapping):
            desc["abc"] = hint.__name__
        if kind is None and isinstance(hint, type):
            kind = next((k for base, k in _ABC_KINDS if issubclass(hint, base)), "")
            if kind:
                # isinstance checks use the hint itself (abstract base classes, subclasses).
                desc["abc"] = next((n for n, base in _ABC_NAMES if base is hint), "") or (
                    "PurePath" if issubclass(hint, pathlib.PurePath) and not issubclass(hint, pathlib.Path)
                    else "exact:" + hint.__name__)
                desc["mutable"] = issubclass(hint, (collections.abc.MutableSequence, collections.abc.MutableMapping,
                                                    collections.abc.MutableSet))
        name = "Any" if hint is typing.Any else _type_repr(hint) if isinstance(hint, type) else str(hint)
        desc.update(kind=kind or "", name=name)
        if isinstance(hint, type):
            desc["class"] = str(id(hint))
        return desc

    def literal(self, value):
        if isinstance(value, enum.Enum):
            return {"kind": "literal_value", "name": value.name, "value": encode(value),
                    "enum": self.hint(type(value))}
        if not isinstance(value, (int, str, bytes, bool, type(None))):
            return {"kind": "literal_value", "name": repr(value), "invalid": _type_name(value)}
        return {"kind": "literal_value", "name": repr(value), "value": encode(value)}

    def custom(self, hint):
        if not isinstance(hint, type):
            return None
        for index, (typ, accepts, _) in enumerate(self.converters):
            if issubclass(hint, typ):
                return {"kind": "custom", "name": _type_name(typ), "converter": index}
        return None

    def alias(self, alias, args):
        """Type aliases (type statement): resolved here, recursion marked."""
        key = (id(alias), tuple(id(a) for a in args))
        if key in self.aliases:
            if self.aliases[key] is None:
                return {"kind": "recursive", "name": alias.__name__, "id": f"{key}"}
            return self.aliases[key]
        self.aliases[key] = None
        try:
            value = alias.__value__
            params = getattr(alias, "__type_params__", ()) or ()
            if args or params:
                mapping = dict(zip(params, args))
                for var in params[len(args):]:
                    default = getattr(var, "__default__", _NoDefault)
                    if _NoDefault is not None and default is not _NoDefault:
                        mapping[var] = default
                value = self.substitute(value, mapping)
        except Exception as err:
            raise _TypeDescriptionError(f"Resolving type alias '{alias.__name__}' failed: {_error_message(err)}")
        desc = self.hint(value)
        desc = dict(desc, alias=alias.__name__ + (f"[{', '.join(_type_repr(a) for a in args)}]" if args else ""),
                    alias_id=f"{key}")
        self.aliases[key] = desc
        return desc

    def substitute(self, value, mapping):
        if isinstance(value, typing.TypeVar):
            if value not in mapping:
                raise ValueError(f"Type variable '{value.__name__}' has not value.")
            return mapping[value]
        origin = typing.get_origin(value)
        if origin:
            args = tuple(self.substitute(a, mapping) for a in typing.get_args(value))
            origin = typing.Union if origin is _UnionType else origin
            return origin[args]
        return value


class _TypeDescriptionError(Exception):
    ROBOT_SUPPRESS_NAME = True


def _argument_types(func):
    """Raw type information of a keyword: robot_types or annotations."""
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


def _describe_types(types, describer):
    """Describes robot_types / annotations: None, a mapping or a list."""
    if types is None:
        return None
    if not types:
        return {"kind": "dict", "items": []}
    if _is_dict_like(types):
        return {"kind": "dict", "items": [[str(k), describer.hint(v, sequence_is_union=True)]
                                          for k, v in types.items() if k != "return"]}
    if _is_list_like(types):
        return {"kind": "list", "items": [describer.hint(v, sequence_is_union=True) if v else None
                                          for v in types]}
    return {"kind": "invalid", "name": _type_name(types)}


def _describe_defaults(defaults, describer):
    """Types of default values that are not strings or None."""
    result = {}
    for name, value in defaults.items():
        if not isinstance(value, (str, type(None))):
            result[name] = describer.hint(type(value))
    return result


_DESCRIBER = [None]


def _add_type_info(spec, func, types=None, defaults=None):
    """Adds type descriptions to a keyword specification."""
    describer = _DESCRIBER[0] or _Describer()
    spec["type_info"] = _describe_types(_argument_types(func) if func is not None else types, describer)
    if defaults is None:
        try:
            defaults = {p.name: p.default for p in inspect.signature(func).parameters.values()
                        if p.default is not p.empty}
        except (TypeError, ValueError):
            defaults = {}
    spec["default_types"] = _describe_defaults(defaults, describer)
    return spec


def _arguments(func, kind, name=None):
    """Asks the engine to resolve and convert arguments for calling func."""
    spec = _add_type_info(_spec(func), func)
    result = _callback("arguments", spec=spec, kind=kind, name=name)
    return [decode(a) for a in result["args"]], {k: decode(v) for k, v in result["kwargs"]}


def _static_entry(name, kw_name, attr):
    tags, error = _static_tags(attr)
    try:
        inspect.signature(attr)
    except TypeError as err:  # PythonArgumentParser: not callable
        error = str(err)
    except ValueError:
        pass
    entry = {"name": kw_name, "method": name, "spec": _spec(attr), "doc": inspect.getdoc(attr) or "", "tags": tags}
    if not error:
        try:
            _add_type_info(entry["spec"], attr)
        except _TypeDescriptionError as err:
            error = str(err)
    if error:
        entry["error"] = error
    return entry


class _DynamicError(Exception):
    """robot.errors.DataError raised by dynamic API handling."""


class _PlainError(Exception):
    """Library errors reported as is (no 'Importing library failed' prefix)."""
    GOROBOT_PLAIN = True
    ROBOT_SUPPRESS_NAME = True


def _dynamic_method(lib, underscore_name):
    """DynamicMethod._get_method: snake_case or camelCase variant."""
    tokens = underscore_name.split("_")
    camel = "".join([tokens[0]] + [t.capitalize() for t in tokens[1:]])
    for name in (underscore_name, camel):
        try:
            method = getattr(lib, name, None)
        except Exception:
            method = None
        if callable(method):
            return method
    return None


def _call_dynamic(method, *args):
    try:
        result = method(*args)
        if inspect.iscoroutine(result) and not _loop_running():
            result = _run_async(result)
        return result
    except Exception as err:
        raise _DynamicError(f"Calling dynamic method '{method.__name__}' failed: {_error(err)['message']}")


def _to_string(method, value, allow_tuple=False, allow_none=False):
    if isinstance(value, str):
        return value
    if isinstance(value, bytes):
        try:
            return value.decode("UTF-8")
        except UnicodeError as err:
            raise _DynamicError(f"Calling dynamic method '{method.__name__}' failed: {_error_message(err)}")
    if allow_tuple and _is_list_like(value) and len(value) > 0:
        return tuple(value)
    if allow_none and value is None:
        return value
    allowed = "a string or a non-empty tuple" if allow_tuple else "a string"
    raise _DynamicError(f"Calling dynamic method '{method.__name__}' failed: "
                        f"Return value must be {allowed}, got {_type_name(value)}.")


def _to_list_of_strings(method, value, allow_tuples=False):
    items = () if value is None else value
    if not _is_list_like(items):
        items = None
    result = []
    for item in items or ():
        if isinstance(item, (str, bytes)) or (allow_tuples and _is_list_like(item) and len(item) > 0):
            result.append(_to_string(method, item, allow_tuples))
        else:
            items = None
            break
    if items is None:
        allowed = "strings or non-empty tuples" if allow_tuples else "strings"
        raise _DynamicError(f"Calling dynamic method '{method.__name__}' failed: "
                            f"Return value must be a list of {allowed}, got {_type_name(value)}.")
    return result


def _library_name(lib):
    return lib.__name__ if inspect.ismodule(lib) else type(lib).__name__


def _keyword_names(lib, getter):
    """GetKeywordNames with DynamicKeywordCreator.get_keyword_names errors."""
    try:
        names = _to_list_of_strings(getter, _call_dynamic(getter))
    except _DynamicError as err:
        raise _PlainError(f"Getting keyword names from library '{_library_name(lib)}' failed: {err}")
    return list(dict.fromkeys(names))


def _supports_named_args(runner):
    try:
        return len([p for p in inspect.signature(runner).parameters.values()
                    if p.kind in (p.POSITIONAL_ONLY, p.POSITIONAL_OR_KEYWORD)]) == 3
    except (TypeError, ValueError):
        return False


def _keywords(lib):
    getter = _dynamic_method(lib, "get_keyword_names")
    runner = _dynamic_method(lib, "run_keyword")
    result = []
    if callable(getter) and not callable(runner):
        # Hybrid library: names come from get_keyword_names, methods are normal.
        for name in _keyword_names(lib, getter):
            try:
                attr = getattr(lib, name)
            except Exception:
                continue
            if not callable(attr) or getattr(attr, "robot_not_keyword", False):
                continue
            kw_name = getattr(attr, "robot_name", None) or _printable_name(name, code_style=True)
            result.append(_static_entry(name, kw_name, attr))
        return result
    if callable(getter) and callable(runner):
        named_support = _supports_named_args(runner)
        for name in _keyword_names(lib, getter):
            entry = {"name": _printable_name(name, code_style=True), "method": "__dynamic__:" + name,
                     "spec": _dynamic_spec(["*varargs"]), "doc": "", "tags": [],
                     "dynamic": True, "named_support": named_support}
            try:
                arg_getter = _dynamic_method(lib, "get_keyword_arguments")
                args = _call_dynamic(arg_getter, name) if arg_getter else None
                if args is None:
                    args = ["*varargs", "**kwargs"] if named_support else ["*varargs"]
                else:
                    args = _to_list_of_strings(arg_getter, args, allow_tuples=True)
                spec = _dynamic_spec(args, strict=True)
                if not named_support:
                    prefix = f"Too few '{runner.__name__}' method parameters to support "
                    if spec["named_only"]:
                        raise _DynamicError(prefix + "named-only arguments.")
                    if spec["kwargs"]:
                        raise _DynamicError(prefix + "free named arguments.")
                entry["spec"] = spec
                defaults = {}
                for a in args:
                    if isinstance(a, tuple) and len(a) == 2:
                        defaults[a[0]] = a[1]
                types_getter = _dynamic_method(lib, "get_keyword_types")
                _add_type_info(spec, None, types=_call_dynamic(types_getter, name) if types_getter else {},
                               defaults=defaults)
                tag_getter = _dynamic_method(lib, "get_keyword_tags")
                if tag_getter:
                    entry["tags"] = _to_list_of_strings(tag_getter, _call_dynamic(tag_getter, name))
                doc_getter = _dynamic_method(lib, "get_keyword_documentation")
                if doc_getter:
                    entry["doc"] = _to_string(doc_getter, _call_dynamic(doc_getter, name) or "")
            except (_DynamicError, _TypeDescriptionError) as err:
                entry["error"] = str(err)
            result.append(entry)
        return result
    for name in dir(lib):
        if not _is_included(lib, name):
            continue
        if not inspect.ismodule(lib):
            # StaticKeywordCreator._pre_validate_method: never touch properties.
            try:
                candidate = inspect.getattr_static(lib, name)
            except AttributeError:
                candidate = None
            if isinstance(candidate, classmethod):
                candidate = candidate.__func__
            if candidate is not None and (isinstance(candidate, functools.cached_property)
                                          or not inspect.isroutine(candidate)):
                continue
        try:
            attr = getattr(lib, name)
        except Exception:
            continue
        if not _is_keyword(lib, name, attr):
            continue
        kw_name = getattr(attr, "robot_name", None) or _printable_name(name, code_style=True)
        result.append(_static_entry(name, kw_name, attr))
    return result


def _dynamic_spec(args, strict=False):
    """DynamicArgumentParser.parse; with strict, invalid specs raise errors."""
    if strict:
        _validate_dynamic_spec(args)
    spec = {"positional": [], "defaults": [], "varargs": "", "kwargs": "", "named_only": [], "types": {},
            "positional_only": 0}
    named_only_seen = False
    for a in args or []:
        if isinstance(a, tuple):
            if not (len(a) in (1, 2) and isinstance(a[0], str) and not (a[0].startswith("*") and len(a) == 2)):
                continue
            name, default = a[0], a[1] if len(a) == 2 else _NOT_SET
        elif "=" in a:
            name, default = a.split("=", 1)
        else:
            name, default = a, _NOT_SET
        target = "named_only" if named_only_seen else "positional"
        if spec["kwargs"]:
            continue
        if name == "/":
            spec["positional_only"] = len(spec["positional"])
        elif default is not _NOT_SET:
            spec[target].append(name)
            spec["defaults"].append([name, encode(default)])
        elif name.startswith("**"):
            spec["kwargs"] = name[2:]
        elif name.startswith("*"):
            if not named_only_seen and name != "*":
                spec["varargs"] = name[1:]
            named_only_seen = True
        else:
            spec[target].append(name)
    return spec


_NOT_SET = object()


def _validate_dynamic_spec(arguments):
    """ArgumentSpecParser.parse validation for DynamicArgumentParser."""
    def error(message):
        raise _DynamicError(f"Invalid argument specification: {message}")
    var_named = False
    named_only_seen = positional_only_seen = False
    defaults = False
    for arg in arguments:
        default = _NOT_SET
        if isinstance(arg, tuple):
            if not (len(arg) in (1, 2) and isinstance(arg[0], str)
                    and not (arg[0].startswith("*") and len(arg) == 2)):
                error(f'Invalid argument "{arg}".')
            if len(arg) == 2:
                default = arg[1]
            arg = arg[0]
        elif "=" in arg:
            arg, default = arg.split("=", 1)
        if var_named:
            error("Only last argument can be kwargs.")
        elif arg == "/":
            if positional_only_seen:
                error("Too many positional-only separators.")
            if named_only_seen:
                error("Positional-only separator must be before named-only arguments.")
            positional_only_seen = True
            defaults = False
        elif default is not _NOT_SET:
            defaults = True
        elif arg[:2] == "**":
            var_named = True
        elif arg[:1] == "*":
            if named_only_seen:
                error("Cannot have multiple varargs.")
            named_only_seen = True
        elif defaults and not named_only_seen:
            error("Non-default argument after default arguments.")


class _EvaluationNamespace(dict):
    """robot.variables.evaluation.EvaluationNamespace."""

    def __init__(self, store, namespace):
        super().__init__(namespace)
        self.store = store

    def __getitem__(self, key):
        if key.startswith("RF_VAR_"):
            return self.store[key[7:]]
        return super().__getitem__(key)

    def __missing__(self, key):
        try:
            return __import__(key)
        except ImportError:
            raise KeyError(key)


def _evaluate(expression, store, namespace):
    import io
    import token
    import tokenize
    found = False
    started = False
    tokens = []
    prev = None
    for toknum, tokval, _, _, _ in tokenize.generate_tokens(io.StringIO(expression).readline):
        if started:
            if toknum == token.NAME:
                if tokval not in store:
                    raise NameError(f"Variable '${tokval}' not found.")
                tokval = "RF_VAR_" + tokval
                found = True
            else:
                tokens.append((prev, "$"))
            started = False
        if tokval == "$":
            started = True
            prev = toknum
        else:
            tokens.append((toknum, tokval))
    if found:
        expression = tokenize.untokenize(tokens).strip()
    namespace = dict(namespace)
    return eval(expression, namespace, _EvaluationNamespace(store, namespace))


_CONVERTERS = {}


def _library_converters(owner, library_name, handle):
    """ROBOT_LIBRARY_CONVERTERS validated like ConverterInfo.for_converter."""
    converters = getattr(owner, "ROBOT_LIBRARY_CONVERTERS", None)
    result = []
    if converters is None:
        return result
    if not _is_dict_like(converters):
        _log(f"Error in library '{library_name}': Argument converters must be given as a dictionary, "
             f"got {_type_name(converters)}.", "ERROR")
        return result
    for typ, converter in converters.items():
        try:
            result.append(_converter_info(typ, converter))
        except TypeError as err:
            _log(f"Error in library '{library_name}': {err}", "ERROR")
    _CONVERTERS[handle] = result
    return result


def _converter_info(typ, converter):
    if not isinstance(typ, type):
        raise TypeError(f"Custom converters must be specified using types, got {_type_name(typ)} {typ!r}.")
    if converter is None:
        def converter(arg):
            raise TypeError(f"Only {typ.__name__} instances are accepted, got {_type_name(arg)}.")
    if not callable(converter):
        raise TypeError(f"Custom converters must be callable, converter for {_type_name(typ)} "
                        f"is {_type_name(converter)}.")
    try:
        params = list(inspect.signature(converter).parameters.values())
    except (TypeError, ValueError):
        params = []
    hints_from = converter.__init__ if inspect.isclass(converter) else converter
    positional = [p for p in params if p.kind in (p.POSITIONAL_ONLY, p.POSITIONAL_OR_KEYWORD)]
    varargs = any(p.kind is p.VAR_POSITIONAL for p in params)
    required = [p.name for p in positional if p.default is p.empty]
    name = getattr(converter, "__name__", type(converter).__name__)
    if len(required) > 2:
        raise TypeError(f"Custom converters cannot have more than two mandatory arguments, "
                        f"'{name}' has {', '.join(repr(r) for r in required[:-1])} and {required[-1]!r}."
                        .replace('"', "'"))
    if not positional and not varargs:
        raise TypeError(f"Custom converters must accept one positional argument, '{name}' accepts none.")
    kwonly = sorted(p.name for p in params if p.kind is p.KEYWORD_ONLY and p.default is p.empty)
    if kwonly:
        quoted = [f"'{k}'" for k in kwonly]
        joined = quoted[0] if len(quoted) == 1 else ", ".join(quoted[:-1]) + " and " + quoted[-1]
        raise TypeError(f"Custom converters cannot have mandatory keyword-only arguments, '{name}' has {joined}.")
    accepts = ()
    first = positional[0] if positional else next((p for p in params if p.kind is p.VAR_POSITIONAL), None)
    try:
        hints = typing.get_type_hints(hints_from)
    except Exception:
        hints = getattr(hints_from, "__annotations__", {}) or {}
    hint = hints.get(first.name) if first is not None else None
    if hint is not None:
        accepts = typing.get_args(hint) if typing.get_origin(hint) in (typing.Union, _UnionType) else (hint,)
        accepts = tuple(type(None) if a is None else a for a in accepts if isinstance(a, type) or a is None)
    pass_library = len(required) == 2 or varargs
    return typ, accepts, (converter, pass_library)


def _run_converter(handle, index, value):
    typ, accepts, (converter, pass_library) = _CONVERTERS[handle][index]
    if isinstance(value, typ):
        return {"status": "ok", "result": value}
    if accepts and not isinstance(value, accepts):
        return {"status": "rejected"}
    try:
        result = converter(value, _instance(handle)) if pass_library else converter(value)
    except ValueError as err:
        return {"status": "error", "message": str(err)}
    except Exception as err:
        return {"status": "error", "message": f"{_type_name(err)}: {err}" if str(err) else _type_name(err)}
    return {"status": "ok", "result": result}


def _variables(path, args):
    ext = os.path.splitext(path)[1].lower()
    if ext in (".yaml", ".yml"):
        import yaml  # PyYAML is required for YAML variable files, as in Robot Framework
        with open(path, encoding="utf-8") as handle:
            data = yaml.safe_load(handle) or {}
        if not isinstance(data, dict):
            raise TypeError("YAML variable file must be a mapping, got %s." % type(data).__name__)
        return [[str(k), encode(_dot_tree(v))] for k, v in data.items()]
    module_name = os.path.splitext(os.path.basename(path))[0]
    spec = importlib.util.spec_from_file_location(module_name, path)
    module = importlib.util.module_from_spec(spec)
    sys.path.insert(0, os.path.dirname(os.path.abspath(path)))
    spec.loader.exec_module(module)
    # Importer.import_class_or_module: a class named like the module is
    # instantiated without arguments.
    var_file = module
    candidate = getattr(module, module_name, None)
    if inspect.isclass(candidate):
        var_file = candidate()
    args = [decode(a) for a in args]
    getter = getattr(var_file, "get_variables", None) or getattr(var_file, "getVariables", None)
    if getter is not None:
        pos, named = _arguments(getter, "Variable file")
        data = getter(*pos, **named)
        if not _is_dict_like(data):
            raise _VariableFileError("Expected '%s' to return a dictionary-like value, got %s."
                                     % (getter.__name__, _type_name(data)))
        items = list(data.items())
    elif args:
        raise _VariableFileError("Static variable files do not accept arguments.")
    else:
        names = [n for n in dir(var_file) if not n.startswith("_")]
        if hasattr(var_file, "__all__"):
            names = [n for n in names if n in var_file.__all__]
        items = [(n, getattr(var_file, n)) for n in names]
        if not inspect.ismodule(var_file):
            items = [(n, v) for n, v in items if not callable(v)]
    result = []
    for name, value in items:
        if name.startswith("LIST__"):
            if not _is_list_like(value):
                raise _VariableFileError("Invalid variable '%s': Expected a list-like value, got %s."
                                         % (name, _type_name(value)))
            name, value = name[6:], list(value)
        elif name.startswith("DICT__"):
            if not _is_dict_like(value):
                raise _VariableFileError("Invalid variable '%s': Expected a dictionary-like value, got %s."
                                         % (name, _type_name(value)))
            name, value = name[6:], _DotDict(value)
        result.append([name, encode(value)])
    return result


def _validate_variable_file_args(func, pos, named):
    """ArgumentValidator for get_variables (counts only)."""
    try:
        params = list(inspect.signature(func).parameters.values())
    except (TypeError, ValueError):
        return
    positional = [p for p in params if p.kind in (p.POSITIONAL_ONLY, p.POSITIONAL_OR_KEYWORD)]
    varargs = any(p.kind is p.VAR_POSITIONAL for p in params)
    minargs = len([p for p in positional if p.default is p.empty])
    maxargs = len(positional)
    given = len(pos) + len([n for n in named if n in [p.name for p in positional]])
    if minargs <= given and (varargs or given <= maxargs):
        return
    if varargs:
        expected = "at least %d argument%s" % (minargs, "" if minargs == 1 else "s")
    elif minargs == maxargs:
        expected = "%d argument%s" % (minargs, "" if minargs == 1 else "s")
    else:
        expected = "%d to %d arguments" % (minargs, maxargs)
    raise _VariableFileError("Variable file expected %s, got %d." % (expected, given))


class _VariableFileError(Exception):
    """A DataError: reported without the exception name."""
    ROBOT_SUPPRESS_NAME = True


def _named_arg(func, arg):
    name, sep, _ = arg.partition("=")
    if not sep:
        return False
    try:
        params = inspect.signature(func).parameters
    except (TypeError, ValueError):
        return False
    if any(p.kind is p.VAR_KEYWORD for p in params.values()):
        return name.isidentifier()
    return name in params and params[name].kind in (params[name].POSITIONAL_OR_KEYWORD, params[name].KEYWORD_ONLY)


class _Model(types.SimpleNamespace):
    """Read-only stand-in for Robot Framework model objects given to v3 listeners."""

    def __str__(self):
        return getattr(self, "name", "")


def _namespace(payload):
    if isinstance(payload, dict):
        obj = _Model(**{k: _namespace(v) if isinstance(v, dict) else v for k, v in payload.items()})
        status = payload.get("status")
        obj.passed, obj.failed, obj.skipped = status == "PASS", status == "FAIL", status == "SKIP"
        return obj
    return payload


def _error(exc):
    name = type(exc).__name__
    message = str(exc)
    if getattr(exc, "ROBOT_SUPPRESS_NAME", False) or name in ("AssertionError", "AssertionFailedError", "Exception", "Error", "RuntimeError", "RuntimeException"):
        text = message or name
    else:
        text = "%s: %s" % (name, message) if message else name
    return {"message": text, "plain": bool(getattr(exc, "GOROBOT_PLAIN", False)),
            "continuable": bool(getattr(exc, "ROBOT_CONTINUE_ON_FAILURE", False)),
            "fatal": bool(getattr(exc, "ROBOT_EXIT_ON_FAILURE", False)), "skip": bool(getattr(exc, "ROBOT_SKIP_EXECUTION", False)),
            "traceback": traceback.format_exc()}


def _capture_stdout():
    text = sys.stdout.getvalue()
    sys.stdout.seek(0)
    sys.stdout.truncate()
    level = "INFO"
    for line in text.splitlines():
        if line.startswith("*") and "*" in line[1:]:
            marker, _, rest = line[1:].partition("*")
            if marker.upper() in ("TRACE", "DEBUG", "INFO", "WARN", "ERROR", "HTML"):
                level = marker.upper()
                line = rest.lstrip(" ")
        if level == "HTML":
            _log(line, "INFO", True)
        else:
            _log(line, level)


_STATE = {"libraries": {}, "scopes": {}, "listeners": {}, "listener_methods": {}}


def _dispatch(request):
    libraries = _STATE["libraries"]
    response = {"id": request.get("id")}
    saved = list(_LOGS)
    del _LOGS[:]
    try:
        method = request["method"]
        if method == "import":
            lib, factory = _import(request["name"], (request.get("args") or []), (request.get("paths") or []))
            handle = str(len(libraries) + 1)
            libraries[handle] = lib
            scope = _library_scope(factory)
            owner = factory[0] if factory is not None else lib
            converters = _library_converters(owner, _library_name(lib), handle)
            _DESCRIBER[0] = _Describer(converters)
            try:
                keywords = _keywords(lib)
            finally:
                _DESCRIBER[0] = None
            response["result"] = {"handle": handle, "keywords": keywords,
                                  "doc": inspect.getdoc(lib) or "", "scope": scope}
            if factory is not None:
                _STATE["scopes"][handle] = {"factory": factory, "scope": scope, "cache": []}
                if scope != "GLOBAL":
                    libraries[handle] = None
        elif method == "scope":
            response["result"] = encode(_scope_event(request["handle"], request["event"]))
        elif method == "copy":
            # TestLibrary.copy(name=alias): same code, own instance handling.
            source = request["handle"]
            if source in _CONVERTERS:
                _CONVERTERS[str(len(libraries) + 1)] = _CONVERTERS[source]
            handle = str(len(libraries) + 1)
            libraries[handle] = _instance(source)
            info = _STATE["scopes"].get(source)
            if info is not None:
                _STATE["scopes"][handle] = {"factory": info["factory"], "scope": info["scope"], "cache": []}
            response["result"] = handle
        elif method == "evaluate":
            for d in request.get("paths") or []:
                if d and d not in sys.path:
                    sys.path.append(d)
            store = {k: decode(v) for k, v in (request.get("variables") or {}).items()}
            names = {k: decode(v) for k, v in (request.get("names") or {}).items()}
            response["result"] = encode(_evaluate(request["expression"], store, names))
        elif method == "import_module":
            # evaluation.EvaluationNamespace: names are imported as modules
            # when possible; a missing module is reported as None.
            name = request["name"]
            for d in request.get("paths") or []:
                if d and d not in sys.path:
                    sys.path.append(d)
            try:
                module = __import__(name)  # dotted names return the top-level package
            except ImportError:
                if request.get("strict"):
                    raise
                response["result"] = None
            else:
                response["result"] = encode(module)
        elif method == "instance":
            response["result"] = encode(_instance(request["handle"]))
        elif method == "call":
            lib = _instance(request["handle"])
            args = [decode(a) for a in (request.get("args") or [])]
            kwargs = {k: decode(v) for k, v in (request.get("kwargs") or [])}
            method_name = request["method_name"]
            if method_name.startswith("__dynamic__:"):
                # RunKeyword.__call__ passes positional arguments as a tuple.
                run_keyword = _dynamic_method(lib, "run_keyword")
                if request.get("named_support"):
                    value = run_keyword(method_name[len("__dynamic__:"):], tuple(args), kwargs)
                else:
                    value = run_keyword(method_name[len("__dynamic__:"):], tuple(args))
            else:
                func = getattr(lib, method_name)
                value = func(*args, **kwargs)
            if inspect.iscoroutine(value) and not _loop_running():
                value = _run_async(value)
            response["result"] = encode(value)
        elif method == "variables":
            response["result"] = _variables(request["path"], (request.get("args") or []))
        elif method == "listener":
            target, _ = _import(request["name"], request.get("args") or [], request.get("paths") or [])
            response["result"] = encode(_listener_descriptor(target))
        elif method == "event":
            target = libraries[request["handle"]]
            func = getattr(target, _STATE["listener_methods"].get((request["handle"], request["event"]), request["event"]))
            payload = decode(request.get("payload"))
            if request["event"] in ("close",):
                func()
            elif request["event"] in ("output_file", "log_file", "report_file", "xunit_file"):
                func(payload)
            elif request["version"] == 2:
                if request["event"] in ("log_message", "message"):
                    func(payload)
                else:
                    func(payload.get("name"), payload)
            else:
                obj = _namespace(payload)
                if request["event"] in ("log_message", "message"):
                    func(obj)
                else:
                    func(obj, obj)
            response["result"] = None
        elif method == "getattr":
            response["result"] = encode(getattr(_REFS[request["ref"]], request["name"]))
        elif method == "setitem":
            _REFS[request["ref"]][decode(request["key"])] = decode(request["value"])
            response["result"] = None
        elif method == "getitem":
            response["result"] = encode(_REFS[request["ref"]][decode(request["key"])])
        elif method == "as_list":
            target = _REFS[request["ref"]]
            response["result"] = encode(list(target)) if _is_list_like(target) else None
        elif method == "as_dict":
            target = _REFS[request["ref"]]
            response["result"] = encode(dict(target)) if _is_dict_like(target) else None
        elif method == "setattr":
            setattr(_REFS[request["ref"]], request["name"], decode(request.get("value")))
            response["result"] = None
        elif method == "recreate":
            original = _REFS[request["ref"]]
            response["result"] = encode(type(original)(decode(request["value"])))
        elif method == "coerce":
            response["result"] = encode(_coerce(_REFS[request["ref"]], request["kind"]))
        elif method == "convert":
            response["result"] = encode(_run_converter(request["handle"], request["converter"],
                                                       decode(request["value"])))
        elif method == "len":
            response["result"] = len(_REFS[request["ref"]])
        elif method == "call_ref":
            target = _REFS[request["ref"]]
            args = [decode(a) for a in (request.get("args") or [])]
            kwargs = {k: decode(v) for k, v in (request.get("kwargs") or [])}
            response["result"] = encode(target(*args, **kwargs))
        elif method == "close":
            response["result"] = None
            response["close"] = True
        else:
            raise ValueError("Unknown method %r" % method)
    except BaseException as exc:  # noqa: BLE001 - every failure is reported to the engine
        response["error"] = _error(exc)
    _capture_stdout()
    response["logs"] = list(_LOGS)
    _LOGS[:] = saved
    return response


def _write(message):
    PROTOCOL_OUT.write(json.dumps(message) + "\n")
    PROTOCOL_OUT.flush()


def main():
    # The provider script lives in a temporary directory: like
    # `python -m robot`, the module search path starts from the working
    # directory instead.
    script_dir = os.path.dirname(os.path.abspath(__file__))
    if sys.path and os.path.abspath(sys.path[0] or ".") == script_dir:
        sys.path[0] = os.getcwd()
    _install_shim()
    for raw in sys.stdin:
        _DECODED.clear()
        response = _dispatch(json.loads(raw))
        closing = response.pop("close", False)
        _write(response)
        if closing:
            return


if __name__ == "__main__":
    main()
