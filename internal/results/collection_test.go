package results

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type memoryStore map[string][]byte

func (s memoryStore) Create(_ context.Context, name string, r io.ReadSeeker) (string, error) {
	if _, exists := s[name]; exists {
		return "", fs.ErrExist
	}
	if strings.HasSuffix(name, "/fail") {
		return "", errors.New("upload failed")
	}
	data, err := io.ReadAll(r)
	s[name] = data
	return "1", err
}

func (s memoryStore) Open(_ context.Context, name, generation string) (io.ReadCloser, error) {
	data, ok := s[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if !strings.HasSuffix(name, "/manifest.json") && generation != "1" {
		return nil, errors.New("wrong generation")
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func TestResultsCollection(t *testing.T) {
	ctx := t.Context()
	store := memoryStore{}
	const key = "pipeline/task"
	dir := t.TempDir()
	content := []byte{0xff, 0, 1}
	require.NoError(t, os.Mkdir(filepath.Join(dir, "data"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "data", "binary"), content, 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fail"), nil, 0600))
	require.ErrorContains(t, Publish(ctx, store, key, dir), "upload failed")
	require.Len(t, store, 1)
	require.ErrorIs(t, Retrieve(ctx, store, []string{"list", key}, io.Discard), fs.ErrNotExist)
	require.NoError(t, os.Rename(filepath.Join(dir, "fail"), filepath.Join(dir, "zero")))
	require.NoError(t, Publish(ctx, store, key, dir))
	require.NoError(t, Publish(ctx, store, key, t.TempDir()))
	require.Len(t, store, 4)
	var buf bytes.Buffer
	require.NoError(t, Retrieve(ctx, store, []string{"list", key}, &buf))
	require.Equal(t, "data/binary\nzero\n", buf.String())
	buf.Reset()
	require.NoError(t, Retrieve(ctx, store, []string{"read", key, "data/binary"}, &buf))
	require.Equal(t, content, buf.Bytes())
	dest := t.TempDir()
	require.NoError(t, Retrieve(ctx, store, []string{"download", key, dest}, io.Discard))
	data, err := os.ReadFile(filepath.Join(dest, "data", "binary"))
	require.NoError(t, err)
	require.Equal(t, content, data)
	err = Retrieve(ctx, store, []string{"download", key, dest}, io.Discard)
	require.ErrorIs(t, err, fs.ErrExist)
	require.ErrorContains(t, err, `results "pipeline/task": download "data/binary":`)
	require.NoError(t, Publish(ctx, store, "empty", t.TempDir()))
	empty, err := Load(ctx, store, "empty")
	require.NoError(t, err)
	require.Empty(t, empty.Files)
}

func TestResultsCommandErrorsNameResource(t *testing.T) {
	store := memoryStore{
		"pipeline/task/manifest.json": []byte(`{"attempt":"11111111-1111-1111-1111-111111111111","files":[{"name":"report","generation":"1"}]}`),
	}
	ctx := t.Context()
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	err := Retrieve(ctx, store, []string{"list", "pipeline/task"}, writer)
	require.ErrorIs(t, err, io.ErrClosedPipe)
	require.ErrorContains(t, err, `results "pipeline/task": list "report":`)

	err = Retrieve(ctx, store, []string{"read", "pipeline/task", "report"}, io.Discard)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.ErrorContains(t, err, `results "pipeline/task": read "report":`)

	err = Retrieve(ctx, store, []string{"download", "pipeline/task", t.TempDir()}, io.Discard)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.ErrorContains(t, err, `results "pipeline/task": download "report":`)
}

func TestResultsCommandUsage(t *testing.T) {
	for _, args := range [][]string{
		nil, {"list"}, {"list", "key", "extra"}, {"read", "key"}, {"download", "key"}, {"unknown", "key"},
	} {
		require.ErrorContains(t, Retrieve(t.Context(), nil, args, io.Discard), "usage: kelos-results")
	}
}

func TestResultsUnsafeFiles(t *testing.T) {
	store := memoryStore{}
	dir := t.TempDir()
	require.NoError(t, os.Symlink("../outside", filepath.Join(dir, "link")))
	require.ErrorContains(t, Publish(t.Context(), store, "key", dir), "unsafe")
	for _, name := range []string{"/absolute", "../escape", "a/../b", "a\\b", "."} {
		require.False(t, validPath(name))
	}
	require.False(t, ValidKey("a/b/c"))
	store["key/manifest.json"] = []byte(`{"attempt":"11111111-1111-1111-1111-111111111111","files":[{"name":"../outside","generation":"1"}]}`)
	require.ErrorContains(t, Retrieve(t.Context(), store, []string{"download", "key", dir}, io.Discard), "invalid results manifest entry")
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResultsGCSRotation(t *testing.T) {
	token := "first"
	g := &GCS{key: "task", credentials: func() (Credentials, error) {
		return Credentials{Key: "task", Bucket: "example", Tokens: []Token{
			{AccessToken: "expired", Prefixes: []string{"task"}, Expiry: time.Now().Add(-time.Hour)},
			{AccessToken: token, Prefixes: []string{"task"}, Expiry: time.Now().Add(time.Hour)},
		}}, nil
	}}
	g.client = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
		require.Equal(t, "storage.googleapis.com", r.URL.Host)
		if r.Method == "POST" {
			require.Equal(t, "0", r.URL.Query().Get("ifGenerationMatch"))
			require.Equal(t, "task/file", r.URL.Query().Get("name"))
		} else {
			require.Equal(t, "/storage/v1/b/example/o/task%2Ffile", r.URL.EscapedPath())
			require.Equal(t, "5", r.URL.Query().Get("generation"))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"generation":"5"}`))}, nil
	})}
	generation, err := g.Create(t.Context(), "task/file", strings.NewReader("test"))
	require.NoError(t, err)
	require.Equal(t, "5", generation)
	token = "second"
	body, err := g.Open(t.Context(), "task/file", generation)
	require.NoError(t, err)
	body.Close()
	_, err = g.Open(t.Context(), "task-other/file", "")
	require.ErrorContains(t, err, "no valid credentials")
}
