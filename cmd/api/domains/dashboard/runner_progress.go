package dashboard

import (
	"sort"
	"time"
)

const (
	// RunnerProgressWeeks son las semanas del gráfico de volumen.
	RunnerProgressWeeks = 12
	// runnerProgressMaxExercises acota las curvas a los ejercicios más recientes.
	runnerProgressMaxExercises = 8
)

// RunnerProgressResponse es el contrato de GET /dashboard/runner-progress: cuánto
// viene entrenando el corredor, sus marcas y cómo evolucionó cada ejercicio.
type RunnerProgressResponse struct {
	HasData   bool                     `json:"has_data"`
	Weeks     []RunnerProgressWeek     `json:"weeks"`
	Totals    RunnerProgressTotals     `json:"totals"`
	Records   []RunnerProgressRecord   `json:"records"`
	Exercises []RunnerProgressExercise `json:"exercises"`
}

type RunnerProgressWeek struct {
	WeekStart string  `json:"week_start"`
	Sessions  int     `json:"sessions"`
	DistanceM float64 `json:"distance_m"`
	TimeMs    int64   `json:"time_ms"`
}

// RunnerProgressTotals es todo el historial.
type RunnerProgressTotals struct {
	Sessions  int     `json:"sessions"`
	DistanceM float64 `json:"distance_m"`
	TimeMs    int64   `json:"time_ms"`
	Since     *string `json:"since"`
}

// RunnerProgressRecord es la mejor marca en un ejercicio. Metric dice qué se
// compara: "speed" (km/h) o "distance" (m). Previous es la marca que superó, null
// si es la única sesión.
type RunnerProgressRecord struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Metric     string   `json:"metric"`
	Value      float64  `json:"value"`
	Date       string   `json:"date"`
	Previous   *float64 `json:"previous"`
	Sessions   int      `json:"sessions"`
	SpeedKph   *float64 `json:"speed_kph"`
	TimeMs     *int64   `json:"time_ms"`
	DistanceM  *float64 `json:"distance_m"`
	ImprovePct *float64 `json:"improve_pct"`
}

// RunnerProgressExercise es la mejor marca de cada sesión, en orden.
type RunnerProgressExercise struct {
	Name   string                `json:"name"`
	Kind   string                `json:"kind"`
	Metric string                `json:"metric"`
	Points []RunnerProgressPoint `json:"points"`
}

type RunnerProgressPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// progressMetric es qué se mejora en cada tipo: a tiempo fijo, la distancia; en
// los demás, la velocidad. "" si el tipo no tiene marca.
func progressMetric(kind string) string {
	switch RunnerKpiTab(kind) {
	case RunnerKpiTabVelocidadTiempo:
		return "distance"
	case RunnerKpiTabRitmoContinuo, RunnerKpiTabVelocidadDistancia:
		return "speed"
	default:
		return ""
	}
}

func progressValue(metric string, achieved SeriesAchieved) (float64, bool) {
	if metric == "distance" {
		if achieved.DistanceM == nil || *achieved.DistanceM <= 0 {
			return 0, false
		}
		return *achieved.DistanceM, true
	}
	speed := achievedSpeedKph(achieved)
	if speed == nil || *speed <= 0 {
		return 0, false
	}
	return *speed, true
}

