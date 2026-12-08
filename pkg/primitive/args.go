package primitive

import "fmt"

// ArgString returns the first agent action argument as a string.
func ArgString(args []any, action string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("%s requires a string argument", action)
	}
	v, ok := args[0].(string)
	if !ok {
		return "", fmt.Errorf("%s argument must be a string", action)
	}
	return v, nil
}

// ArgBool returns the first agent action argument as a bool.
func ArgBool(args []any, action string) (bool, error) {
	if len(args) == 0 {
		return false, fmt.Errorf("%s requires a boolean argument", action)
	}
	v, ok := args[0].(bool)
	if !ok {
		return false, fmt.Errorf("%s argument must be a boolean", action)
	}
	return v, nil
}

// ArgFloat returns the first agent action argument as a float64, accepting
// any Go numeric type an agent or JSON decoder passes.
func ArgFloat(args []any, action string) (float64, error) {
	if len(args) == 0 {
		return 0, fmt.Errorf("%s requires a numeric argument", action)
	}
	switch v := args[0].(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	default:
		return 0, fmt.Errorf("%s argument must be a number", action)
	}
}

// ArgStrings returns agent action arguments as strings: either each argument
// is a string, or the only argument is a list of strings ([]string or []any).
func ArgStrings(args []any, action string) ([]string, error) {
	if len(args) == 1 {
		switch v := args[0].(type) {
		case []string:
			return append([]string(nil), v...), nil
		case []any:
			args = v
		}
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		s, ok := a.(string)
		if !ok {
			return nil, fmt.Errorf("%s arguments must be strings", action)
		}
		out = append(out, s)
	}
	return out, nil
}
