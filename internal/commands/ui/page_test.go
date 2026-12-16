package ui

import "testing"

func TestPaginate(t *testing.T) {
	tests := []struct {
		name                        string
		count, index                int
		wantIndex, wantLast, lo, hi int
	}{
		{"empty", 0, 0, 0, 0, 0, 0},
		{"first page", 25, 0, 0, 2, 0, 10},
		{"last partial page", 25, 2, 2, 2, 20, 25},
		{"before first wraps to last", 25, -1, 2, 2, 20, 25},
		{"past last wraps to first", 25, 3, 0, 2, 0, 10},
		{"exact multiple", 20, 1, 1, 1, 10, 20},
		{"empty wraps", 0, -1, 0, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Paginate(tt.count, tt.index)
			if p.Index != tt.wantIndex || p.Last != tt.wantLast || p.Lo != tt.lo || p.Hi != tt.hi {
				t.Errorf("Paginate(%d, %d) = %+v, want index %d last %d [%d, %d)",
					tt.count, tt.index, p, tt.wantIndex, tt.wantLast, tt.lo, tt.hi)
			}
		})
	}
}

func TestTurn(t *testing.T) {
	if got := Turn(3, ActionNext); got != 4 {
		t.Errorf("next: %d", got)
	}
	if got := Turn(3, ActionPrev); got != 2 {
		t.Errorf("prev: %d", got)
	}
	if got := Turn(3, ActionRefresh); got != 3 {
		t.Errorf("refresh: %d", got)
	}
}
