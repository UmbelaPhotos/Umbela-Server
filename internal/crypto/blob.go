package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"uuid"
)

// The app has the same format in lib/core/crypto/vault_crypto.dart.
const padBlock = 1024

// EncryptBlob encrypts the data of a row, padded to a multiple of 1 KB. A row
// moved to another id does not open.
func EncryptBlob(data, KEK []byte, id string) ([]byte, error) {
	size := (4 + len(data) + padBlock - 1) / padBlock * padBlock
	padded := make([]byte, size)
	binary.BigEndian.PutUint32(padded, uint32(len(data)))
	copy(padded[4:], data)
	return SealGCM(padded, KEK, []byte(id))
}

func DecryptBlob(encrypted, KEK []byte, id string) ([]byte, error) {
	padded, err := OpenGCM(encrypted, KEK, []byte(id))
	if err != nil {
		return nil, err
	}
	if len(padded) < 4 || uint64(binary.BigEndian.Uint32(padded)) > uint64(len(padded)-4) {
		return nil, errors.New("corrupted data")
	}
	return padded[4 : 4+binary.BigEndian.Uint32(padded)], nil
}

// PhotoID is the same for the same original on every device, and tells the
// server nothing about it: a version 8 UUID made of an HMAC.
func PhotoID(KEK, originalSHA256 []byte) string {
	mac := hmac.New(sha256.New, KEK)
	mac.Write([]byte("photo"))
	mac.Write(originalSHA256)

	var id uuid.UUID
	copy(id[:], mac.Sum(nil))
	id[6] = id[6]&0x0f | 0x80
	id[8] = id[8]&0x3f | 0x80
	return id.String()
}
