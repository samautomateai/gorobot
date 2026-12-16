package pyexpr

import (
	"math"
	"math/big"
	"os"
	"runtime"
	"strings"
	"testing"
)

func testEnv() *Env {
	d := NewDict()
	d.Dot = true
	d.Set("name", "robot")
	d.Set("n", int64(2))
	return &Env{
		Variable: func(name string) (any, bool) {
			switch name {
			case "x":
				return int64(5), true
			case "s":
				return "Hello World", true
			case "items":
				return NewList("a", "b", "c"), true
			case "d":
				return d, true
			}
			return nil, false
		},
		Names:   map[string]any{"answer": int64(42)},
		Modules: map[string]*Module{"custom": {Name: "custom", Attrs: map[string]any{"v": "c"}}},
	}
}

func TestEvaluateRepr(t *testing.T) {
	cases := map[string]string{
		"1 + 2":                          "3",
		"7 / 2":                          "3.5",
		"7 // 2":                         "3",
		"-7 // 2":                        "-4",
		"-7 % 3":                         "2",
		"7.5 % -2":                       "-0.5",
		"7.0 // 2":                       "3.0",
		"2 ** 10":                        "1024",
		"2 ** -1":                        "0.5",
		"2.0 ** 2":                       "4.0",
		"1e16":                           "1e+16",
		"1e15":                           "1000000000000000.0",
		"0.0001":                         "0.0001",
		"0.00001":                        "1e-05",
		"0x1F + 0o7 + 0b11":              "41",
		"1_000":                          "1000",
		".5":                             "0.5",
		"3 - 1.5":                        "1.5",
		"2 * 1.5":                        "3.0",
		"True + True":                    "2",
		"-True":                          "-1",
		"-False":                         "0",
		"+True":                          "1",
		"+3":                             "3",
		"~5":                             "-6",
		"5 | 2":                          "7",
		"6 & 3":                          "2",
		"6 ^ 3":                          "5",
		"1 << 4":                         "16",
		"32 >> 2":                        "8",
		"'a' + 'b'":                      "'ab'",
		"'ab' * 2":                       "'abab'",
		"2 * 'ab'":                       "'abab'",
		"'x' * -1":                       "''",
		"[1] * 2":                        "[1, 1]",
		"2 * [1]":                        "[1, 1]",
		"[1] + [2]":                      "[1, 2]",
		"(1,) + (2,)":                    "(1, 2)",
		"(1,)":                           "(1,)",
		"()":                             "()",
		"1, 2":                           "(1, 2)",
		"{'a': 1} | {'b': 2}":            "{'a': 1, 'b': 2}",
		"1 < 2 < 3":                      "True",
		"1 < 3 < 2":                      "False",
		"1 == 1.0":                       "True",
		"'a' != 'b'":                     "True",
		"2 >= 2 and 1 <= 1":              "True",
		"None is None":                   "True",
		"1 is not None":                  "True",
		"'a' in 'cat'":                   "True",
		"'z' not in 'cat'":               "True",
		"2 in [1, 2]":                    "True",
		"'k' in {'k': 1}":                "True",
		"not 0":                          "True",
		"0 or 'x'":                       "'x'",
		"1 and 0":                        "0",
		"'yes' if 1 > 0 else 'no'":       "'yes'",
		"'yes' if 0 else 'no'":           "'no'",
		"$x * 2":                         "10",
		"$s.lower()":                     "'hello world'",
		"$items[-1]":                     "'c'",
		"$items[0:2]":                    "['a', 'b']",
		"$items[::-1]":                   "['c', 'b', 'a']",
		"$d.name":                        "'robot'",
		"$d['n'] + 1":                    "3",
		"answer":                         "42",
		"custom.v":                       "'c'",
		"'abcdef'[1:4]":                  "'bcd'",
		"'abcdef'[-2:]":                  "'ef'",
		"'abcdef'[::2]":                  "'ace'",
		"'abc'[1]":                       "'b'",
		"'abc'[-1]":                      "'c'",
		"[1, 2, 3][-5:10]":               "[1, 2, 3]",
		"[1, 2, 3][10:0:-1]":             "[3, 2]",
		"[x * 2 for x in range(3)]":      "[0, 2, 4]",
		"[x for x in range(6) if x % 2]": "[1, 3, 5]",
		"{k: v for k, v in [('a', 1), ('b', 2)]}":  "{'a': 1, 'b': 2}",
		"{x % 2 for x in range(4)}":                "{0, 1}",
		"{1, 2, 2}":                                "{1, 2}",
		"sum(x for x in [1, 2, 3])":                "6",
		"list((x for x in 'ab'))":                  "['a', 'b']",
		"len('héllo')":                             "5",
		"len([1, 2])":                              "2",
		"len({'a': 1})":                            "1",
		"str(1.5) + str()":                         "'1.5'",
		"repr('it''s')":                            `"'its'"`,
		"repr(\"it's\")":                           `'"it\'s"'`,
		"int('42') + int(3.9) + int(True) + int()": "46",
		"int('ff', 16)":                            "255",
		"int('0x10', 0)":                           "16",
		"int('-0b11', base=0)":                     "-3",
		"float('1.5') + float(1) + float()":        "2.5",
		"float('-inf')":                            "-inf",
		"float('inf')":                             "inf",
		"float('nan')":                             "nan",
		"float(True)":                              "1.0",
		"bool([]) or bool(1)":                      "True",
		"bool()":                                   "False",
		"list('ab') + list()":                      "['a', 'b']",
		"tuple([1]) + tuple()":                     "(1,)",
		"set([1, 1, 2])":                           "{1, 2}",
		"frozenset([1, 1])":                        "frozenset({1})",
		"set()":                                    "set()",
		"{1, 2} | {3}":                             "{1, 2, 3}",
		"{1, 2} & {2}":                             "{2}",
		"{1, 2} - {2}":                             "{1}",
		"{1, 2} ^ {2, 3}":                          "{1, 3}",
		"{1, 2} == {2, 1}":                         "True",
		"type({1})":                                "<class 'set'>",
		"dict(a=1)":                                "{'a': 1}",
		"dict([('a', 1)], b=2)":                    "{'a': 1, 'b': 2}",
		"dict({'z': 0})":                           "{'z': 0}",
		"abs(-3) + abs(-1.5) + abs(True)":          "5.5",
		"abs(3)":                                   "3",
		"min(3, 1, 2)":                             "1",
		"max([3, 1, 2])":                           "3",
		"max([], default=7)":                       "7",
		"min(['bb', 'a'], key=len)":                "'a'",
		"sum([1, 2], 10)":                          "13",
		"sorted([3, 1, 2])":                        "[1, 2, 3]",
		"sorted(['bb', 'a'], key=len, reverse=True)":   "['bb', 'a']",
		"list(reversed([1, 2]))":                       "[2, 1]",
		"range(1, 7, 2)":                               "[1, 3, 5]",
		"range(3, 0, -1)":                              "[3, 2, 1]",
		"enumerate('ab', 1)":                           "[(1, 'a'), (2, 'b')]",
		"enumerate('a', start=5)":                      "[(5, 'a')]",
		"zip([1, 2], 'ab')":                            "[(1, 'a'), (2, 'b')]",
		"any([0, 1]) and all([1, 1])":                  "True",
		"any([]) or all([0])":                          "False",
		"round(2.5) + round(3.5)":                      "6",
		"round(2.675, 2)":                              "2.67",
		"round(7, None)":                               "7",
		"round(15, -1)":                                "20",
		"isinstance(1, int)":                           "True",
		"isinstance(True, int)":                        "True",
		"isinstance('a', (int, str))":                  "True",
		"isinstance([], dict)":                         "False",
		"type(1)":                                      `<class 'int'>`,
		"type([]) == list":                             "True",
		"bytes(list(int(i) for i in [72, 255]))":       `b'H\xff'`,
		"bytes(2)":                                     `b'\x00\x00'`,
		"bytes('ä', 'latin-1')":                        `b'\xe4'`,
		"bytes('ä', 'utf-8')":                          `b'\xc3\xa4'`,
		"list(b'ab')":                                  "[97, 98]",
		"sys.version_info[0] == 3":                     "True",
		`b'hyv\xe4'`:                                   `b'hyv\xe4'`,
		`b'a' + b"'"`:                                  `b"a'"`,
		`b'\x00\t'`:                                    `b'\x00\t'`,
		"type(1).__name__":                             "'int'",
		"type(type(1)).__name__":                       "'type'",
		"type(1)('5')":                                 "5",
		"isinstance('x', (int, str))":                  "True",
		"type(None).__name__":                          "'NoneType'",
		"chr(65) + str(ord('a'))":                      "'A97'",
		"hex(255) + hex(-1)":                           "'0xff-0x1'",
		"format(3.14159, '.2f')":                       "'3.14'",
		"format(5, '03d')":                             "'005'",
		"format(1234567, ',')":                         "'1,234,567'",
		"format(-5, '+05d')":                           "'-0005'",
		"format(5, '+d')":                              "'+5'",
		"format(5, ' d')":                              "' 5'",
		"format('ab', '^6')":                           "'  ab  '",
		"format('ab', '*>4')":                          "'**ab'",
		"format(7, '4')":                               "'   7'",
		"format(255, '#x') + format(255, 'X')":         "'0xffFF'",
		"format(0.5, '%')":                             "'50.000000%'",
		"format(1234.5, '.2e')":                        "'1.23e+03'",
		"format(1234.5, 'E')":                          "'1.234500E+03'",
		"format(0.5, 'g')":                             "'0.5'",
		"format(1.23456, '.3')":                        "'1.23'",
		"format('abcdef', '.2s')":                      "'ab'",
		"format(65, 'c')":                              "'A'",
		"format(5, 'b') + format(8, 'o')":              "'10110'",
		"'%s-%d-%r-%5.1f' % ('a', 3, 'b', 2.25)":       "\"a-3-'b'-  2.2\"",
		"'%x%%' % 255":                                 "'ff%'",
		"'%i' % 3.7":                                   "'3'",
		"'{} {}'.format('a', 1)":                       "'a 1'",
		"'{1}{0}{n:>3}{{}}'.format('a', 'b', n=1)":     "'ba  1{}'",
		"f'{1 + 1} and {$x:03d} {{x}}'":                "'2 and 005 {x}'",
		"f'{$s}'":                                      "'Hello World'",
		"'a' 'b'":                                      "'ab'",
		"'a' f'{1}'":                                   "'a1'",
		"r'\\d' + '\\n'":                               `'\\d\n'`,
		"'\\x41\\u0042\\U00000043\\t\\r\\0\\q'":        `'ABC\t\r\x00\\q'`,
		"'''tri\nple'''":                               `'tri\nple'`,
		"b'ab'":                                        "b'ab'",
		"u'x'":                                         "'x'",
		"'  a b  '.strip() + '|' + 'xxaxx'.strip('x')": "'a b|a'",
		"'xa'.lstrip('x') + 'ax'.rstrip('x') + ' a'.lstrip() + 'a '.rstrip()": "'aaaa'",
		"'a,b,c'.split(',')":                                         "['a', 'b', 'c']",
		"'a,b,c'.split(',', 1)":                                      "['a', 'b,c']",
		"'a,b,c'.split(sep=',', maxsplit=1)":                         "['a', 'b,c']",
		"'a,b,c'.rsplit(',', 1)":                                     "['a,b', 'c']",
		"'a,b'.rsplit(',', 5)":                                       "['a', 'b']",
		"' a  b c '.split()":                                         "['a', 'b', 'c']",
		"' a  b c '.split(None, 1)":                                  "['a', 'b c ']",
		"'a b c'.rsplit(None, 1)":                                    "['a b', 'c']",
		"'-'.join(['a', 'b'])":                                       "'a-b'",
		"'aaa'.replace('a', 'b', 2)":                                 "'bba'",
		"'abc'.startswith(('x', 'a')) and 'abc'.endswith('c')":       "True",
		"'abcabc'.find('c') + 'abcabc'.rfind('c') + 'abc'.find('z')": "6",
		"'abcabc'.index('b') + 'abcabc'.rindex('b') + 'abcabc'.count('a') + 'ab'.count('')":                                                                   "10",
		"'7'.zfill(3) + '-7'.zfill(3) + 'abcd'.zfill(2)":                                                                                                      "'007-07abcd'",
		"'a'.center(3, '*') + 'a'.ljust(2, '.') + 'a'.rjust(2)":                                                                                               "'*a*a. a'",
		"'hello world'.title() + 'hELLO'.capitalize() + 'aB'.swapcase() + 'X'.casefold()":                                                                     "'Hello WorldHelloAbx'",
		"'123'.isdigit() and '١'.isnumeric() and '1'.isdecimal() and 'ab'.isalpha() and 'a1'.isalnum() and ' '.isspace() and 'a'.islower() and 'A'.isupper()": "True",
		"'a\\nb\\r\\nc\\n'.splitlines() + ''.splitlines()":                                                                                                    "['a', 'b', 'c']",
		"'a=b'.partition('=') + 'ab'.partition('=')":                                                                                                          "('a', '=', 'b', 'ab', '', '')",
		"'prefix_x'.removeprefix('prefix_') + 'x.txt'.removesuffix('.txt')":                                                                                   "'xx'",
		"'x'.encode()":                                     "b'x'",
		"'x'.upper() + 'Y'.lower()":                        "'Xy'",
		"[1, 2, 1].count(1) + [1, 2].index(2)":             "3",
		"(1, 2).index(2)":                                  "1",
		"{'a': 1}.get('b', 5) + {'a': 1}.get('a')":         "6",
		"{'a': 1}.get('b')":                                "None",
		"list({'a': 1, 'b': 2}.keys())":                    "['a', 'b']",
		"list({'a': 1}.values()) + list({'a': 1}.items())": "[1, ('a', 1)]",
		"{'a': 1}.copy()":                                  "{'a': 1}",
		"{'a': 1}.pop('a') + {}.pop('x', 2)":               "3",
		"{}.setdefault('a', 3) + {'a': 1}.setdefault('a')": "4",
		"(lambda a, b: a + b)(1, 2)":                       "3",
		"sorted([(2, 'b'), (1, 'a')])":                     "[(1, 'a'), (2, 'b')]",
		"[1, 2] < [1, 3] and (1,) < (1, 2)":                "True",
		"re.match('a(b)', 'abc').group(1)":                 "'b'",
		"re.match('b', 'abc')":                             "None",
		"re.search('(?P<x>\\\\d+)', 'ab12').group('x')":    "'12'",
		"re.search('(a)(b)?', 'a').groups()":               "('a', None)",
		"re.search('(?P<k>a)', 'a').groupdict()":           "{'k': 'a'}",
		"re.search('a', 'ba').start()":                     "1",
		"re.search('(a)(b)', 'ab').group(1, 2)":            "('a', 'b')",
		"re.search('a', 'ab').group()":                     "'a'",
		"re.fullmatch('a+', 'aa') is not None":             "True",
		"re.fullmatch('a', 'ab')":                          "None",
		"re.findall('\\\\d', 'a1b2') + re.findall('(\\\\d)', '3') + re.findall('(\\\\d)(\\\\w)', '4x')": "['1', '2', '3', ('4', 'x')]",
		"re.split(',', 'a,b,c', 1)":                                              "['a', 'b,c']",
		"re.split(',', 'a,b')":                                                   "['a', 'b']",
		"re.sub('(a)', '<\\\\1>', 'aba')":                                        "'<a>b<a>'",
		"re.sub('a', 'x', 'aaa', 2)":                                             "'xxa'",
		"re.search('A', 'a', re.IGNORECASE) is not None":                         "True",
		"re.search('A', 'a', flags=re.I) is not None":                            "True",
		"re.escape('a.b')":                                                       "'a\\\\.b'",
		"math.floor(2.5) + math.ceil(2.1) + math.trunc(-1.5) + math.floor(3)":    "7",
		"math.sqrt(16) + math.fabs(-1) + math.log10(100)":                        "7.0",
		"math.isnan(math.nan)":                                                   "True",
		"math.pi > 3":                                                            "True",
		"os.path.join('a', 'b') == 'a' + os.sep + 'b'":                           "True",
		"os.path.basename('/x/y.txt') + os.path.dirname('x/y')":                  "'y.txtx'",
		"os.path.exists('.') and os.path.isdir('.') and not os.path.isfile('.')": "True",
		"os.path.normpath('a/./b') == os.path.join('a', 'b')":                    "True",
		"len(os.path.abspath('.')) > 0 and len(os.getcwd()) > 0":                 "True",
		"os.getenv('GOROBOT_UNSET_VAR', 'd')":                                    "'d'",
		"os.getenv('GOROBOT_UNSET_VAR')":                                         "None",
		"os.name in ('posix', 'nt') and len(os.linesep) > 0":                     "True",
		"string.digits + string.ascii_lowercase[:2]":                             "'0123456789ab'",
		"time.time() > 0":                                                        "True",
		"0 <= random.random() < 1":                                               "True",
		"random.randint(3, 3) + len(random.choice(['ab']))":                      "5",
		"len(sys.platform) > 0 and sys.maxsize > 0":                              "True",
		"(2.0).is_integer()":                                                     "True",
		"(1.5).real + (2).real":                                                  "3.5",
		"[1, 2, 3][1]":                                                           "2",
		"{'a': [1, {'b': 2}]}['a'][1]['b']":                                      "2",
		"...":                                                                    "None",
		"1 if True else 2 # comment":                                             "1",
	}
	for src, want := range cases {
		got, err := Evaluate(src, testEnv())
		if err != nil {
			t.Errorf("%s: unexpected error %v", src, err)
			continue
		}
		if r := Repr(got); r != want {
			t.Errorf("%s: got %s want %s", src, r, want)
		}
	}
}

