package constants

// PlanDayKind (alias conceptual PlanActivityKind, design.md §7.5): sin
// "rest" — una plantilla sin actividades en un sequence_no es simplemente
// un slot sin filas. No hay nada que cancelar en un template tampoco, por
// eso GroupCalendarDayKind suma "cancelled" y este no.
type PlanDayKind string

const (
	PlanDayKindOther    PlanDayKind = "other"
	PlanDayKindTraining PlanDayKind = "training"
)

func GetValidPlanDayKinds() []string {
	return []string{
		string(PlanDayKindOther),
		string(PlanDayKindTraining),
	}
}

func IsValidPlanDayKind(kind string) bool {
	for _, k := range GetValidPlanDayKinds() {
		if k == kind {
			return true
		}
	}
	return false
}
