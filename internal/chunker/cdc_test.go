package chunker

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCDCChunkDeterministic(t *testing.T) {
	t.Parallel()

	c, err := New(64, 128, 256)
	require.NoError(t, err)

	payload := []byte(strings.Repeat("abcdefgh12345678", 128))

	chunks1, err := c.Chunk(context.Background(), payload)
	require.NoError(t, err)
	chunks2, err := c.Chunk(context.Background(), payload)
	require.NoError(t, err)

	require.Equal(t, len(chunks1), len(chunks2))
	for i := range chunks1 {
		require.Equal(t, chunks1[i].Offset, chunks2[i].Offset)
		require.Equal(t, chunks1[i].Data, chunks2[i].Data)
	}
}

func TestCDCChunkSizeConstraints(t *testing.T) {
	t.Parallel()

	c, err := New(64, 128, 256)
	require.NoError(t, err)

	payload := []byte(strings.Repeat("xyzXYZ0123456789", 100))
	chunks, err := c.Chunk(context.Background(), payload)
	require.NoError(t, err)
	require.NotEmpty(t, chunks)

	var rebuilt []byte
	for i, ch := range chunks {
		rebuilt = append(rebuilt, ch.Data...)
		size := len(ch.Data)
		require.LessOrEqual(t, size, 256)
		if i != len(chunks)-1 {
			require.GreaterOrEqual(t, size, 64)
		}
	}
	require.Equal(t, payload, rebuilt)
}