func TestMutatingMethods(t *testing.T) {
	src := []string{
		"l.append(3)", "l.extend([4, 5])", "l.insert(0, 0)", "l.insert(-100, -1)", "l.insert(100, 9)",
		"l.remove(9)", "l.pop()", "l.pop(0)", "l.reverse()", "l.sort()", "l.sort(reverse=True)",
	}
	l := NewList(int64(1), int64(2))
	env := &Env{Names: map[string]any{"l": l}}
	for _, s := range src {
		if _, err := Evaluate(s, env); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if Repr(l) != "[4, 3, 2, 1, 0]" {
		t.Fatalf("got %s", Repr(l))
	}
	if v, _ := Evaluate("l.copy()", env); Repr(v) != Repr(l) {
		t.Fatal("copy mismatch")
	}
	if _, err := Evaluate("l.clear()", env); err != nil || len(l.Items) != 0 {
		t.Fatal("clear failed")
	}
	d := NewDict()
	env.Names["d"] = d
	if _, err := Evaluate("d.update({'b': 1}, a=2)", env); err != nil || Repr(d) != "{'b': 1, 'a': 2}" {
		t.Fatalf("update: %v %s", err, Repr(d))
	}
	d.Set("b", int64(5))
	if Repr(d.Keys()[0]) != "'b'" || !d.Delete("b") || d.Delete("zz") || d.Len() != 1 {
		t.Fatal("dict ordering/delete broken")
	}
}

func TestEvaluateErrors(t *testing.T) {
	cases := map[string]string{
		"":                               "SyntaxError",
		"1 +":                            "SyntaxError",
		"(1":                             "SyntaxError",
		"1 2":                            "SyntaxError",
		"'abc":                           "SyntaxError",
		"'a\nb'":                         "SyntaxError",
		"?":                              "SyntaxError",
		"1 if 2":                         "SyntaxError",
		"[x for 1 in y]":                 "SyntaxError",
		"[x for x y]":                    "SyntaxError",
		"f(":                             "SyntaxError",
		"a.1":                            "SyntaxError",
		"x[1:2:3:4]":                     "SyntaxError",
		"lambda 1: 2":                    "SyntaxError",
		"{1: 2, 3}":                      "SyntaxError",
		"f'{'":                           "SyntaxError",
		"f'{1 +}'":                       "SyntaxError",
		"0x":                             "SyntaxError",
		"1e":                             "SyntaxError",
		"[1, 2":                          "SyntaxError",
		"undefined":                      "NameError",
		"$nope":                          "",
		"1 / 0":                          "ZeroDivisionError",
		"1 // 0":                         "ZeroDivisionError",
		"1 % 0":                          "ZeroDivisionError",
		"1.0 / 0":                        "ZeroDivisionError",
		"1.0 // 0":                       "ZeroDivisionError",
		"1.0 % 0":                        "ZeroDivisionError",
		"'a' + 1":                        "TypeError",
		"'a' < 1":                        "TypeError",
		"-'a'":                           "TypeError",
		"~1.5":                           "TypeError",
		"1 in 2":                         "TypeError",
		"1 in 'a'":                       "TypeError",
		"[1][5]":                         "IndexError",
		"[1]['a']":                       "TypeError",
		"'a'[5]":                         "IndexError",
		"'a'['x']":                       "TypeError",
		"{}['k']":                        "KeyError",
		"1[0]":                           "TypeError",
		"1[0:1]":                         "TypeError",
		"[1][::0]":                       "ValueError",
		"[1]['a':]":                      "TypeError",
		"1()":                            "TypeError",
		"len(1)":                         "TypeError",
		"len()":                          "TypeError",
		"int('x')":                       "ValueError",
		"int([])":                        "TypeError",
		"int(float('inf'))":              "OverflowError",
		"float('x')":                     "ValueError",
		"float([])":                      "TypeError",
		"iter(1)":                        "NameError",
		"list(1)":                        "TypeError",
		"dict([1])":                      "ValueError",
		"abs('a')":                       "TypeError",
		"min([])":                        "ValueError",
		"sum(1)":                         "TypeError",
		"sorted(1)":                      "TypeError",
		"reversed(1)":                    "TypeError",
		"range('a')":                     "TypeError",
		"range(1, 2, 0)":                 "ValueError",
		"enumerate(1)":                   "TypeError",
		"zip(1)":                         "TypeError",
		"round('a')":                     "TypeError",
		"chr('a')":                       "TypeError",
		"ord('ab')":                      "TypeError",
		"isinstance(1)":                  "TypeError",
		"format(1, '!!')":                "ValueError",
		"format('a', 'd')":               "ValueError",
		"format('a', 'f')":               "ValueError",
		"'%d' % 'a'":                     "TypeError",
		"'%s %s' % 'a'":                  "TypeError",
		"'%s' % (1, 2)":                  "TypeError",
		"'%' % 1":                        "ValueError",
		"'%y' % 1":                       "ValueError",
		"'%f' % 'x'":                     "ValueError",
		"'{'.format()":                   "ValueError",
		"'{}'.format()":                  "IndexError",
		"'{3}'.format()":                 "IndexError",
		"'{k}'.format()":                 "KeyError",
		"'{:d}'.format('x')":             "ValueError",
		"'a'.nope":                       "AttributeError",
		"[].nope":                        "AttributeError",
		"(1,).append":                    "AttributeError",
		"(1).nope":                       "AttributeError",
		"(1.5).nope":                     "AttributeError",
		"re.nope":                        "AttributeError",
		"','.join([1])":                  "TypeError",
		"','.join(1)":                    "TypeError",
		"','.join()":                     "TypeError",
		"'a'.replace('a')":               "TypeError",
		"'a'.startswith()":               "TypeError",
		"'a'.index('z')":                 "ValueError",
		"'a'.find()":                     "TypeError",
		"'a'.zfill()":                    "TypeError",
		"[].index(1)":                    "ValueError",
		"[].count()":                     "TypeError",
		"[].pop()":                       "IndexError",
		"[1].pop(5)":                     "IndexError",
		"[].append()":                    "TypeError",
		"[].extend()":                    "TypeError",
		"[].extend(1)":                   "TypeError",
		"[].insert(1)":                   "TypeError",
		"[].remove(1)":                   "ValueError",
		"[1, 'a'].sort()":                "TypeError",
		"{}.get()":                       "TypeError",
		"{}.pop('x')":                    "KeyError",
		"{}.pop()":                       "TypeError",
		"{}.update([1])":                 "ValueError",
		"{}.setdefault()":                "TypeError",
		"(lambda a: a)()":                "TypeError",
		"[a for a, b in [1]]":            "TypeError",
		"[a for a, b in [(1,)]]":         "ValueError",
		"[a for a in 1]":                 "TypeError",
		"[a for a in [1] if b]":          "NameError",
		"{a: b for a in [1]}":            "NameError",
		"re.match('(', 'a')":             "re.error",
		"re.match('a')":                  "TypeError",
		"re.search('(a)', 'a').group(5)": "IndexError",
		"random.choice([])":              "IndexError",
		"random.randint(2, 1)":           "ValueError",
		"random.randint(1)":              "TypeError",
		"random.choice(1)":               "TypeError",
		"math.sqrt(-1)":                  "ValueError",
		"math.sqrt('a')":                 "ValueError",
		"math.floor('a')":                "ValueError",
		"os.getenv()":                    "TypeError",
		"f(*1)":                          "NameError",
		"len(*1)":                        "TypeError",
		"max([1, 'a'])":                  "TypeError",
		"min([1], key=len)":              "TypeError",
		"sorted([1], key=len)":           "TypeError",
		"1 < 'a' < 2":                    "TypeError",
		"len(x for x in 1)":              "TypeError",
		"$x[0]":                          "TypeError",
		"{[]: 1}[1]":                     "TypeError",
		"[1 for x in [1] if 1/0]":        "ZeroDivisionError",
		"[1/0 for x in [1]]":             "ZeroDivisionError",
		"{1/0: 1 for x in [1]}":          "ZeroDivisionError",
		"{1: 1/0 for x in [1]}":          "ZeroDivisionError",
		"{1/0 for x in [1]}":             "ZeroDivisionError",
		"{1/0}":                          "ZeroDivisionError",
		"{1/0: 1}":                       "ZeroDivisionError",
		"{1: 1/0}":                       "ZeroDivisionError",
		"[1/0]":                          "ZeroDivisionError",
		"(1/0).x":                        "ZeroDivisionError",
		"(1/0)[0]":                       "ZeroDivisionError",
		"[1][1/0]":                       "ZeroDivisionError",
		"[1][1/0:]":                      "ZeroDivisionError",
		"(1/0)()":                        "ZeroDivisionError",
		"len(1/0)":                       "ZeroDivisionError",
		"len(*(1/0))":                    "ZeroDivisionError",
		"dict(a=1/0)":                    "ZeroDivisionError",
		"1/0 if 1 else 2":                "ZeroDivisionError",
		"-(1/0)":                         "ZeroDivisionError",
		"(1/0) + 1":                      "ZeroDivisionError",
		"1 + 1/0":                        "ZeroDivisionError",
		"(1/0) == 1":                     "ZeroDivisionError",
		"1 == 1/0":                       "ZeroDivisionError",
		"(1/0) or 1":                     "ZeroDivisionError",
		"f'{1/0}'":                       "ZeroDivisionError",
		"sum([1, 'a'])":                  "TypeError",
		"'%s' % ()":                      "TypeError",
	}
	for src, want := range cases {
		_, err := Evaluate(src, testEnv())
		if want == "" {
			if err == nil {
				t.Errorf("%s: expected error", src)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: expected %s, got nil", src, want)
			continue
		}
		pe, ok := err.(*Error)
		if !ok || pe.Type != want {
			t.Errorf("%s: got %v want %s", src, err, want)
		}
	}
}

func TestValueHelpers(t *testing.T) {
	if (&Error{Type: "X"}).Error() != "X" || (&Error{Type: "X", Message: "m"}).Error() != "X: m" {
		t.Fatal("error formatting")
	}
	for _, v := range []any{nil, false, int64(0), 0.0, "", NewList(), NewDict()} {
		if Truthy(v) {
			t.Fatalf("%v should be falsy", v)
		}
	}
	if !Truthy(&Module{}) || !Truthy(NewList(1)) {
		t.Fatal("truthy")
	}
	names := map[string]any{"NoneType": nil, "bool": true, "int": int64(1), "float": 1.0, "str": "", "list": NewList(),
		"tuple": &List{Tuple: true}, "dict": NewDict(), "module": &Module{}, "builtin_function_or_method": Callable(nil), "int32": int32(1)}
	for want, v := range names {
		if TypeName(v) != want {
			t.Errorf("TypeName(%v)=%s", v, TypeName(v))
		}
	}
	reprs := map[string]any{"5": 5, "<module 'm'>": &Module{Name: "m"}, "<built-in function>": Callable(nil),
		"'\\x01'": "\x01", "'\\\\'": "\\", `'a"\'b'`: "a\"'b", "inf": math.Inf(1), "-inf": math.Inf(-1), "{1: 2.0}": func() *Dict { d := NewDict(); d.Set(int64(1), 2.0); return d }(), "3": int32(3)}
	for want, v := range reprs {
		if Repr(v) != want {
			t.Errorf("Repr=%s want %s", Repr(v), want)
		}
	}
	if Str([]byte("a")) != "b'a'" {
		t.Fatal("bytes str")
	}
	d := NewDict()
	d.Set(true, 1)
	d.Set(1.0, 2)
	d.Set(1.5, 3)
	d.Set(nil, 4)
	d.Set(NewList(), 5)
	if d.Len() != 4 {
		t.Fatalf("hash folding: %s", Repr(d))
	}
	if !Equal(nil, nil) || Equal(nil, 1) || Equal("a", 1) || Equal(int64(1), "1") || Equal(NewList(1), NewList(2)) || Equal(NewList(1), NewList()) {
		t.Fatal("equality")
	}
	a, b := NewDict(), NewDict()
	a.Set("k", 1)
	b.Set("k", 2)
	if Equal(a, b) || Equal(a, NewDict()) || !Equal(a, a.Copy()) {
		t.Fatal("dict equality")
	}
	if Equal(&Module{}, &Module{}) {
		t.Fatal("module identity")
	}
	if c, err := Compare(NewList(1), NewList(1)); err != nil || c != 0 {
		t.Fatal("compare")
	}
	if _, err := Compare(NewDict(), NewDict()); err == nil {
		t.Fatal("dict compare must fail")
	}
	if n, err := Len([]byte("ab")); err != nil || n != 2 {
		t.Fatal("bytes len")
	}
	if _, err := Iterate(int64(1)); err == nil {
		t.Fatal("iterate int")
	}
	if items, _ := Iterate(a); len(items) != 1 {
		t.Fatal("iterate dict")
	}
	if m, ok := StdModule("re"); !ok || m.Name != "re" {
		t.Fatal("std module")
	}
	if _, err := Call(int64(1), nil, nil); err == nil {
		t.Fatal("call int")
	}
	if v, _ := (&Program{root: &nameNode{name: "answer"}}).Eval(nil); v != nil {
		_ = v
	}
	if _, err := (&scope{env: &Env{}}).eval(struct{}{}); err == nil {
		t.Fatal("unknown node")
	}
	if _, err := BinaryOp("@", NewDict(), int64(1)); err == nil {
		t.Fatal("bad op")
	}
	if v, err := BinaryOp("+", 1.5, true); err != nil || v.(float64) != 2.5 {
		t.Fatal("float+bool")
	}
	if !identical("a", "a") || identical(int64(1), 1.0) {
		t.Fatal("identity")
	}
	if _, err := unaryOp("?", int64(1)); err == nil {
		t.Fatal("unary")
	}
	if !strings.Contains(FormatFloat(math.NaN()), "nan") {
		t.Fatal("nan")
	}
	os.Setenv("GOROBOT_PYEXPR_TEST", "1")
	if v, _ := Evaluate("os.getenv('GOROBOT_PYEXPR_TEST')", nil); v != "1" {
		t.Fatal("getenv")
	}
	if v, err := Evaluate("os.environ.get('GOROBOT_PYEXPR_TEST', 'x')", nil); err != nil || v == nil {
		t.Fatal("environ")
	}
	if _, err := CompileRegexp("a", 2|8|16); err != nil {
		t.Fatal(err)
	}
	if s := rsplitWhitespace("a", 3); len(s) != 1 {
		t.Fatal("rsplit")
	}
}

func TestTypeObjectErrors(t *testing.T) {
	for _, src := range []string{"type(1).nope", "type(None)()"} {
		if _, err := Evaluate(src, testEnv()); err == nil {
			t.Errorf("%s: expected error", src)
		}
	}
}

func TestBytesErrors(t *testing.T) {
	for _, src := range []string{"bytes(-1)", "bytes('x')", "bytes([256])", "bytes(['a'])", "bytes(1.5)", "bytes('ä', 'ascii')", "bytes('€', 'latin-1')"} {
		if _, err := Evaluate(src, testEnv()); err == nil {
			t.Errorf("%s: expected error", src)
		}
	}
	if v, err := Evaluate("bytes() + bytes(b'x')", testEnv()); err != nil || Repr(v) != "b'x'" {
		t.Errorf("concat: %v %v", v, err)
	}
}

func TestExtraBuiltinsAndSyntax(t *testing.T) {
	cases := map[string]string{
		"list(filter(None, [0, 1, 2]))":                   "[1, 2]",
		"list(filter(lambda x: x > 1, [1, 2, 3]))":        "[2, 3]",
		"list(map(lambda a, b: a + b, [1, 2], [10, 20]))": "[11, 22]",
		"getattr('a', 'nope', 3)":                         "3",
		"hasattr('a', 'upper'), hasattr('a', 'nope')":     "(True, False)",
		"callable(len), callable(1)":                      "(True, False)",
		"divmod(7, 2), pow(2, 10), pow(2, 5, 3)":          "((3, 1), 1024, 2)",
		"bin(5), oct(8), bin(-2)":                         "('0b101', '0o10', '-0b10')",
		"type(map(len, ['a'])).__name__ if False else 1":  "1",
	}
	for src, want := range cases {
		v, err := Evaluate(src, nil)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := Repr(v); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	errs := map[string]string{
		"(1, 2":                "SyntaxError: '(' was never closed",
		"[1":                   "SyntaxError: '[' was never closed",
		"1)":                   "SyntaxError: unmatched ')'",
		"(1]":                  "SyntaxError: closing parenthesis ']' does not match opening parenthesis '('",
		"a ? b":                "SyntaxError: invalid syntax",
		"€":                    "SyntaxError: invalid character '€' (U+20AC)",
		"map(len)":             "TypeError: map() must have at least two arguments.",
		"getattr(1, 2)":        "TypeError: attribute name must be string, not 'int'",
		"hasattr(1, 2)":        "TypeError: attribute name must be string, not 'int'",
		"bin(1.5)":             "TypeError: 'float' object cannot be interpreted as an integer",
		"(lambda: $x)()":       "Robot Framework variable '$x' is used in a scope where it cannot be seen.",
		"filter(len)":          "TypeError: filter() takes exactly 2 argument(s) (1 given)",
		"getattr('a', 'nope')": "AttributeError: 'str' object has no attribute 'nope'",
	}
	for src, want := range errs {
		_, err := Evaluate(src, &Env{Variable: func(string) (any, bool) { return 1, true }})
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", src, err, want)
		}
	}
	m, _ := Evaluate("map(len, ['ab'])", nil)
	if TypeName(m) != "map" || !strings.HasPrefix(Repr(m), "<map object at ") {
		t.Errorf("map object %s %s", TypeName(m), Repr(m))
	}
}

func TestImportHook(t *testing.T) {
	env := &Env{Import: func(name string) (any, error) {
		switch name {
		case "custom":
			return &Module{Name: "custom", Attrs: map[string]any{"x": int64(1)}}, nil
		case "os":
			return &Module{Name: "os", Attrs: map[string]any{"special": "yes"}}, nil
		case "broken":
			return nil, &Error{Type: "TypeError", Message: "cannot import"}
		}
		return nil, nil
	}}
	if v, err := Evaluate("custom.x + 1", env); err != nil || v != int64(2) {
		t.Errorf("custom module %v %v", v, err)
	}
	if v, err := Evaluate("os.special", env); err != nil || v != "yes" {
		t.Errorf("fallback attribute %v %v", v, err)
	}
	if _, err := Evaluate("broken", env); err == nil || err.Error() != "TypeError: cannot import" {
		t.Errorf("broken import %v", err)
	}
	if _, err := Evaluate("missing", env); err == nil || !strings.Contains(err.Error(), "NameError") {
		t.Errorf("missing %v", err)
	}
}

func TestNormalizedDictPyexpr(t *testing.T) {
	d := NewNormalizedDict()
	d.Set("Foo Bar", 1)
	d.Set("foo_bar", 2)
	d.Set("A", 3)
	if d.Len() != 2 || Repr(d.Keys()) != "[A Foo Bar]" && Repr(d.Keys()[0]) != "'A'" {
		t.Errorf("keys %v", d.Keys())
	}
	if v, ok := d.Get("FOOBAR"); !ok || v != 2 {
		t.Errorf("get %v", v)
	}
}

func TestMoreCoverage(t *testing.T) {
	cases := map[string]string{
		"[1, 2].__len__()":                  "2",
		"(1).__str__(), 'a'.__repr__()":     "('1', \"'a'\")",
		"{}.fromkeys('ab', 1)":              "{'a': 1, 'b': 1}",
		"{'a': 1}.copy()":                   "{'a': 1}",
		"b'a\\\\b\\'\\t\\n\\r\\x00'":        "b\"a\\\\b'\\t\\n\\r\\x00\"",
		"(5).real":                          "5",
		"divmod(-7, 2)":                     "(-4, 1)",
		"getattr([], 'nope', None) is None": "True",
		"callable(dict), callable('x')":     "(True, False)",
		"list(map(str, (1, 2)))":            "['1', '2']",
		"list(filter(None, 'a b'.split()))": "['a', 'b']",
		"oct(0), bin(0)":                    "('0o0', '0b0')",
	}
	for src, want := range cases {
		v, err := Evaluate(src, nil)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := Repr(v); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	errs := []string{"{}.fromkeys()", "{}.fromkeys(1)", "divmod(1)", "divmod('a', 1)", "pow(1)", "pow('a', 2)", "pow(2, 2, 'x')",
		"list(map(len, 1))", "list(filter(len, 1))", "list(filter(lambda: 1, [1]))", "list(map(lambda: 1, [1]))", "oct('a')", "hasattr(1)"}
	for _, src := range errs {
		if _, err := Evaluate(src, nil); err == nil {
			t.Errorf("%s should fail", src)
		}
	}
	d := NewDict()
	inner := NewDict()
	inner.Set("x", int64(1))
	d.Set("a", inner)
	d.Set("l", NewList(NewDict()))
	dot := ToDotDict(d)
	if !dot.Dot {
		t.Fatal("not a DotDict")
	}
	if v, _ := dot.Get("a"); !v.(*Dict).Dot {
		t.Errorf("nested dict is not a DotDict")
	}
	if v, _ := dot.Get("l"); !v.(*List).Items[0].(*Dict).Dot {
		t.Errorf("dict in list is not a DotDict")
	}
	if ToDotDict(dot).Len() != 2 {
		t.Errorf("copy length")
	}
}

func TestSetValues(t *testing.T) {
	for src, want := range map[string]string{
		"{1}[0]":               "TypeError: 'set' object is not subscriptable",
		"{[1]}":                "TypeError: unhashable type: 'list'",
		"set([[1]])":           "TypeError: unhashable type: 'list'",
		"frozenset([[1]])":     "TypeError: unhashable type: 'list'",
		"{x for x in [[1]]}":   "TypeError: unhashable type: 'list'",
		"{frozenset({1}): 2}":  "",
		"{1} + {2}":            "TypeError",
		"{1, 2} == [1, 2]":     "",
		"isinstance({1}, set)": "",
		"frozenset() == set()": "",
		"len({1, 1, 2})":       "",
		"{1, 2} < {1, 2, 3}":   "",
		"sorted({3, 1})":       "",
	} {
		v, err := Evaluate(src, nil)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", src, err)
			}
			continue
		}
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: got %v %v want %s", src, Repr(v), err, want)
		}
	}
}

