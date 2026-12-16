package crypto

import (
	"errors"
	"math/big"
	"slices"
	"strings"
)

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func EncodeBase58(data []byte) string {
	n, base, digit := new(big.Int).SetBytes(data), big.NewInt(58), new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, base, digit)
		out = append(out, base58Alphabet[digit.Int64()])
	}
	for _, b := range data {
		if b != 0 {
			break
		}
		out = append(out, base58Alphabet[0])
	}
	slices.Reverse(out)
	return string(out)
}

func DecodeBase58(text string) ([]byte, error) {
	n, base := new(big.Int), big.NewInt(58)
	zeros := len(text) - len(strings.TrimLeft(text, base58Alphabet[:1]))
	for _, c := range text {
		digit := strings.IndexRune(base58Alphabet, c)
		if digit < 0 {
			return nil, errors.New("not a base58 text")
		}
		n.Mul(n, base).Add(n, big.NewInt(int64(digit)))
	}
	return append(make([]byte, zeros), n.Bytes()...), nil
}
