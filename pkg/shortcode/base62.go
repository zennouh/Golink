package shortcode

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
)

const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

var alphabetSize = big.NewInt(int64(len(alphabet)))

type Base62Generator struct {
	length int
}

func NewBase62Generator(length int) (*Base62Generator, error) {
	if length <= 0 {
		return nil, errors.New("short code length must be positive")
	}
	return &Base62Generator{length: length}, nil
}

// Generate returns a cryptographically random Base62 string.
func (g *Base62Generator) Generate() (string, error) {
	buf := make([]byte, g.length)
	for i := range buf {
		n, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			return "", fmt.Errorf("generate random base62 character: %w", err)
		}
		buf[i] = alphabet[n.Int64()]
	}

	return string(buf), nil
}
