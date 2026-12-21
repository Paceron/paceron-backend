package aiassistant

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTurnTimeoutSegunDondeCorreElModelo(t *testing.T) {
	assert.Equal(t, 150*time.Second, TurnTimeout(DeviceGPU))
	assert.Equal(t, 660*time.Second, TurnTimeout(DeviceCPU))
	assert.Equal(t, 150*time.Second, TurnTimeout(""), "si no se sabe, GPU")
}