func TestBigIntegersAreReported(t *testing.T) {
	for _, src := range []string{"10**400", "9223372036854775807 + 1", "-9223372036854775807 - 2", "2**62 * 4", "1 << 64", "3 << 62"} {
		if _, err := Evaluate(src, nil); err == nil || !strings.HasPrefix(err.Error(), "OverflowError") {
			t.Errorf("%s: %v", src, err)
		}
	}
	for src, want := range map[string]string{"1**1000": "1", "0**5": "0", "0 << 80": "0", "2**62": "4611686018427387904", "-1 * -5": "5", "5 - 7": "-2"} {
		v, err := Evaluate(src, nil)
		if err != nil || Repr(v) != want {
			t.Errorf("%s: %v %v", src, Repr(v), err)
		}
	}
	if _, err := Evaluate("1 << -1", nil); err == nil {
		t.Error("negative shift")
	}
}

func TestSecretValue(t *testing.T) {
	s := NewSecret("x")
	if Str(s) != "<secret>" || Repr(s) != "Secret(value=<secret>)" || TypeName(s) != "Secret" {
		t.Fatal(Str(s), Repr(s))
	}
	if v, err := GetAttr(s, "value"); err != nil || v != "x" {
		t.Fatal(v, err)
	}
	if _, err := GetAttr(s, "other"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := s.Call(nil, nil); err == nil {
		t.Fatal("expected error")
	}
	d := NewDict()
	d.Set(s, 1)
	d.Set(NewSecret("x"), 2)
	if d.Len() != 2 || Equal(s, NewSecret("x")) || !Equal(s, s) {
		t.Fatal("secrets compare by identity")
	}
}

func TestForeignValues(t *testing.T) {
	p := &Path{S: "a/b"}
	pp := &Path{S: "a/b", Pure: true}
	if runtime.GOOS != "windows" && (Repr(p) != "PosixPath('a/b')" || Repr(pp) != "PurePosixPath('a/b')" || Str(p) != "a/b" || TypeName(pp) != "PurePosixPath") {
		t.Error(Repr(p), Repr(pp))
	}
	if Equal(p, pp) || !Equal(p, &Path{S: "a/b"}) || Equal(p, "a/b") {
		t.Error("path equality")
	}
	d := &Decimal{S: "1.50"}
	if Repr(d) != "Decimal('1.50')" || Str(d) != "1.50" || TypeName(d) != "Decimal" {
		t.Error(Repr(d))
	}
	if !Equal(d, &Decimal{S: "1.5"}) || !Equal(&Decimal{S: "2"}, int64(2)) || !Equal(d, 1.5) || Equal(d, "1.5") || Equal(&Decimal{S: "x"}, d) {
		t.Error("decimal equality")
	}
	b := &ByteArray{B: []byte("ab")}
	if Repr(b) != "bytearray(b'ab')" || TypeName(b) != "bytearray" || !Equal(b, []byte("ab")) || !Equal([]byte("ab"), b) || Equal(b, "ab") {
		t.Error(Repr(b))
	}
	if n, _ := Len(b); n != 2 || Str(b) != "bytearray(b'ab')" {
		t.Error("bytearray len")
	}
	e := &EnumMember{Type: "1", TypeName: "Color", Name: "RED", Value: int64(1), Int: true}
	if Repr(e) != "<Color.RED: 1>" || Str(e) != "Color.RED" || TypeName(e) != "Color" {
		t.Error(Repr(e))
	}
	if !Equal(e, int64(1)) || !Equal(e, &EnumMember{Type: "1", Name: "RED"}) || Equal(e, &EnumMember{Type: "2", Name: "RED"}) {
		t.Error("enum equality")
	}
	plain := &EnumMember{Type: "1", TypeName: "C", Name: "A", Value: int64(1)}
	if Equal(plain, int64(1)) {
		t.Error("plain enum equals value")
	}
	big1, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	bi := &BigInt{V: big1}
	if Repr(bi) != "123456789012345678901234567890" || TypeName(bi) != "int" || !Equal(bi, &BigInt{V: big1}) || Equal(bi, int64(1)) || Equal(bi, "x") {
		t.Error("bigint")
	}
	if !Equal(&BigInt{V: big.NewInt(5)}, int64(5)) {
		t.Error("small bigint")
	}
}
