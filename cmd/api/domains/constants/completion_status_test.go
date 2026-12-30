package constants

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseCompletionStatus(t *testing.T) {
	for raw, want := range map[string]CompletionStatus{
		"completed": CompletionStatusCompleted, "completa": CompletionStatusCompleted, "terminada": CompletionStatusCompleted,
		"partial": CompletionStatusPartial, "skipped": CompletionStatusSkipped,
	} {
		got, ok := ParseCompletionStatus(raw)
		assert.True(t, ok, raw)
		assert.Equal(t, want, got, raw)
	}
	_, ok := ParseCompletionStatus("wip manual")
	assert.False(t, ok)
}
