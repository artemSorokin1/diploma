package chunker

import (
	"context"
	"errors"
	"fmt"
	"math/bits"

	"diploma/internal/domain"
)

const rollingWindow = 64

type CDC struct {
	minSize int
	avgSize int
	maxSize int
	mask    uint64
}

func New(minSize, avgSize, maxSize int) (*CDC, error) {
	if minSize <= 0 || avgSize <= 0 || maxSize <= 0 {
		return nil, errors.New("chunk sizes must be > 0")
	}
	if !(minSize <= avgSize && avgSize <= maxSize) {
		return nil, errors.New("chunk sizes must satisfy min <= avg <= max")
	}
	return &CDC{
		minSize: minSize,
		avgSize: avgSize,
		maxSize: maxSize,
		mask:    boundaryMask(avgSize),
	}, nil
}

func (c *CDC) Chunk(ctx context.Context, payload []byte) ([]domain.Chunk, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	if len(payload) == 0 {
		return []domain.Chunk{}, nil
	}

	out := make([]domain.Chunk, 0, len(payload)/c.avgSize+1)
	start := 0
	var fp uint64

	for i := 0; i < len(payload); i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		fp = roll(fp, payload, i)
		chunkLen := i - start + 1
		if !c.shouldCut(fp, chunkLen) {
			continue
		}
		out = append(out, domain.Chunk{
			Index:  len(out),
			Offset: int64(start),
			Data:   payload[start : i+1],
		})
		start = i + 1
		fp = 0
	}

	if start < len(payload) {
		out = append(out, domain.Chunk{
			Index:  len(out),
			Offset: int64(start),
			Data:   payload[start:],
		})
	}

	return out, nil
}

func (c *CDC) shouldCut(fp uint64, chunkLen int) bool {
	if chunkLen >= c.maxSize {
		return true
	}
	if chunkLen < c.minSize {
		return false
	}
	return (fp & c.mask) == 0
}

func roll(prev uint64, payload []byte, idx int) uint64 {
	in := uint64(payload[idx])
	prev = bits.RotateLeft64(prev, 1) ^ (in + 0x9e3779b97f4a7c15)

	if idx >= rollingWindow {
		out := uint64(payload[idx-rollingWindow])
		prev ^= bits.RotateLeft64(out+0x517cc1b727220a95, rollingWindow%64)
	}
	return prev
}

func boundaryMask(avg int) uint64 {
	// Нормализуем avg к ближайшей степени двойки вниз, чтобы получить
	// стабильную вероятность границы около 1/avg.
	p2 := 1 << (bits.Len(uint(avg)) - 1)
	if p2 < 2 {
		p2 = 2
	}
	return uint64(p2 - 1)
}

func (c *CDC) String() string {
	return fmt.Sprintf("CDC(min=%d,avg=%d,max=%d)", c.minSize, c.avgSize, c.maxSize)
}
