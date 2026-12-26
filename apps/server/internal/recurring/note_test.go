package recurring

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNote(t *testing.T) {
	assert.Equal(t, "Định kỳ: Tiền nhà", Note("Tiền nhà"))
	assert.Equal(t, "Định kỳ: Tiền nhà", Note("Định kỳ: Tiền nhà"), "never twice")
	assert.Equal(t, "Tiền nhà", PlainName("Định kỳ: Tiền nhà"))
	assert.Equal(t, "Tiền nhà định kỳ", PlainName("Tiền nhà định kỳ"))
}
