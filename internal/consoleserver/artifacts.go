package consoleserver

import (
	"archive/tar"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/validation"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionartifact"
)

// ArtifactConfig enables a single writer on a private Console volume.
type ArtifactConfig struct {
	Namespace string
	Directory string
	Logger    *slog.Logger
}

type artifactStore struct {
	ArtifactConfig
	mu       sync.Mutex
	catalogs map[types.UID]artifactCatalog
	// Viewer lookups need not wait for unrelated Kubernetes writes.
	owners sync.Map // private ID to artifactOwner
	shares sync.Map // shared ID to artifactOwner
}

type artifactOwner struct {
	Namespace string
	Name      string
	UID       types.UID
}

type artifactRecord struct {
	artifactOwner
	Version string
	Grant   string
	Pages   map[string]artifactPage
}

type artifactPage struct {
	ID       string
	Revision string `json:",omitempty"`
	ShareID  string `json:",omitempty"`
	HTML     []byte `json:"-"`
}

type artifactLink struct {
	Name     string `json:"name"`
	ID       string `json:"id"`
	Revision string `json:"revision,omitempty"`
	ShareID  string `json:"shareID,omitempty"`
}

type artifactCatalog struct {
	grant     string
	Artifacts []artifactLink `json:"artifacts"`
}

func (record artifactRecord) nameForID(id string) string {
	for name, page := range record.Pages {
		if page.ID == id {
			return name
		}
	}
	return ""
}

// Only link metadata is indexed and returned to Console. The private record
// remains authoritative for the grant, owner and bytes served by the viewer.
func (store *artifactStore) index(record artifactRecord) {
	catalog := artifactCatalog{grant: record.Grant, Artifacts: make([]artifactLink, 0, len(record.Pages))}
	for _, old := range store.catalogs[record.UID].Artifacts {
		if old.ShareID != "" && record.Pages[old.Name].ShareID != old.ShareID {
			store.shares.CompareAndDelete(old.ShareID, record.artifactOwner)
		}
		if record.Pages[old.Name].ID != old.ID {
			store.owners.CompareAndDelete(old.ID, record.artifactOwner)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(record.Pages)) {
		page := record.Pages[name]
		store.owners.Store(page.ID, record.artifactOwner)
		if page.ShareID != "" {
			store.shares.Store(page.ShareID, record.artifactOwner)
		}
		catalog.Artifacts = append(catalog.Artifacts, artifactLink{Name: name, ID: page.ID, Revision: page.Revision, ShareID: page.ShareID})
	}
	store.catalogs[record.UID] = catalog
}

func (store *artifactStore) hasID(id string) bool {
	_, private := store.owners.Load(id)
	_, shared := store.shares.Load(id)
	return private || shared
}

func newArtifactStore(config ArtifactConfig) (*artifactStore, error) {
	if config.Logger == nil {
		return nil, errors.New("artifacts require a logger")
	}
	if len(validation.ValidateNamespaceName(config.Namespace, false)) != 0 || !filepath.IsAbs(config.Directory) {
		return nil, errors.New("artifacts require a namespace and absolute storage directory")
	}
	probe, err := os.CreateTemp(config.Directory, ".write-")
	if err != nil {
		return nil, fmt.Errorf("opening artifact storage: %w", err)
	}
	probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return nil, err
	}
	store := &artifactStore{ArtifactConfig: config, catalogs: make(map[types.UID]artifactCatalog)}
	// The UID record is the only durable state. Rebuild the lookup without
	// relying on Session metadata, which the publishing agent can change.
	entries, err := os.ReadDir(config.Directory)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		uid := artifactFileUID(entry.Name())
		if uid == "" {
			continue
		}
		record, err := store.load(uid, "")
		if err != nil {
			config.Logger.Error("Reading artifact record failed", "file", entry.Name(), "error", err)
			continue
		}
		if record.Namespace == store.Namespace {
			for _, page := range record.Pages {
				if store.hasID(page.ID) || store.hasID(page.ShareID) {
					return nil, errors.New("duplicate artifact ID in private storage")
				}
			}
			store.index(record)
		}
	}
	return store, nil
}

func artifactFileUID(name string) types.UID {
	uid, ok := strings.CutPrefix(name, "session-")
	if !ok || !strings.HasSuffix(uid, ".tar") {
		return ""
	}
	return types.UID(strings.TrimSuffix(uid, ".tar"))
}

