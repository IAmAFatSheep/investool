package eastmoney

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildEastMoneySecID(t *testing.T) {
	assert.Equal(t, "1.601117", BuildEastMoneySecID("601117.SH"))
	assert.Equal(t, "1.600309", BuildEastMoneySecID("600309"))
	assert.Equal(t, "0.300760", BuildEastMoneySecID("300760.SZ"))
	assert.Equal(t, "0.000400", BuildEastMoneySecID("000400"))
}

func TestParseKlineStrings(t *testing.T) {
	raw := []string{
		"2026-12-04,6.75,6.88,6.92,6.70,385000,264000000.0,3.26,1.93,0.13,0.63",
		"2026-12-05,6.89,7.05,7.10,6.85,682000,478000000.0,3.63,2.47,0.17,1.12",
		"bad-line",
	}
	klines := ParseKlineStrings(raw)
	require.Len(t, klines, 2)
	assert.Equal(t, "2026-12-04", klines[0].Date)
	assert.Equal(t, 6.88, klines[0].Close)
	assert.Equal(t, 385000.0, klines[0].Volume)
	assert.Equal(t, 0.63, klines[0].TurnoverRate)
	assert.Equal(t, 7.05, klines[1].Close)
	assert.Equal(t, 682000.0, klines[1].Volume)
	assert.Equal(t, 2.47, klines[1].PctChg)
}
