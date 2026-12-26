package tools

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIconsMatchTheForms keeps the icons the model may pick equal to those the forms
// offer, so whatever it creates can be edited by hand.
func TestIconsMatchTheForms(t *testing.T) {
	data, err := os.ReadFile("../../../../../packages/shared/icons.json")
	require.NoError(t, err)
	var shared struct {
		Pickers map[string][]string        `json:"pickers"`
		Palette []string                   `json:"palette"`
		Icons   map[string]json.RawMessage `json:"icons"`
	}
	require.NoError(t, json.Unmarshal(data, &shared))
	for form, text := range map[string]string{"category": categoryIcons, "wallet": walletIcons, "goal": goalIcons} {
		assert.Equal(t, "enum("+strings.Join(shared.Pickers[form], ",")+")", text, form)
		assert.Len(t, shared.Pickers[form], 30, form)
		for _, icon := range shared.Pickers[form] {
			assert.Contains(t, shared.Icons, icon)
		}
	}
	assert.Len(t, shared.Palette, 27)
	for _, color := range shared.Palette {
		if strings.Contains(colorText, color) {
			return
		}
	}
	assert.Fail(t, "the model is offered no color of the palette")
}
