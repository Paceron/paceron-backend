package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lazyLeaderboardEntry arma una entrada con el mismo shape que produce el
// service: métricas ya agregadas y sin nombre resuelto.
func lazyLeaderboardEntry(athleteID, timeMs int64, distance float64) LeaderboardEntry {
	row := scopedRow(kindRitmoContinuo, ptrInt(5), ptrInt(1000), timeMs, ptrFloat(distance), day(1))
	return NewLeaderboardEntry(athleteID, "", "", []ScopedSeries{row}, DefaultTolerance)
}

func namedLeaderboardEntry(athleteID, timeMs int64, distance float64, name string) LeaderboardEntry {
	entry := lazyLeaderboardEntry(athleteID, timeMs, distance)
	entry.Name = name
	entry.Surname = name
	return entry
}

// Paridad byte a byte con el camino que resolvía todos los nombres antes de
// ordenar, y el resolver recibe solo los IDs de la página cuando no hay empates
// que la crucen.
func TestBuildLeaderboardLazy_ParidadYPaginaAcotada(t *testing.T) {
	named := make([]LeaderboardEntry, 0, 25)
	blank := make([]LeaderboardEntry, 0, 25)
	names := make(map[int64]AthleteName, 25)
	for i := int64(1); i <= 25; i++ {
		timeMs := 300000 - i*1000
		named = append(named, namedLeaderboardEntry(i, timeMs, 1000, fmt.Sprintf("Name%02d", i)))
		blank = append(blank, lazyLeaderboardEntry(i, timeMs, 1000))
		names[i] = AthleteName{Name: fmt.Sprintf("Name%02d", i), Surname: fmt.Sprintf("Name%02d", i)}
	}

	expected := BuildLeaderboard(named, SortBestTimeMs, OrderAsc, 2, 5, 7, DataQuality{})

	var requested []int64
	actual, err := BuildLeaderboardLazy(blank, SortBestTimeMs, OrderAsc, 2, 5, 7, DataQuality{},
		func(ids []int64) (map[int64]AthleteName, error) {
			requested = append([]int64(nil), ids...)
			out := make(map[int64]AthleteName, len(ids))
			for _, id := range ids {
				if name, ok := names[id]; ok {
					out[id] = name
				}
			}
			return out, nil
		})
	require.NoError(t, err)

	assert.Equal(t, expected, actual)
	expectedJSON, err := json.Marshal(expected)
	require.NoError(t, err)
	actualJSON, err := json.Marshal(actual)
	require.NoError(t, err)
	assert.Equal(t, string(expectedJSON), string(actualJSON))

	// Página 2 = puestos 6..10: los cinco corredores más rápidos después del top 5.
	assert.ElementsMatch(t, []int64{20, 19, 18, 17, 16}, requested)
	assert.Len(t, actual.Items, 5)
}

// Un empate que cruza el borde de la página obliga a resolver el grupo completo
// (el desempate alfabético decide quién entra), pero nunca el resto del roster.
func TestBuildLeaderboardLazy_EmpateQueCruzaLaPagina(t *testing.T) {
	named := []LeaderboardEntry{
		namedLeaderboardEntry(1, 230000, 1000, "Ana"),
		namedLeaderboardEntry(2, 230000, 1000, "Beto"),
		namedLeaderboardEntry(3, 230000, 1000, "Caro"),
		namedLeaderboardEntry(4, 230000, 1000, "Dani"),
		namedLeaderboardEntry(5, 230000, 1000, "Eli"),
		namedLeaderboardEntry(6, 230000, 1000, "Fabi"),
	}
	blank := make([]LeaderboardEntry, 0, len(named))
	names := make(map[int64]AthleteName, len(named))
	for _, entry := range named {
		blank = append(blank, lazyLeaderboardEntry(entry.AthleteUserID, 230000, 1000))
		names[entry.AthleteUserID] = AthleteName{Name: entry.Name, Surname: entry.Surname}
	}

	for _, page := range []int{1, 2} {
		expected := BuildLeaderboard(named, SortBestTimeMs, OrderAsc, page, 3, 0, DataQuality{})
		var requested []int64
		actual, err := BuildLeaderboardLazy(blank, SortBestTimeMs, OrderAsc, page, 3, 0, DataQuality{},
			func(ids []int64) (map[int64]AthleteName, error) {
				requested = append([]int64(nil), ids...)
				out := make(map[int64]AthleteName, len(ids))
				for _, id := range ids {
					out[id] = names[id]
				}
				return out, nil
			})
		require.NoError(t, err, "page %d", page)
		assert.Equal(t, expected, actual, "page %d", page)
		assert.ElementsMatch(t, []int64{1, 2, 3, 4, 5, 6}, requested, "page %d: el empate completo", page)
	}
}

