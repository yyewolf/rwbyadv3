package duel

import (
	"fmt"
	"sort"

	"go.starlark.net/starlark"
)

// scriptState is the per-fight card state exposed to scripts as ctx.state.
// The fields are the card's declared state keys, each typed by its default
// value. Reading or writing an undeclared field, or assigning a value of the
// wrong type, is an error.
type scriptState struct {
	fields map[string]starlark.Value
	names  []string // sorted declared field names
}

// newScriptState initialises one fight's state from the card's declared
// defaults. The default values themselves are immutable, so sharing them
// between fights is safe.
func newScriptState(defaults map[string]starlark.Value) *scriptState {
	fields := make(map[string]starlark.Value, len(defaults))
	names := make([]string, 0, len(defaults))
	for name, value := range defaults {
		fields[name] = value
		names = append(names, name)
	}
	sort.Strings(names)
	return &scriptState{fields: fields, names: names}
}

func (s *scriptState) String() string { return fmt.Sprintf("<fight_state %v>", s.names) }
func (s *scriptState) Type() string   { return "fight_state" }
func (s *scriptState) Freeze()        {}
func (s *scriptState) Truth() starlark.Bool {
	return starlark.True
}
func (s *scriptState) Hash() (uint32, error) {
	return 0, fmt.Errorf("unhashable type: %s", s.Type())
}

func (s *scriptState) Attr(name string) (starlark.Value, error) {
	value, ok := s.fields[name]
	if !ok {
		return nil, fmt.Errorf("state has no field %q", name)
	}
	return value, nil
}

func (s *scriptState) AttrNames() []string { return s.names }

func (s *scriptState) SetField(name string, value starlark.Value) error {
	current, ok := s.fields[name]
	if !ok {
		return fmt.Errorf("state has no field %q", name)
	}
	converted, err := coerceState(name, current, value)
	if err != nil {
		return err
	}
	s.fields[name] = converted
	return nil
}

// coerceState converts value to the declared type of the field, which is the
// type of its default: an int field accepts only ints, a float field accepts
// a float or an int, and bool and string fields accept only their own type.
func coerceState(name string, current, value starlark.Value) (starlark.Value, error) {
	switch current.(type) {
	case starlark.Int:
		if v, ok := value.(starlark.Int); ok {
			if _, fits := v.Int64(); !fits {
				return nil, fmt.Errorf("state field %q: int value out of range", name)
			}
			return v, nil
		}
	case starlark.Float:
		switch v := value.(type) {
		case starlark.Float:
			return v, nil
		case starlark.Int:
			if i, fits := v.Int64(); fits {
				return starlark.Float(float64(i)), nil
			}
			return nil, fmt.Errorf("state field %q: int value out of range", name)
		}
	case starlark.Bool:
		if _, ok := value.(starlark.Bool); ok {
			return value, nil
		}
	case starlark.String:
		if _, ok := value.(starlark.String); ok {
			return value, nil
		}
	default:
		return nil, fmt.Errorf("state field %q has an unsupported type %s", name, current.Type())
	}
	return nil, fmt.Errorf("state field %q: expected %s, got %s", name, current.Type(), value.Type())
}
