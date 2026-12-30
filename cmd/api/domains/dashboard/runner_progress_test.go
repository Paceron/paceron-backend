package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func progressRow(session int64, date, kind, name string, ms int64, meters float64) ScopedSeries {
	day, _ := time.Parse(DateLayoutISO, date)
	return ScopedSeries{
		Series: Series{Kind: kind, DurationMs: &ms, DistanceMeters: &meters}, SessionInstanceID: session, SessionDate: day, ExerciseName: name,
	}
}

func TestBuildRunnerProgress(t *testing.T) {
	today := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC) // miércoles
	rows := []ScopedSeries{
		progressRow(3, "2026-12-29", kindVelocidadDistancia, "400 m", 80_000, 400),  // 18 km/h
		progressRow(1, "2026-12-15", kindVelocidadDistancia, "400 m", 100_000, 400), // 14,4
		progressRow(1, "2026-12-15", kindVelocidadDistancia, "400 m", 96_000, 400),  // 15
		progressRow(4, "2025-01-10", kindVelocidadTiempo, "1 min", 60_000, 250),
		progressRow(2, "2026-12-16", kindElongacion, "Estirar", 600_000, 0),
	}

	got := BuildRunnerProgress(rows, today)

	require.True(t, got.HasData)
	require.Len(t, got.Weeks, RunnerProgressWeeks)
	assert.Equal(t, "2026-12-28", got.Weeks[11].WeekStart)
	assert.Equal(t, RunnerProgressWeek{WeekStart: "2026-12-28", Sessions: 1, DistanceM: 400, TimeMs: 80_000}, got.Weeks[11])
	assert.Equal(t, 2, got.Weeks[9].Sessions, "dos sesiones en la semana del 14")
	assert.Zero(t, got.Weeks[10].Sessions, "una semana sin entrenar va en cero, no se saltea")
	assert.Equal(t, 4, got.Totals.Sessions)
	assert.Equal(t, "2025-01-10", *got.Totals.Since)

	require.Len(t, got.Records, 2, "la elongación no tiene marca")
	record := got.Records[0]
	assert.Equal(t, "400 m", record.Name)
	assert.Equal(t, "speed", record.Metric)
	assert.InDelta(t, 18, record.Value, 0.01)
	assert.InDelta(t, 15, *record.Previous, 0.01, "supera a la mejor de antes, no a la última")
	assert.InDelta(t, 20, *record.ImprovePct, 0.1)
	assert.Equal(t, "2026-12-29", record.Date)
	assert.Nil(t, got.Records[1].Previous)
	assert.Equal(t, "distance", got.Records[1].Metric)

	require.Len(t, got.Exercises, 1, "con una sola sesión no hay evolución")
	assert.Len(t, got.Exercises[0].Points, 2, "un punto por día: el mejor")
}

func TestBuildRunnerProgress_SinDatos(t *testing.T) {
	got := BuildRunnerProgress(nil, time.Now())
	assert.False(t, got.HasData)
	assert.Len(t, got.Weeks, RunnerProgressWeeks)
	assert.NotNil(t, got.Records)
	assert.Nil(t, got.Totals.Since)
}
