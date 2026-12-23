package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const (
	// The whole message is one record of the size that every push service takes.
	recordSize = 4096
	saltLength = 16
	pointSize  = 65
	headerSize = saltLength + 4 + 1 + pointSize
	// lastRecord is the delimiter that ends the plaintext of the last record.
	lastRecord   = 2
	gcmTagSize   = 16
	maxPlaintext = recordSize - headerSize - 1 - gcmTagSize
)

var errMessageTooLong = errors.New("push message is too long")

// encrypt makes a message only that browser can read. Every message has a new key
// pair and salt, because the same pair twice would reuse a nonce.
func encrypt(p256dh, auth, plaintext []byte) ([]byte, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encryptWith(key, salt, p256dh, auth, plaintext)
}

// encryptWith is encrypt with a chosen key pair and salt.
func encryptWith(key *ecdh.PrivateKey, salt, p256dh, auth, plaintext []byte) ([]byte, error) {
	if len(plaintext) > maxPlaintext {
		return nil, errMessageTooLong
	}
	browser, err := ecdh.P256().NewPublicKey(p256dh)
	if err != nil {
		return nil, ErrInvalidKeys
	}
	shared, err := key.ECDH(browser)
	if err != nil {
		return nil, ErrInvalidKeys
	}
	public := key.PublicKey().Bytes()

	// RFC 8291, section 3.4: mix in the secret and both public keys.
	material, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(p256dh)+string(public), 32)
	if err != nil {
		return nil, err
	}
	// RFC 8188, sections 2.2 and 2.3: the key and the nonce of the only record.
	contentKey, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(contentKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	body := make([]byte, 0, headerSize+len(plaintext)+1+gcmTagSize)
	body = append(body, salt...)
	body = binary.BigEndian.AppendUint32(body, recordSize)
	body = append(body, pointSize)
	body = append(body, public...)
	record := append(append(make([]byte, 0, len(plaintext)+1), plaintext...), lastRecord)
	return aead.Seal(body, nonce, record, nil), nil
}
