package constants

import "testing"

func TestIsValidGroupCalendarDayKind(t *testing.T) {
	if !IsValidGroupCalendarDayKind("cancelled") {
		t.Error("cancelled debería ser válido")
	}
	if IsValidGroupCalendarDayKind("flying") {
		t.Error("flying no debería ser válido")
	}
}

// TestIsValidGroupCalendarDayKind_RestRechazado: rest se eliminó del enum
// (design.md §7.3, asignaciones-multiples-por-dia) — un día sin filas ya es
// el descanso, no hace falta un kind para decirlo.
func TestIsValidGroupCalendarDayKind_RestRechazado(t *testing.T) {
	if IsValidGroupCalendarDayKind("rest") {
		t.Error("rest ya no debería ser válido")
	}
}

func TestGetValidGroupCalendarDayKinds(t *testing.T) {
	kinds := GetValidGroupCalendarDayKinds()
	if len(kinds) != 3 {
		t.Errorf("esperaba 3 kinds, obtuve %d", len(kinds))
	}
}
