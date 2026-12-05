package storage

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"

	"tugas4-ckks-store/crypto"
)

const (
	backupVersion = 1
	backupLibrary = "lattigo/v6.2.0"
	MaxBackupSize = 16 << 20
)

func EncodeBackup(saved Account) ([]byte, error) {
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	manifest, err := json.Marshal(BackupManifest{
		Version: backupVersion, Library: backupLibrary, UserID: saved.UserID, Profile: saved.Profile,
		InitialBalance: saved.InitialBalance,
	})
	if err != nil {
		return nil, err
	}
	entry, err := archive.Create("manifest.json")
	if err != nil {
		return nil, err
	}
	if _, err := entry.Write(manifest); err != nil {
		return nil, err
	}
	for name, value := range keyFiles(&saved.Keys) {
		raw, err := base64.StdEncoding.DecodeString(*value)
		if err != nil {
			return nil, err
		}
		entry, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(raw); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func keyFiles(keys *crypto.KeyBundle) map[string]*string {
	return map[string]*string{
		"params.bin": &keys.ParamsB64, "secret.key": &keys.SecretB64,
		"public.key": &keys.PublicB64, "relin.key": &keys.RelinB64,
	}
}

func DecodeBackup(data []byte) (BackupManifest, crypto.KeyBundle, error) {
	var manifest BackupManifest
	var keys crypto.KeyBundle
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return manifest, keys, err
	}
	files := keyFiles(&keys)
	seen := make(map[string]bool)
	remaining := int64(MaxBackupSize)
	if len(archive.File) != len(files)+1 {
		return manifest, keys, errors.New("unexpected number of backup files")
	}
	for _, entry := range archive.File {
		value, keyFile := files[entry.Name]
		if seen[entry.Name] || (!keyFile && entry.Name != "manifest.json") {
			return manifest, keys, errors.New("unexpected or duplicate backup file")
		}
		if entry.UncompressedSize64 > uint64(remaining) {
			return manifest, keys, errors.New("backup exceeds size limit")
		}
		reader, err := entry.Open()
		if err != nil {
			return manifest, keys, err
		}
		raw, err := io.ReadAll(io.LimitReader(reader, remaining+1))
		reader.Close()
		if err != nil {
			return manifest, keys, err
		}
		if len(raw) == 0 || int64(len(raw)) > remaining {
			return manifest, keys, errors.New("empty or oversized backup file")
		}
		remaining -= int64(len(raw))
		seen[entry.Name] = true
		if keyFile {
			*value = base64.StdEncoding.EncodeToString(raw)
		} else if err := json.Unmarshal(raw, &manifest); err != nil {
			return manifest, keys, err
		}
	}
	if manifest.Version != backupVersion || manifest.Library != backupLibrary || !ValidUserID(manifest.UserID) {
		return manifest, keys, errors.New("unsupported backup version or invalid account ID")
	}
	return manifest, keys, nil
}
