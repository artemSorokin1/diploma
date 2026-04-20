package blake3hash

import (
	"encoding/hex"

	"github.com/zeebo/blake3"
)

func Sum256Hex(data []byte) string {
	sum := blake3.Sum256(data)
	return hex.EncodeToString(sum[:])
}