// Viewer-supplied IDs are never used as filenames.
func (store *artifactStore) path(uid types.UID) string {
	return filepath.Join(store.Directory, "session-"+string(uid)+".tar")
}

const allArtifactPages = "*"

// Keep the manifest and pages in one atomic file. The tar reader seeks past
// sibling pages on disk. Only a replacement needs all the bodies in memory.
func (store *artifactStore) load(uid types.UID, pageID string) (artifactRecord, error) {
	var record artifactRecord
	file, err := os.Open(store.path(uid))
	if errors.Is(err, os.ErrNotExist) {
		return record, nil
	}
	if err != nil {
		return record, err
	}
	defer file.Close()
	r := tar.NewReader(file)
	header, err := r.Next()
	if err != nil || header.Name != "manifest.json" || json.NewDecoder(r).Decode(&record) != nil ||
		record.UID != uid || !sessionartifact.ValidID(record.Version) || !sessionartifact.ValidID(record.Grant) || record.Pages == nil || len(record.Pages) > sessionartifact.MaxArtifacts {
		return artifactRecord{}, errors.New("invalid artifact record")
	}
	seen := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(record.Pages)) {
		page := record.Pages[name]
		header, err := r.Next()
		if err != nil || !sessionartifact.ValidName(name) || !sessionartifact.ValidID(page.ID) || seen[page.ID] ||
			header.Name != page.ID || header.Size <= 0 || header.Size > sessionartifact.MaxBytes {
			return artifactRecord{}, errors.New("invalid artifact record")
		}
		seen[page.ID] = true
		// Pages without a revision use the record version until their first change.
		if page.Revision == "" {
			page.Revision = record.Version
		}
		if !sessionartifact.ValidID(page.Revision) {
			return artifactRecord{}, errors.New("invalid artifact revision")
		}
		if page.ShareID != "" {
			if !sessionartifact.ValidID(page.ShareID) || seen[page.ShareID] {
				return artifactRecord{}, errors.New("invalid shared artifact ID")
			}
			seen[page.ShareID] = true
		}
		if pageID == allArtifactPages || pageID == page.ID || pageID != "" && pageID == page.ShareID {
			page.HTML = make([]byte, header.Size)
			if _, err := io.ReadFull(r, page.HTML); err != nil {
				return artifactRecord{}, err
			}
		}
		record.Pages[name] = page
	}
	return record, nil
}

func (store *artifactStore) read(session *kelos.Session, pageID string) (artifactRecord, error) {
	record, err := store.load(session.UID, pageID)
	if record.Version != "" && (record.Namespace != session.Namespace || record.Name != session.Name) {
		return artifactRecord{}, errors.New("artifact owner mismatch")
	}
	return record, err
}

func (record artifactRecord) write(w io.Writer) error {
	archive := tar.NewWriter(w)
	add := func(name string, data []byte) error {
		if err := archive.WriteHeader(&tar.Header{Name: name, Size: int64(len(data)), Mode: 0600}); err != nil {
			return err
		}
		_, err := archive.Write(data)
		return err
	}
	manifest, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := add("manifest.json", manifest); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(record.Pages)) {
		page := record.Pages[name]
		if err := add(page.ID, page.HTML); err != nil {
			return err
		}
	}
	return archive.Close()
}

