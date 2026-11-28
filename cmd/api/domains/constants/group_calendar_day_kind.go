package constants

// GroupCalendarDayKind extiende PlanActivityKind con un 3er valor, cancelled,
// que no tiene sentido en un template (solo existe en el calendario real).
//
// Sin "rest" (design.md §7.3, asignaciones-multiples-por-dia): un día de
// descanso ya no tiene ninguna representación server-side — ni fila
// centinela, ni booleano, ni marcador. Un día sin asignaciones ES el
// descanso; "Descanso" es una etiqueta que pone el frontend del plan cuando
// un slot no tiene actividades, no un kind que viaje a la base.
type GroupCalendarDayKind string

const (
	GroupCalendarDayKindOther     GroupCalendarDayKind = "other"
	GroupCalendarDayKindTraining  GroupCalendarDayKind = "training"
	GroupCalendarDayKindCancelled GroupCalendarDayKind = "cancelled"
)

func GetValidGroupCalendarDayKinds() []string {
	return []string{
		string(GroupCalendarDayKindOther),
		string(GroupCalendarDayKindTraining),
		string(GroupCalendarDayKindCancelled),
	}
}

func IsValidGroupCalendarDayKind(kind string) bool {
	for _, k := range GetValidGroupCalendarDayKinds() {
		if k == kind {
			return true
		}
	}
	return false
}
