package source

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestFloatFromQuantity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value string
		want  float64
	}{
		{value: "0", want: 0},
		{value: "-1.5", want: -1.5},
		// These are the float64 values nearest to the notation, as Mackerel
		// parses them, and not the result of a multiplication.
		{value: "0.1", want: 0.1},
		{value: "0.3", want: 0.3},
		{value: "0.000000007", want: 0.000000007},
		{value: "90.123456789", want: 90.123456789},
		{value: "500m", want: 0.5},
		{value: "200G", want: 200000000000},
		{value: "1Gi", want: 1073741824},
		{value: "1e20", want: 1e20},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()

			quantity := resource.MustParse(tt.value)
			got, err := floatFromQuantity(&quantity)

			require.NoError(t, err)
			assert.Equal(t, new(tt.want), got)
			assert.Equal(t, resource.MustParse(tt.value), quantity, "the resource must not be modified")
		})
	}
}

func TestFloatFromQuantity_Unset(t *testing.T) {
	t.Parallel()

	got, err := floatFromQuantity(nil)

	require.NoError(t, err)
	assert.Nil(t, got)
}
