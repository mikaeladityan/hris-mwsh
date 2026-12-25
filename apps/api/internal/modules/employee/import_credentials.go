package employee

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// The credential file of an import (BR55). An import before account links made one file for each batch and stored it
// sealed in employee_import_credentials. The publish makes no file any more (AA-BR16): the code here only opens an
// old file, for the one-time download, until the table is empty (A9 step 1). encryptCredentials stays for the tests
// that store an old file.

// encryptCredentials seals the file with AES-256-GCM. The output is the 12-byte nonce, then the ciphertext and
// the tag. The batch id is the additional data, so a file cannot move to another batch (BR55).
func encryptCredentials(key []byte, batchID string, plain []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("employee import: nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, plain, []byte(batchID)), nil
}

// decryptCredentials opens a file that encryptCredentials sealed. A changed byte, a wrong key, or another batch
// id gives an error and no data.
func decryptCredentials(key []byte, batchID string, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("employee import: the credential file is too short")
	}
	nonce, body := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, []byte(batchID))
	if err != nil {
		return nil, errors.New("employee import: the credential file does not open")
	}
	return plain, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("employee import: the credential key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("employee import: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}
