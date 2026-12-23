package employee

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
)

// errCredentialKeyMissing means that IMPORT_CREDENTIAL_KEY is not set (BR55). A batch that creates accounts is
// not published without it. It is a configuration error, so the publish returns it as a system error: River
// retries, and the operator sets the key.
var errCredentialKeyMissing = errors.New("employee import: IMPORT_CREDENTIAL_KEY is not set")

// importPasswords holds the passwords of one publish attempt: the plain values (memory only, BR53 item 4), their
// hashes, one shared hash of random bytes for the resign rows, and the new employee ids in row order.
type importPasswords struct {
	plain      []string
	hashes     []string
	resignHash string
	used       int
	// employeeIDs holds the employees of the rows that took a plain password, in the same order as plain.
	employeeIDs []string
}

// prepareImportPasswords reads how many accounts can log in and makes their passwords and hashes. It runs before
// the publish transaction and holds no lock. A batch that creates accounts needs the key of the credential file
// (BR55): without it the attempt stops with a system error and nothing is hashed.
func (s *Service) prepareImportPasswords(ctx context.Context, batchID string) (*importPasswords, error) {
	count, err := store.New(s.pool).CountImportAccountRows(ctx, batchID)
	if err != nil {
		return nil, fmt.Errorf("employee import: count the account rows: %w", err)
	}
	pw := &importPasswords{}
	if count.LoginRows > 0 {
		if len(s.credentialKey) == 0 {
			return nil, errCredentialKeyMissing
		}
		pw.plain = make([]string, count.LoginRows)
		for i := range pw.plain {
			if pw.plain[i], err = generateImportPassword(); err != nil {
				return nil, err
			}
		}
		hash := hashImportPasswords
		if s.hashPasswords != nil {
			hash = s.hashPasswords
		}
		if pw.hashes, err = hash(ctx, pw.plain); err != nil {
			return nil, fmt.Errorf("employee import: hash the passwords: %w", err)
		}
	}
	if count.ResignRows > 0 {
		if pw.resignHash, err = unusableHash(ctx); err != nil {
			return nil, err
		}
	}
	return pw, nil
}

// next returns the hash for the next row: the shared unusable hash for a resign row, else the next password hash.
func (pw *importPasswords) next(resigned bool) (string, error) {
	if resigned {
		if pw.resignHash == "" {
			return "", errors.New("employee import: a resign row has no hash")
		}
		return pw.resignHash, nil
	}
	if pw.used >= len(pw.hashes) {
		return "", errors.New("employee import: the rows changed after the password count")
	}
	pw.used++
	return pw.hashes[pw.used-1], nil
}

// wipe drops the plain values from memory (BR53 item 4). Go gives no guarantee about copies, so this is a best effort.
func (pw *importPasswords) wipe() {
	for i := range pw.plain {
		pw.plain[i] = ""
	}
}

// storeCredentials writes the encrypted credential file of the batch, in the publish transaction (BR55). A batch
// with no account that can log in has no file.
func (s *Service) storeCredentials(ctx context.Context, q *store.Queries, batchID string, pw *importPasswords) error {
	if len(pw.plain) == 0 {
		return nil
	}
	if pw.used != len(pw.plain) || len(pw.employeeIDs) != len(pw.plain) {
		return errors.New("employee import: the credential list does not match the created accounts")
	}
	info, err := q.ListCredentialEntryInfo(ctx, pw.employeeIDs)
	if err != nil {
		return fmt.Errorf("employee import: read the credential entries: %w", err)
	}
	byID := make(map[string]store.ListCredentialEntryInfoRow, len(info))
	for _, row := range info {
		byID[row.ID] = row
	}
	entries := make([]credentialEntry, len(pw.plain))
	for i, id := range pw.employeeIDs {
		row, ok := byID[id]
		if !ok {
			return errors.New("employee import: a new employee is missing from the credential read")
		}
		entries[i] = credentialEntry{number: row.EmployeeNumber, fullName: row.FullName, username: row.Username, password: pw.plain[i], activeFrom: row.ActiveFrom}
	}
	file, err := credentialCSV(entries)
	if err != nil {
		return fmt.Errorf("employee import: write the credential file: %w", err)
	}
	sealed, err := encryptCredentials(s.credentialKey, batchID, file)
	clear(file)
	if err != nil {
		return err
	}
	if err := q.InsertImportCredentials(ctx, store.InsertImportCredentialsParams{
		BatchID: batchID, Ciphertext: sealed, AccountCount: int32(len(entries)), //nolint:gosec // one entry per row; max_rows is at most 2000
	}); err != nil {
		return fmt.Errorf("employee import: store the credential file: %w", err)
	}
	return nil
}

// credentialColumns is the header of the credential file (BR55).
var credentialColumns = []string{"employee_number", "full_name", "username", "initial_password", "active_from"}

// credentialEntry is one line of the credential file.
type credentialEntry struct {
	number, fullName, username, password, activeFrom string
}

// credentialCSV writes the credential file. A password never starts with a formula character (BR53), and the preview
// rejects a number, a name, or a cell that starts with one, also after the edge spaces (BR41), so the file escapes
// nothing besides what the CSV format needs.
func credentialCSV(entries []credentialEntry) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(credentialColumns); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if err := w.Write([]string{e.number, e.fullName, e.username, e.password, e.activeFrom}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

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