func mondayOf(date time.Time) time.Time {
	day := runnerDateOnly(date)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

// BuildRunnerProgress arma el progreso con todas las series del corredor. Reusa
// las reglas de validez y velocidad del tablero, así una marca de acá es la misma
// que se ve allá.
func BuildRunnerProgress(rows []ScopedSeries, today time.Time) RunnerProgressResponse {
	first := mondayOf(today).AddDate(0, 0, -7*(RunnerProgressWeeks-1))
	response := RunnerProgressResponse{
		HasData: len(rows) > 0, Weeks: make([]RunnerProgressWeek, RunnerProgressWeeks),
		Records: []RunnerProgressRecord{}, Exercises: []RunnerProgressExercise{},
	}
	for i := range response.Weeks {
		response.Weeks[i].WeekStart = FormatDate(first.AddDate(0, 0, 7*i))
	}

	type best struct {
		value    float64
		achieved SeriesAchieved
	}
	type track struct {
		name, kind, metric string
		order              []string
		byDate             map[string]best
	}
	weekSessions := make([]map[int64]struct{}, RunnerProgressWeeks)
	sessions := map[int64]struct{}{}
	tracks := map[string]*track{}

	ordered := append([]ScopedSeries(nil), rows...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].SessionDate.Before(ordered[j].SessionDate) })
	for _, row := range ordered {
		achieved, date := row.Achieved(), FormatDate(row.SessionDate)
		if response.Totals.Since == nil {
			since := date
			response.Totals.Since = &since
		}
		distance := 0.0
		if achieved.DistanceM != nil {
			distance = *achieved.DistanceM
		}
		sessions[row.SessionInstanceID] = struct{}{}
		response.Totals.DistanceM += distance
		response.Totals.TimeMs += achieved.TimeMs
		if week := int(mondayOf(row.SessionDate).Sub(first).Hours() / (24 * 7)); week >= 0 && week < RunnerProgressWeeks && !row.SessionDate.Before(first) {
			if weekSessions[week] == nil {
				weekSessions[week] = map[int64]struct{}{}
			}
			weekSessions[week][row.SessionInstanceID] = struct{}{}
			response.Weeks[week].DistanceM += distance
			response.Weeks[week].TimeMs += achieved.TimeMs
		}

		metric := progressMetric(row.Kind)
		if metric == "" || !row.Valid() {
			continue
		}
		value, ok := progressValue(metric, achieved)
		if !ok {
			continue
		}
		key := row.Kind + "|" + row.ExerciseName
		t := tracks[key]
		if t == nil {
			t = &track{name: row.ExerciseName, kind: row.Kind, metric: metric, byDate: map[string]best{}}
			tracks[key] = t
		}
		current, seen := t.byDate[date]
		if !seen {
			t.order = append(t.order, date)
		}
		if !seen || value > current.value {
			t.byDate[date] = best{value: value, achieved: achieved}
		}
	}
	response.Totals.Sessions = len(sessions)
	for i, set := range weekSessions {
		response.Weeks[i].Sessions = len(set)
	}

	list := make([]*track, 0, len(tracks))
	for _, t := range tracks {
		list = append(list, t)
	}
	// Primero lo entrenado más recientemente; el nombre desempata.
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].order[len(list[i].order)-1], list[j].order[len(list[j].order)-1]
		if a != b {
			return a > b
		}
		return list[i].name < list[j].name
	})
	for _, t := range list {
		record := RunnerProgressRecord{Name: t.name, Kind: t.kind, Metric: t.metric, Sessions: len(t.order)}
		points := make([]RunnerProgressPoint, 0, len(t.order))
		for _, date := range t.order {
			b := t.byDate[date]
			points = append(points, RunnerProgressPoint{Date: date, Value: b.value})
			if b.value <= record.Value {
				continue
			}
			if record.Value > 0 {
				previous := record.Value
				improve := (b.value - previous) / previous * 100
				record.Previous, record.ImprovePct = &previous, &improve
			}
			timeMs := b.achieved.TimeMs
			record.Value, record.Date = b.value, date
			record.TimeMs, record.DistanceM, record.SpeedKph = &timeMs, b.achieved.DistanceM, achievedSpeedKph(b.achieved)
		}
		response.Records = append(response.Records, record)
		if len(points) >= 2 && len(response.Exercises) < runnerProgressMaxExercises {
			response.Exercises = append(response.Exercises, RunnerProgressExercise{Name: t.name, Kind: t.kind, Metric: t.metric, Points: points})
		}
	}
	return response
}
