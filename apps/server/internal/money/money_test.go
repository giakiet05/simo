package money

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAndFormat(t *testing.T) {
	for text, want := range map[string]Amount{
		"0": 0, "45000": 4_500_000, "12.5": 1250, "-12.05": -1205, "7.5000": 750, "999999999": Max, "99999999999999": MaxTotal,
	} {
		got, err := Parse(text)
		require.NoError(t, err, text)
		assert.Equal(t, want, got, text)
	}
	for _, text := range []string{"", "-", ".5", "5.", "1.234", "1,000", "1e5", "abc", "+1", "9999999999999999"} {
		_, err := Parse(text)
		assert.ErrorIs(t, err, ErrInvalid, text)
	}
	assert.Equal(t, "12.5", Amount(1250).String())
	assert.Equal(t, "-0.05", Amount(-5).String())
	assert.Equal(t, "45000", FromUnits(45000).String())
}

func TestManySmallAmountsStayExact(t *testing.T) {
	step, err := Parse("0.1")
	require.NoError(t, err)
	var sum Amount
	for range 1000 {
		sum += step
	}
	assert.Equal(t, "100", sum.String())
}

func TestJSONUsesStrings(t *testing.T) {
	data, err := json.Marshal(FromUnits(45000))
	require.NoError(t, err)
	assert.Equal(t, `"45000"`, string(data))
	var amount Amount
	assert.Error(t, json.Unmarshal([]byte(`45000`), &amount))
	require.NoError(t, json.Unmarshal([]byte(`"12.50"`), &amount))
	assert.Equal(t, Amount(1250), amount)
}

func TestMulDivRounds(t *testing.T) {
	assert.Equal(t, Amount(333), Amount(1000).MulDiv(1, 3))
	assert.Equal(t, Amount(667), Amount(2000).MulDiv(1, 3))
	assert.Equal(t, Amount(-667), Amount(-2000).MulDiv(1, 3))
	assert.Equal(t, Amount(0), Amount(5).MulDiv(1, 0))
	assert.Equal(t, FromUnits(334), Amount(33350).RoundUnits())
	assert.Equal(t, MaxTotal, MaxTotal.MulDiv(1_000_000, 1), "stops instead of wrapping around")
	assert.Equal(t, -MaxTotal, (-MaxTotal).MulDiv(1_000_000, 1))
}

func TestParseHuman(t *testing.T) {
	for text, want := range map[string]int64{
		"50k": 50_000, "1.5tr": 1_500_000, "1,5 tr": 1_500_000, "1tr2": 1_200_000, "45.000": 45_000, "45,000": 45_000, "1,250,000": 1_250_000,
		"45000d": 45_000, "2 cu": 2_000_000, "1.000.000": 1_000_000, "200": 200,
	} {
		got, ok := ParseHuman(text)
		require.True(t, ok, text)
		assert.Equal(t, FromUnits(want), got, text)
	}
	for _, text := range []string{"", "com", "0", "1.2.3", "25/12", "99999999tr", "999999999999ty", "184467440737ty"} {
		_, ok := ParseHuman(text)
		assert.False(t, ok, text)
	}
}
