package merkle

import (
	"errors"
	"fmt"

	"diploma/pkg/blake3hash"
)

type Service struct{}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Root(blockHashes []string) (string, error) {
	if len(blockHashes) == 0 {
		return "", errors.New("empty block hash list")
	}

	level := make([]string, len(blockHashes))
	copy(level, blockHashes)

	for len(level) > 1 {
		next := make([]string, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			left := level[i]
			right := left
			if i+1 < len(level) {
				right = level[i+1]
			}
			parent := blake3hash.Sum256Hex([]byte(fmt.Sprintf("%s:%s", left, right)))
			next = append(next, parent)
		}
		level = next
	}

	return level[0], nil
}
