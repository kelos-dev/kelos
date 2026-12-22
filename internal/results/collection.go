// Package results publishes and retrieves immutable collections of Task files.
package results

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
)

// Store creates objects without overwriting. An empty generation reads the live object.
type Store interface {
	Create(context.Context, string, io.ReadSeeker) (string, error)
	Open(context.Context, string, string) (io.ReadCloser, error)
}

type File struct {
	Name       string `json:"name"`
	Generation string `json:"generation"`
}

type Collection struct {
	Attempt string `json:"attempt"`
	Files   []File `json:"files"`
}

func ValidKey(key string) bool {
	parts := strings.Split(key, "/")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		if !validPath(part) {
			return false
		}
	}
	return true
}

func validPath(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\\x00\r\n")
}

func Load(ctx context.Context, s Store, key string) (Collection, error) {
	var collection Collection
	if !ValidKey(key) {
		return collection, fmt.Errorf("invalid results key %q", key)
	}

	r, err := s.Open(ctx, key+"/manifest.json", "")
	if err != nil {
		return collection, err
	}
	defer r.Close()
	if err := json.NewDecoder(r).Decode(&collection); err != nil {
		return collection, err
	}

	if _, err := uuid.Parse(collection.Attempt); err != nil || strings.Contains(collection.Attempt, "/") || collection.Files == nil {
		return collection, errors.New("invalid results manifest")
	}
	seen := make(map[string]bool, len(collection.Files))
	for _, f := range collection.Files {
		if !validPath(f.Name) || seen[f.Name] || f.Generation == "" {
			return collection, fmt.Errorf("invalid results manifest entry %q", f.Name)
		}
		seen[f.Name] = true
	}

	return collection, nil
}

func (c Collection) object(key, name string) string {
	return key + "/attempts/" + c.Attempt + "/" + name
}

// Publish commits the manifest last. A Job retry may find an earlier successful
// commit whose acknowledgement was lost. Uncommitted attempts are never read.
func Publish(ctx context.Context, s Store, key, dir string) error {
	if _, err := Load(ctx, s, key); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	collection := Collection{Attempt: uuid.NewString(), Files: []File{}}
	if err := collection.upload(ctx, s, key, dir); err != nil {
		return err
	}

	data, err := json.Marshal(collection)
	if err != nil {
		return err
	}
	_, err = s.Create(ctx, key+"/manifest.json", bytes.NewReader(data))
	if err != nil {
		if _, readErr := Load(ctx, s, key); readErr == nil {
			return nil
		}
	}
	return err
}

func (c *Collection) upload(ctx context.Context, s Store, key, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !validPath(name) || !d.Type().IsRegular() {
			return fmt.Errorf("unsafe results file %q", name)
		}

		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid results file %q", name)
		}

		generation, err := s.Create(ctx, c.object(key, name), f)
		if err != nil {
			return fmt.Errorf("upload %q: %w", name, err)
		}
		c.Files = append(c.Files, File{Name: name, Generation: generation})
		return nil
	})
}

func (c Collection) copy(ctx context.Context, s Store, key string, file File, w io.Writer) error {
	r, err := s.Open(ctx, c.object(key, file.Name), file.Generation)
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(w, r)
	return err
}

// Retrieve implements the worker CLI independently of the storage provider.
func Retrieve(ctx context.Context, s Store, args []string, out io.Writer) error {
	argc := map[string]int{"list": 2, "read": 3, "download": 3}
	if len(args) == 0 || len(args) != argc[args[0]] {
		return errors.New("usage: kelos-results list <key> | read <key> <filename> | download <key> <destination>")
	}

	key := args[1]
	c, err := Load(ctx, s, key)
	if err != nil {
		return fmt.Errorf("results %q: %w", key, err)
	}

	switch args[0] {
	case "list":
		for _, f := range c.Files {
			if _, err := fmt.Fprintln(out, f.Name); err != nil {
				return fmt.Errorf("results %q: list %q: %w", key, f.Name, err)
			}
		}
	case "read":
		for _, f := range c.Files {
			if f.Name == args[2] {
				if err := c.copy(ctx, s, key, f, out); err != nil {
					return fmt.Errorf("results %q: read %q: %w", key, f.Name, err)
				}
				return nil
			}
		}
		return fmt.Errorf("results %q: file %q not found", key, args[2])
	case "download":
		if err := c.download(ctx, s, key, args[2]); err != nil {
			return fmt.Errorf("results %q: %w", key, err)
		}
	}
	return nil
}

func (c Collection) download(ctx context.Context, s Store, key, dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, f := range c.Files {
		if err := root.MkdirAll(path.Dir(f.Name), 0700); err != nil {
			return fmt.Errorf("download %q: %w", f.Name, err)
		}

		dst, err := root.OpenFile(f.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("download %q: %w", f.Name, err)
		}
		if err := errors.Join(c.copy(ctx, s, key, f, dst), dst.Close()); err != nil {
			_ = root.Remove(f.Name)
			return fmt.Errorf("download %q: %w", f.Name, err)
		}
	}

	return nil
}