func (store *artifactStore) save(record artifactRecord) error {
	temp, err := os.CreateTemp(store.Directory, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = record.write(temp)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(temp.Name(), store.path(record.UID)); err != nil {
		return err
	}
	store.index(record)
	return nil
}

func (store *artifactStore) remove(owner artifactOwner) error {
	if err := os.Remove(store.path(owner.UID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, page := range store.catalogs[owner.UID].Artifacts {
		store.owners.CompareAndDelete(page.ID, owner)
		store.shares.CompareAndDelete(page.ShareID, owner)
	}
	delete(store.catalogs, owner.UID)
	return nil
}

func (s *Server) artifactSession(w http.ResponseWriter, r *http.Request, owner artifactOwner) *kelos.Session {
	namespace, name := owner.Namespace, owner.Name
	if s.artifacts == nil || namespace != s.artifacts.Namespace || len(validation.NameIsDNSSubdomain(name, false)) != 0 {
		http.NotFound(w, r)
		return nil
	}
	if !s.requireAccess(w, r, access("get", "sessions", namespace, name), access("create", "sessions/connect", namespace, name)) {
		return nil
	}
	var session kelos.Session
	if err := s.client.Get(r.Context(), client.ObjectKey{Namespace: namespace, Name: name}, &session); err != nil {
		writeKubernetesError(w, "getting artifact Session", err)
		return nil
	}
	if session.DeletionTimestamp != nil || session.UID == "" || session.UID != owner.UID {
		http.NotFound(w, r)
		return nil
	}
	return &session
}

func (s *Server) artifactSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	owner := artifactOwner{Namespace: r.PathValue("namespace"), Name: r.PathValue("name"), UID: types.UID(r.PathValue("uid"))}
	session := s.artifactSession(w, r, owner)
	if session == nil {
		return
	}
	manage := access("patch", "sessions", session.Namespace, session.Name)
	canManage := true
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		var err error
		canManage, err = s.allowed(r, manage)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "authorization service unavailable")
			return
		}
	} else if !s.requireAccess(w, r, manage) {
		return
	}
	store := s.artifacts
	store.mu.Lock()
	defer store.mu.Unlock()
	if r.PathValue("id") != "" {
		record, err := store.read(session, allArtifactPages)
		if err != nil {
			s.artifactStorageError(w, r, session, err)
			return
		}
		name := record.nameForID(r.PathValue("id"))
		if name == "" {
			writeError(w, http.StatusNotFound, "artifact no longer exists")
			return
		}
		if strings.HasSuffix(r.Pattern, "/share") {
			page := record.Pages[name]
			// Bind both actions to the page and sharing state shown in this dialog.
			if r.Header.Get("If-Match") != `"`+page.Revision+`"` {
				writeError(w, http.StatusPreconditionFailed, "Page or sharing settings changed. Refresh and review the page again.")
				return
			}
			if r.Method == http.MethodPut && page.ShareID == "" {
				page.ShareID = rand.Text()
				if store.hasID(page.ShareID) {
					writeError(w, http.StatusInternalServerError, "could not create share link")
					return
				}
			} else if r.Method == http.MethodDelete {
				page.ShareID = ""
			}
			page.Revision = rand.Text()
			record.Pages[name] = page
			if err := store.save(record); err != nil {
				s.artifactStorageError(w, r, session, err)
				return
			}
		} else if !s.removeArtifact(w, r, session, record, name) {
			return
		}
	}
	links := slices.Clone(store.catalogs[session.UID].Artifacts)
	if links == nil {
		links = []artifactLink{}
	}
	if !canManage {
		for i := range links {
			links[i].ShareID = ""
			links[i].Revision = ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"canManage": canManage, "artifacts": links, "limit": sessionartifact.MaxArtifacts})
}

func (s *Server) removeArtifact(w http.ResponseWriter, r *http.Request, session *kelos.Session, record artifactRecord, name string) bool {
	delete(record.Pages, name)
	// Retire every queued request from before this removal, including
	// a retry of the original create after the name has been reused.
	previousGrant := record.Grant
	record.Grant = rand.Text()
	if err := s.setArtifactGrant(r.Context(), session, record.Grant); err != nil {
		writeKubernetesError(w, "removing artifact", err)
		return false
	}
	if err := s.artifacts.save(record); err != nil {
		// The previous record is still authoritative if replacing it
		// failed. Keep its remaining pages writable.
		restoreErr := s.setArtifactGrant(r.Context(), session, previousGrant)
		s.artifactStorageError(w, r, session, errors.Join(err, restoreErr))
		return false
	}
	return true
}

