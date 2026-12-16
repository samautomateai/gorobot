package running

import "strings"

// splitTyped separates "name: type" like search_variable(parse_type=True):
// the base is split at the last ": " and the type is validated later.
func splitTyped(base string) (string, string) {
	i := strings.LastIndex(base, ": ")
	if i <= 0 {
		return base, ""
	}
	return base[:i], base[i+2:]
}

// typeDisplay returns the converter type name of a type spec.
func typeDisplay(typ string) string {
	info, err := ParseType(typ)
	if err != nil {
		return typ
	}
	return info.TypeName()
}

// convertTyped converts a value to the given type; errors are RF conversion
// messages without a kind prefix ("Value 'x' cannot be converted to ...").
func convertTyped(v any, typ string) (any, error) {
	info, err := ParseType(typ)
	if err != nil {
		return nil, err
	}
	if err := info.validateVarType(); err != nil {
		return nil, err
	}
	return info.Convert(v, nil, "Value")
}

// convertNamed converts with a kind and name, returning a ValueError message
// such as "ValueError: Argument 'x' got value 'y' that cannot be converted
// to integer.".
func convertNamed(info *TypeInfo, v any, name *string, kind string) (any, error) {
	out, err := info.Convert(v, name, kind)
	if err != nil {
		return nil, failf("ValueError: %s", err.Error())
	}
	return out, nil
}
