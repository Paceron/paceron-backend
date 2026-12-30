package services

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/dbs"
)

func TestNormalizeCompetitionName(t *testing.T) {
	limit := strings.Repeat("ñ", competition.MaxNameLength)
	cases := []struct {
		name string
		in   *string
		want *string
	}{
		{"ausente queda sin nombre", nil, nil},
		{"solo espacios queda sin nombre", strPtr("   "), nil},
		{"recorta los bordes", strPtr("  Desafío de diciembre "), strPtr("Desafío de diciembre")},
		{"el largo se cuenta en caracteres, no en bytes", &limit, &limit},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeCompetitionName(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	_, err := normalizeCompetitionName(strPtr(limit + "a"))
	assert.ErrorIs(t, err, ErrCompetitionInvalid)
}

func TestCompetitionLabel(t *testing.T) {
	assert.Equal(t, "Vuelta al parque", competitionLabel(&dbs.Competition{Name: strPtr("Vuelta al parque")}, "La competencia"))
	assert.Equal(t, "La competencia", competitionLabel(&dbs.Competition{}, "La competencia"))
}

func TestCloseEffects_StampUsaElNombre(t *testing.T) {
	bundle := &competitionBundle{comp: &dbs.Competition{ID: 9, Name: strPtr("Vuelta al parque")}, participants: []int64{7}}
	stamps, _ := closeEffects(bundle, []int64{7}, bundle.comp.StartAt)
	require.Len(t, stamps, 1)
	assert.Equal(t, "Vuelta al parque", stamps[0].SourceName)

	bundle.comp.Name = nil
	stamps, _ = closeEffects(bundle, []int64{7}, bundle.comp.StartAt)
	assert.Equal(t, "Competencia 9", stamps[0].SourceName)
}

func TestToCompetitionResponse_IncluyeNombre(t *testing.T) {
	assert.Equal(t, "Vuelta al parque", *toCompetitionResponse(&dbs.Competition{Name: strPtr("Vuelta al parque")}, nil, nil).Name)
	assert.Nil(t, toCompetitionResponse(&dbs.Competition{}, nil, nil).Name)
}
