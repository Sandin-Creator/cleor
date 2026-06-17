package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strconv"
)

// Meta records cache validity for a derived artifact.
type Meta struct {
	SourcePath string `json:"source_path"`
	SourceSize int64  `json:"source_size"`
	SourceMod  int64  `json:"source_mod_unix"`
	SourceHash string `json:"source_hash,omitempty"`
}

// SourceMeta returns size and mtime for a file.
func SourceMeta(path string) (Meta, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Meta{}, err
	}
	return Meta{
		SourcePath: path,
		SourceSize: st.Size(),
		SourceMod:  st.ModTime().Unix(),
	}, nil
}

// SourceFingerprint hashes up to 4 MiB plus size/mtime for a stable cache key.
func SourceFingerprint(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(path))
	_, _ = h.Write([]byte{0})
	buf := make([]byte, 4096)
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var read int64
	for read < 4<<20 {
		n, rerr := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			read += int64(n)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.FormatInt(st.Size(), 10)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.FormatInt(st.ModTime().Unix(), 10)))
	return hex.EncodeToString(h.Sum(nil)), nil
}

// WriteMeta persists cache metadata.
func WriteMeta(path string, m Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ReadMeta loads cache metadata.
func ReadMeta(path string) (Meta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, err
	}
	return m, nil
}

// IsValid reports whether meta still matches the source file.
func IsValid(meta Meta, sourcePath string) bool {
	st, err := os.Stat(sourcePath)
	if err != nil {
		return false
	}
	if meta.SourceSize != st.Size() || meta.SourceMod != st.ModTime().Unix() {
		return false
	}
	if meta.SourceHash != "" {
		fp, err := SourceFingerprint(sourcePath)
		if err != nil || fp != meta.SourceHash {
			return false
		}
	}
	return true
}

// RefreshMeta builds meta with fingerprint for writing after a cache miss.
func RefreshMeta(sourcePath string) (Meta, error) {
	m, err := SourceMeta(sourcePath)
	if err != nil {
		return Meta{}, err
	}
	m.SourceHash, err = SourceFingerprint(sourcePath)
	if err != nil {
		return Meta{}, err
	}
	return m, nil
}
