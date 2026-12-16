package cardref

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Ref
		wantErr error
	}{
		{name: "empty is empty", input: "", want: Ref{}},
		{name: "spaces are empty", input: "   ", want: Ref{}},
		{name: "first card", input: "1", want: Ref{Number: 1}},
		{name: "later card", input: "42", want: Ref{Number: 42}},
		{name: "padded number", input: " 7 ", want: Ref{Number: 7}},
		{name: "zero is kept for the caller", input: "0", want: Ref{Number: 0}},
		{name: "negative is kept for the caller", input: "-3", want: Ref{Number: -3}},
		{name: "latest", input: "latest", want: Ref{Latest: true, Number: 1}},
		{name: "latest padded", input: " Latest ", want: Ref{Latest: true, Number: 1}},
		{
			name:    "word is refused",
			input:   "latst",
			wantErr: ErrNotACardRef,
		},
		{
			name:    "number and word",
			input:   "1latest",
			wantErr: ErrNotACardRef,
		},
		{
			name:    "decimal is refused",
			input:   "1.5",
			wantErr: ErrNotACardRef,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Parse(%q) error = %v, want %v", tt.input, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}
}

func TestRefEmpty(t *testing.T) {
	tests := []struct {
		ref  Ref
		want bool
	}{
		{ref: Ref{}, want: true},
		{ref: Ref{Number: 0}, want: true},
		{ref: Ref{Number: 1}, want: false},
		{ref: Ref{Latest: true}, want: false},
	}

	for _, tt := range tests {
		if got := tt.ref.Empty(); got != tt.want {
			t.Fatalf("Ref(%+v).Empty() = %v, want %v", tt.ref, got, tt.want)
		}
	}
}

func TestRefString(t *testing.T) {
	tests := []struct {
		ref  Ref
		want string
	}{
		{ref: Ref{}, want: "0"},
		{ref: Ref{Number: 12}, want: "12"},
		{ref: Ref{Latest: true}, want: "latest"},
	}

	for _, tt := range tests {
		if got := tt.ref.String(); got != tt.want {
			t.Fatalf("Ref(%+v).String() = %q, want %q", tt.ref, got, tt.want)
		}
	}
}

func TestExplain(t *testing.T) {
	if msg, ok := Explain(ErrNoSuchCard); !ok || msg == "" {
		t.Errorf("no such card is a player mistake")
	}
	if msg, ok := Explain(errors.Join(ErrNotACardRef)); !ok || msg == "" {
		t.Errorf("a bad reference is a player mistake")
	}
	if _, ok := Explain(errors.New("db down")); ok {
		t.Errorf("a real failure is not a player mistake")
	}
}
