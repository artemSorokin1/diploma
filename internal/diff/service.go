package diff

import (
	"context"
	"fmt"

	"diploma/internal/domain"
)

type Service struct {
	blocks domain.BlockRepository
}

func NewService(blocks domain.BlockRepository) *Service {
	return &Service{blocks: blocks}
}

func (s *Service) MissingBlocks(ctx context.Context, refs []domain.FileBlockRef) ([]string, error) {
	missing := make([]string, 0)
	for _, ref := range refs {
		has, err := s.blocks.HasBlock(ctx, ref.BlockHash)
		if err != nil {
			return nil, fmt.Errorf("check block %s: %w", ref.BlockHash, err)
		}
		if !has {
			missing = append(missing, ref.BlockHash)
		}
	}
	return missing, nil
}

func (s *Service) MissingHashes(ctx context.Context, hashes []string) ([]string, error) {
	missing := make([]string, 0)
	for _, h := range hashes {
		has, err := s.blocks.HasBlock(ctx, h)
		if err != nil {
			return nil, fmt.Errorf("check block %s: %w", h, err)
		}
		if !has {
			missing = append(missing, h)
		}
	}
	return missing, nil
}
