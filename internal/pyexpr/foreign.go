package pyexpr

import (
	"fmt"
	"math/big"
	"runtime"
	"strings"
)

// Values produced by argument conversion for library keywords written in
// other languages. They are language neutral: each library wrapper maps them
// to its own native objects (pathlib.Path, decimal.Decimal, enum members...).

// Equaler lets a value define equality with other values.
type Equaler interface {
	PyEqual(other any) (equal, handled bool)
}

// Path is a file system path (pathlib.Path); Pure marks pure paths
// (pathlib.PurePath) that do not access the file system.
type Path struct {
	S    string
	Pure bool
}

func (p *Path) String() string { return p.S }

// PyRepr uses the POSIX form like pathlib.
func (p *Path) PyRepr() string {
	return p.TypeName() + "(" + Repr(strings.ReplaceAll(p.S, "\\", "/")) + ")"
}

// TypeName is the concrete pathlib class on this platform.
func (p *Path) TypeName() string {
	flavour := "Posix"
	if runtime.GOOS == "windows" {
		flavour = "Windows"
	}
	if p.Pure {
		return "Pure" + flavour + "Path"
	}
	return flavour + "Path"
}
func (p *Path) PyEqual(o any) (bool, bool) {
	if q, ok := o.(*Path); ok {
		return p.S == q.S && p.Pure == q.Pure, true
	}
	return false, true
}

// BigInt is an integer outside the 64-bit range.
type BigInt struct{ V *big.Int }

func (b *BigInt) String() string   { return b.V.String() }
func (b *BigInt) PyRepr() string   { return b.V.String() }
func (b *BigInt) TypeName() string { return "int" }
func (b *BigInt) PyEqual(o any) (bool, bool) {
	switch x := o.(type) {
	case *BigInt:
		return b.V.Cmp(x.V) == 0, true
	case int64:
		return b.V.Cmp(big.NewInt(x)) == 0, true
	}
	return false, true
}

// Decimal is decimal.Decimal; S is its canonical string form.
type Decimal struct{ S string }

func (d *Decimal) String() string   { return d.S }
func (d *Decimal) PyRepr() string   { return "Decimal('" + d.S + "')" }
func (d *Decimal) TypeName() string { return "Decimal" }
func (d *Decimal) Rat() (*big.Rat, bool) {
	return new(big.Rat).SetString(d.S)
}
func (d *Decimal) PyEqual(o any) (bool, bool) {
	a, ok := d.Rat()
	if !ok {
		return false, true
	}
	switch x := o.(type) {
	case *Decimal:
		b, ok := x.Rat()
		return ok && a.Cmp(b) == 0, true
	case int64:
		return a.Cmp(new(big.Rat).SetInt64(x)) == 0, true
	case float64:
		b := new(big.Rat)
		if b.SetFloat64(x) == nil {
			return false, true
		}
		return a.Cmp(b) == 0, true
	}
	return false, true
}

// ByteArray is a mutable byte sequence (bytearray).
type ByteArray struct{ B []byte }

func (b *ByteArray) String() string   { return Repr(b) }
func (b *ByteArray) PyRepr() string   { return "bytearray(" + Repr(b.B) + ")" }
func (b *ByteArray) TypeName() string { return "bytearray" }
func (b *ByteArray) PyLen() (int, error) {
	return len(b.B), nil
}
func (b *ByteArray) PyEqual(o any) (bool, bool) {
	switch x := o.(type) {
	case *ByteArray:
		return string(b.B) == string(x.B), true
	case []byte:
		return string(b.B) == string(x), true
	}
	return false, true
}

// EnumMember is a member of an enumeration defined by a library. Type is
// the wrapper's handle of the enumeration type.
type EnumMember struct {
	Type     string
	TypeName string
	Name     string
	Value    any
	// Int marks members of integer enumerations (IntEnum), which compare
	// equal to their values.
	Int bool
}

func (e *EnumMember) String() string { return e.TypeName + "." + e.Name }
func (e *EnumMember) PyRepr() string {
	return fmt.Sprintf("<%s.%s: %s>", e.TypeName, e.Name, Repr(e.Value))
}
func (e *EnumMember) PyTypeName() string { return e.TypeName }
func (e *EnumMember) Identity() string   { return "enum:" + e.Type + ":" + e.Name }
func (e *EnumMember) PyEqual(o any) (bool, bool) {
	if f, ok := o.(*EnumMember); ok {
		return f.Type == e.Type && f.Name == e.Name, true
	}
	if e.Int {
		return Equal(e.Value, o), true
	}
	return false, true
}

func equalForeign(a, b any) (bool, bool) {
	if e, ok := a.(Equaler); ok {
		return e.PyEqual(b)
	}
	if e, ok := b.(Equaler); ok {
		return e.PyEqual(a)
	}
	return false, false
}
