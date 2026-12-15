package pyexpr

import "fmt"

// Secret is robot.api.types.Secret: a value that is never shown in logs.
type Secret struct {
	Value any
}

// NewSecret wraps a value.
func NewSecret(v any) *Secret { return &Secret{Value: v} }

// String is str(secret).
func (s *Secret) String() string { return "<secret>" }

// PyRepr is repr(secret).
func (s *Secret) PyRepr() string { return "Secret(value=<secret>)" }

// Identity makes secrets compare and hash by identity like Python objects.
func (s *Secret) Identity() string { return fmt.Sprintf("secret:%p", s) }

// TypeName is the Python type name.
func (s *Secret) TypeName() string { return "Secret" }

// GetAttr exposes the value attribute.
func (s *Secret) GetAttr(name string) (any, error) {
	if name == "value" {
		return s.Value, nil
	}
	return nil, errorf("AttributeError", "'Secret' object has no attribute '%s'", name)
}

// Call reports that secrets are not callable.
func (s *Secret) Call([]any, map[string]any) (any, error) {
	return nil, errorf("TypeError", "'Secret' object is not callable")
}
