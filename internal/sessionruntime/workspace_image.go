package sessionruntime

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// OpenWorkspaceImage opens a PNG or JPEG inside the Session working directory.
func OpenWorkspaceImage(workingDir, path string) (Attachment, *os.File, error) {
	name := path
	if filepath.IsAbs(path) {
		var err error
		name, err = filepath.Rel(workingDir, path)
		if err != nil {
			return Attachment{}, nil, err
		}
	}
	if !filepath.IsLocal(name) {
		return Attachment{}, nil, ErrAttachmentNotFound
	}
	var mediaType string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		mediaType = "image/png"
	case ".jpg", ".jpeg":
		mediaType = "image/jpeg"
	default:
		return Attachment{}, nil, ErrAttachmentNotFound
	}

	root, err := os.OpenRoot(workingDir)
	if err != nil {
		return Attachment{}, nil, fmt.Errorf("opening Session workspace: %w", err)
	}
	defer root.Close()
	file, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return Attachment{}, nil, ErrAttachmentNotFound
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return Attachment{}, nil, ErrAttachmentNotFound
	}
	if info.Size() > MaxAttachmentBytes {
		file.Close()
		return Attachment{}, nil, ErrAttachmentTooLarge
	}
	var header [512]byte
	n, err := file.ReadAt(header[:], 0)
	if (err != nil && err != io.EOF) || http.DetectContentType(header[:n]) != mediaType {
		file.Close()
		return Attachment{}, nil, ErrAttachmentNotFound
	}
	return Attachment{ID: path, Name: filepath.Base(name), MediaType: mediaType, SizeBytes: info.Size()}, file, nil
}