// Regresión: con distinto valor de desempate y una fila sin tiempo, el orden
// relativo de esa fila depende del nombre. La ventana no puede cortar el grupo
// aunque el valor de sort sea el mismo.
func TestBuildLeaderboardLazy_VentanaSeguraConBestTimeNil(t *testing.T) {
	distance := 1000.0
	best10, best20 := int64(10), int64(20)
	named := []LeaderboardEntry{
		{AthleteUserID: 1, Name: "Zeta", Surname: "Zeta", TotalDistanceM: &distance},
		{AthleteUserID: 2, Name: "Beto", Surname: "Beto", BestTimeMs: &best10, TotalDistanceM: &distance},
		{AthleteUserID: 3, Name: "Caro", Surname: "Caro", BestTimeMs: &best20, TotalDistanceM: &distance},
	}
	blank := make([]LeaderboardEntry, 0, len(named))
	names := make(map[int64]AthleteName, len(named))
	for _, entry := range named {
		blank = append(blank, LeaderboardEntry{
			AthleteUserID: entry.AthleteUserID, BestTimeMs: entry.BestTimeMs,
			TotalDistanceM: entry.TotalDistanceM,
		})
		names[entry.AthleteUserID] = AthleteName{Name: entry.Name, Surname: entry.Surname}
	}

	// Con nombres el orden completo es Beto (10), Caro (20), Zeta (sin tiempo):
	// la página 2 de tamaño 2 debe devolver a Zeta, no a Caro.
	expected := BuildLeaderboard(named, SortTotalDistanceM, OrderAsc, 2, 2, 0, DataQuality{})
	require.Len(t, expected.Items, 1)
	assert.Equal(t, int64(1), expected.Items[0].AthleteUserID)
	assert.Equal(t, "Zeta", expected.Items[0].Name)

	var requested []int64
	actual, err := BuildLeaderboardLazy(blank, SortTotalDistanceM, OrderAsc, 2, 2, 0, DataQuality{},
		func(ids []int64) (map[int64]AthleteName, error) {
			requested = append([]int64(nil), ids...)
			out := make(map[int64]AthleteName, len(ids))
			for _, id := range ids {
				out[id] = names[id]
			}
			return out, nil
		})
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
	assert.ElementsMatch(t, []int64{1, 2, 3}, requested,
		"el grupo sin desempate resoluble se resuelve completo")
}

func TestBuildLeaderboardLazy_ResolverError(t *testing.T) {
	_, err := BuildLeaderboardLazy([]LeaderboardEntry{lazyLeaderboardEntry(1, 230000, 1000)},
		SortBestTimeMs, OrderAsc, 1, 20, 0, DataQuality{},
		func([]int64) (map[int64]AthleteName, error) {
			return nil, errors.New("lookup caído")
		})

	require.EqualError(t, err, "lookup caído")
}

// Sin resolver (nombres ya presentes) el resultado es exactamente el histórico.
func TestBuildLeaderboardLazy_SinResolverNoCambiaNada(t *testing.T) {
	entries := []LeaderboardEntry{
		namedLeaderboardEntry(3, 240000, 1000, "Caro"),
		namedLeaderboardEntry(1, 220000, 1000, "Ana"),
		namedLeaderboardEntry(2, 260000, 1000, "Beto"),
	}

	actual, err := BuildLeaderboardLazy(entries, SortBestTimeMs, OrderAsc, 1, 20, 0, DataQuality{}, nil)
	require.NoError(t, err)
	assert.Equal(t, BuildLeaderboard(entries, SortBestTimeMs, OrderAsc, 1, 20, 0, DataQuality{}), actual)
}
