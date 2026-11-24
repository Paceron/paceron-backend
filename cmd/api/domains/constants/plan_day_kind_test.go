package constants

import "testing"

func TestIsValidPlanDayKind(t *testing.T) {
	if !IsValidPlanDayKind("training") {
		t.Error("training debería ser válido")
	}
	if IsValidPlanDayKind("recovery") {
		t.Error("recovery no debería ser válido")
	}
}

// TestIsValidPlanDayKind_RestRechazado: rest se eliminó del enum (design.md
// §7.3) — un slot del plan sin actividades ya es el descanso.
func TestIsValidPlanDayKind_RestRechazado(t *testing.T) {
	if IsValidPlanDayKind("rest") {
		t.Error("rest ya no debería ser válido")
	}
}

func TestGetValidPlanDayKinds(t *testing.T) {
	kinds := GetValidPlanDayKinds()
	if len(kinds) != 2 {
		t.Errorf("esperaba 2 kinds, obtuve %d", len(kinds))
	}
}