func (s *Server) setArtifactGrant(ctx context.Context, session *kelos.Session, grant string) error {
	// Finish an authorized change even if the browser closes. RetryOnConflict
	// can swallow an interrupted first attempt, so propagate API errors directly.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	return wait.ExponentialBackoffWithContext(ctx, retry.DefaultRetry, func(ctx context.Context) (bool, error) {
		var live kelos.Session
		if err := s.client.Get(ctx, client.ObjectKeyFromObject(session), &live); err != nil {
			return false, err
		}
		if live.UID != session.UID || live.DeletionTimestamp != nil {
			return false, apierrors.NewNotFound(kelos.GroupVersion.WithResource("sessions").GroupResource(), session.Name)
		}
		if live.Annotations[sessionartifact.GrantAnnotation] == grant {
			return true, nil
		}
		err := s.patchArtifactGrant(ctx, &live, grant)
		if apierrors.IsConflict(err) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Server) patchArtifactGrant(ctx context.Context, live *kelos.Session, grant string) error {
	before := live.DeepCopy()
	delete(live.Labels, sessionartifact.RequestLabel)
	delete(live.Annotations, sessionartifact.ReceiptAnnotation)
	if live.Annotations == nil {
		live.Annotations = map[string]string{}
	}
	live.Annotations[sessionartifact.GrantAnnotation] = grant
	return s.client.Patch(ctx, live, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

func (s *Server) artifactStorageError(w http.ResponseWriter, r *http.Request, session *kelos.Session, err error) {
	s.artifacts.Logger.ErrorContext(r.Context(), "Artifact storage failed", "namespace", session.Namespace, "session", session.Name, "error", err)
	writeError(w, http.StatusInternalServerError, "artifact storage unavailable")
}

func isArtifactPath(path string) bool {
	rest, prefix := strings.CutPrefix(path, "/artifacts/")
	id, suffix := strings.CutSuffix(rest, "/")
	return prefix && suffix && sessionartifact.ValidID(id)
}

//go:embed artifact_viewer.html
var artifactViewer string

//go:embed artifact_links.html
var artifactLinks string

// Keep the UTF-8 BOM and HTML doctype first without letting page scripts
// run before the link handler. Only skip comments with no internal '>'.
var artifactPreamble = regexp.MustCompile(`(?i)^\x{FEFF}?(?:\s|<!--[^>]*-->)*(?:<!doctype\s+html(?:\s+[^<>]*)?>)?`)

func artifactDocument(page []byte) []byte {
	n := len(artifactPreamble.Find(page))
	return slices.Concat(page[:n], []byte(artifactLinks), page[n:])
}

func (s *Server) viewArtifact(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := r.PathValue("id")
	owner, ok := s.artifacts.owners.Load(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	session := s.artifactSession(w, r, owner.(artifactOwner))
	if session == nil {
		return
	}
	record, err := s.artifacts.read(session, id)
	if err != nil {
		s.artifactStorageError(w, r, session, err)
		return
	}
	// The page may have been removed during authorization.
	name := record.nameForID(id)
	if name == "" {
		http.NotFound(w, r)
		return
	}
	serveArtifact(w, r, record.Pages[name].HTML)
}

func (s *Server) viewSharedArtifact(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	id := r.PathValue("share")
	value, ok := s.artifacts.shares.Load(id)
	if !ok || r.URL.EscapedPath() != "/shared-artifacts/"+id+"/" {
		http.NotFound(w, r)
		return
	}
	owner := value.(artifactOwner)
	unavailable := func(err error) {
		s.artifacts.Logger.ErrorContext(r.Context(), "Loading shared artifact failed", "namespace", owner.Namespace, "session", owner.Name, "error", err)
		http.Error(w, "Page temporarily unavailable", http.StatusServiceUnavailable)
	}
	var session kelos.Session
	err := s.client.Get(r.Context(), client.ObjectKey{Namespace: owner.Namespace, Name: owner.Name}, &session)
	if err != nil && !apierrors.IsNotFound(err) {
		unavailable(err)
		return
	}
	if err != nil || session.UID != owner.UID || session.DeletionTimestamp != nil {
		http.NotFound(w, r)
		return
	}
	// Recheck the private record after the live lookup. Never return storage
	// or Kubernetes diagnostics to an anonymous viewer.
	record, err := s.artifacts.read(&session, id)
	if err != nil {
		unavailable(err)
		return
	}
	for _, page := range record.Pages {
		if page.ShareID == id {
			serveArtifact(w, r, page.HTML)
			return
		}
	}
	http.NotFound(w, r)
}

func serveArtifact(w http.ResponseWriter, r *http.Request, html []byte) {
	// Only the trusted viewer can open a new tab. The iframe's own sandbox
	// restricts the artifact and its descendants to scripts, and they inherit
	// the viewer's network restrictions.
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox; default-src 'none'; frame-src data:; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; worker-src 'none'; connect-src 'none'")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("X-DNS-Prefetch-Control", "off")
	if r.Method == http.MethodHead {
		return
	}
	encoded := base64.StdEncoding.EncodeToString(artifactDocument(html))
	_, _ = io.WriteString(w, strings.Replace(artifactViewer, "{{ARTIFACT}}", encoded, 1))
}
