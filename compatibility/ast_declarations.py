"""Additional M2 AST projection for suite settings and variable declarations.

Uses the pinned Robot Framework parser's semantic token categories. This is
separate from the established declaration/call/block M1 evidence contract.
"""
from robot.api import get_model
from robot.parsing.lexer.tokens import Token

from parser_reference import differences

IGNORED = {Token.SEPARATOR, Token.EOL, Token.EOS, Token.COMMENT, Token.CONTINUATION}
SECTION_TYPES = {"SETTING HEADER": "settings", "VARIABLE HEADER": "variables"}


def reference_declarations(path):
    result = {"settings": [], "variables": []}
    model = get_model(str(path))
    for section in model.sections:
        kind = SECTION_TYPES.get(section.header.type)
        if not kind:
            continue
        for item in section.body:
            tokens = [token for token in item.tokens if token.type not in IGNORED]
            if not tokens:
                continue
            # Header token holds the setting/variable name; subsequent semantic
            # tokens hold its values, including continuation lines.
            head = tokens[0]
            if head.type not in {Token.SETTING_HEADER, Token.VARIABLE, Token.NAME,
                                 Token.LIBRARY, Token.RESOURCE, Token.VARIABLES,
                                 Token.DOCUMENTATION, Token.METADATA, Token.SUITE_SETUP,
                                 Token.SUITE_TEARDOWN, Token.TEST_SETUP,
                                 Token.TEST_TEARDOWN, Token.TEST_TAGS,
                                 Token.TEST_TEMPLATE, Token.TEST_TIMEOUT,
                                 Token.TASK_SETUP, Token.TASK_TEARDOWN,
                                 Token.TASK_TAGS, Token.TASK_TEMPLATE,
                                 Token.TASK_TIMEOUT}:
                continue
            result[kind].append({"name": head.value, "arguments": [
                token.value for token in tokens[1:] if token.type != Token.ERROR
            ], "line": item.lineno})
    return result


def native_declarations(model):
    return {key: [{"name": row["name"], "arguments": row.get("arguments") or [],
                   "line": row["line"]} for row in model.get(key) or []]
            for key in ("settings", "variables")}


def compare_declarations(path, native_model):
    expected = reference_declarations(path)
    actual = native_declarations(native_model)
    diff = differences(expected, actual)
    return {"fixture": str(path), "matched": not diff, "differences": diff,
            "reference": expected, "candidate": actual,
            "scope": "settings-and-variables-projection",
            "fullASTCertified": False}
