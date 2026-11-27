package media

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const UploadDirectory = "/data/uploads"
const maxBytes = 5 * 1024 * 1024

var ErrInvalidImage = errors.New("photo must be JPEG, PNG or WebP, up to 5 MB")

type MediaStore interface {
	Store(io.Reader) (string, error)
	Remove(string) error
}

type LocalStore struct {
	Directory string
}

func (s LocalStore) Store(source io.Reader) (string, error) {
	header := make([]byte, 512)
	n, err := io.ReadFull(source, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	header = header[:n]
	var extension string
	switch http.DetectContentType(header) {
	case "image/jpeg":
		extension = ".jpg"
	case "image/png":
		extension = ".png"
	case "image/webp":
		extension = ".webp"
	default:
		return "", ErrInvalidImage
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	name := fmt.Sprintf("%x-%x-%x-%x-%x%s", id[:4], id[4:6], id[6:8], id[8:10], id[10:], extension)
	if err := os.MkdirAll(s.Directory, 0755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(s.Directory, ".upload-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	size, copyErr := io.Copy(file, io.LimitReader(io.MultiReader(bytes.NewReader(header), source), maxBytes+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", err
	}
	if size > maxBytes {
		return "", ErrInvalidImage
	}
	if err := os.Rename(file.Name(), filepath.Join(s.Directory, name)); err != nil {
		return "", err
	}
	return "/uploads/" + name, nil
}

func (s LocalStore) Remove(url string) error {
	return os.Remove(filepath.Join(s.Directory, filepath.Base(url)))
}
