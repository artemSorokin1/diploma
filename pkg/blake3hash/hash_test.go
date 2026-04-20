package blake3hash

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSum256HexDeterministic(t *testing.T) {
	t.Parallel()

	payload := []byte("sdsync-block-payload")
	h1 := Sum256Hex(payload)
	h2 := Sum256Hex(payload)

	require.Equal(t, h1, h2)
	require.Len(t, h1, 64)
}
