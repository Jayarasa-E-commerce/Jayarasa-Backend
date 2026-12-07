package productphotos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	ResourcePath = "/product-photos/"
	URLPrefix    = "/api" + ResourcePath
	MaxBytes     = 5 << 20
	MaxDimension = 4096
)

var (
	ErrTooLarge   = errors.New("product photo exceeds the file size limit")
	ErrImage      = errors.New("product photo is not a valid JPEG or PNG")
	ErrDimensions = errors.New("product photo dimensions exceed the limit")
	digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	photoFormats  = map[string]struct{ extension, contentType string }{
		"jpeg": {".jpg", "image/jpeg"},
		"png":  {".png", "image/png"},
	}
)

type Store struct {
	directory string
}

type File struct {
	*os.File
	ContentType string
	ModifiedAt  time.Time
}

func NewStore(directory string) *Store {
	return &Store{directory: directory}
}

// ManagedURL filters legacy URLs while keeping their original values in PostgreSQL.
func ManagedURL(path *string) *string {
	if path == nil {
		return nil
	}
	if name, _ := parseURL(*path); name == "" {
		return nil
	}
	return path
}

func parseURL(path string) (name, contentType string) {
	name, ok := strings.CutPrefix(path, URLPrefix)
	extension := filepath.Ext(name)
	if ok && digestPattern.MatchString(strings.TrimSuffix(name, extension)) {
		for _, format := range photoFormats {
			if extension == format.extension {
				return name, format.contentType
			}
		}
	}
	return "", ""
}

func (s *Store) Save(input io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(input, MaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxBytes {
		return "", ErrTooLarge
	}
	config, formatName, err := image.DecodeConfig(bytes.NewReader(data))
	format, supported := photoFormats[formatName]
	if err != nil || !supported {
		return "", ErrImage
	}
	if config.Width < 1 || config.Height < 1 || config.Width > MaxDimension || config.Height > MaxDimension {
		return "", ErrDimensions
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", ErrImage
	}
	checksum := sha256.Sum256(data)
	name := hex.EncodeToString(checksum[:]) + format.extension
	if err := os.MkdirAll(s.directory, 0750); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.directory, ".upload-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return "", err
	}
	// Only publish the digest path once the entire validated file is on disk.
	if err := os.Rename(tmp.Name(), filepath.Join(s.directory, name)); err != nil {
		return "", err
	}
	return URLPrefix + name, nil
}

func (s *Store) Open(path string) (*File, error) {
	name, contentType := parseURL(path)
	if name == "" {
		return nil, fs.ErrNotExist
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	return &File{File: file, ContentType: contentType, ModifiedAt: info.ModTime()}, nil
}

func (s *Store) Has(path string) bool {
	file, err := s.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}
