package sessionruntime

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenWorkspaceImage(t *testing.T) {
	root := t.TempDir()
	var pngData, jpegData bytes.Buffer
	pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := png.Encode(&pngData, pixel); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, pixel, nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path      string
		mediaType string
		data      []byte
	}{
		{"plot.png", "image/png", pngData.Bytes()},
		{filepath.Join(root, "plot 1.JPG"), "image/jpeg", jpegData.Bytes()},
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.Base(tc.path)), tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		meta, file, err := OpenWorkspaceImage(root, tc.path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(data, tc.data) || meta.ID != tc.path || meta.Name != filepath.Base(tc.path) || meta.MediaType != tc.mediaType || meta.SizeBytes != int64(len(data)) {
			t.Fatalf("image %q: metadata = %+v, data matches = %t, err = %v", tc.path, meta, bytes.Equal(data, tc.data), err)
		}
	}

	outside := filepath.Join(t.TempDir(), "other.png")
	if err := os.WriteFile(outside, pngData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "text.png"), []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	relativeOutside, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, relativeOutside, "link.png", "text.png", "plot.svg", "missing.jpg"} {
		if _, _, err := OpenWorkspaceImage(root, path); !errors.Is(err, ErrAttachmentNotFound) {
			t.Errorf("opening %q: got %v, want attachment not found", path, err)
		}
	}
}
