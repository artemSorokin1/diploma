package integrity

import (
	"context"
	"fmt"

	"diploma/internal/domain"
	"diploma/pkg/blake3hash"
)

type Checker struct {
	cas    domain.CASStore
	merkle domain.MerkleService
}

func NewChecker(cas domain.CASStore, merkle domain.MerkleService) *Checker {
	return &Checker{
		cas:    cas,
		merkle: merkle,
	}
}

func (c *Checker) VerifyBlocks(ctx context.Context, refs []domain.FileBlockRef) error {
	for _, ref := range refs {
		data, err := c.cas.Get(ctx, ref.BlockHash)
		if err != nil {
			return fmt.Errorf("get block %s: %w", ref.BlockHash, err)
		}
		if got := blake3hash.Sum256Hex(data); got != ref.BlockHash {
			return fmt.Errorf("%w: block %s hash mismatch", domain.ErrIntegrityFailed, ref.BlockHash)
		}
	}
	return nil
}

func (c *Checker) VerifyMerkleRoot(blockHashes []string, expectedRoot string) error {
	root, err := c.merkle.Root(blockHashes)
	if err != nil {
		return err
	}
	if root != expectedRoot {
		return fmt.Errorf("%w: merkle root mismatch", domain.ErrIntegrityFailed)
	}
	return nil
}
