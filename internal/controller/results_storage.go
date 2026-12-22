package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"golang.org/x/oauth2/google/downscope"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

// ResultsBackends is shared by all three reconcilers. Only the controller
// obtains source credentials. Workers receive downscoped access tokens.
type ResultsBackends struct {
	locations map[string]kelos.ResultsStorage
	mint      func(context.Context, []downscope.AccessBoundaryRule) (*oauth2.Token, error)
	workers   bool
}

// A downscoped token can inherit the source token's expiration. Reopen ADC
// on refresh because some providers cache tokens behind their own wrappers
// until seconds before expiry. The outer OAuth cache serializes refreshes.
type resultsRootSource func() (oauth2.TokenSource, error)

func (s resultsRootSource) Token() (*oauth2.Token, error) {
	source, err := s()
	if err != nil {
		return nil, err
	}
	return source.Token()
}

func (s resultsRootSource) cached() oauth2.TokenSource {
	return oauth2.ReuseTokenSourceWithExpiry(nil, s, tokenRefreshMargin)
}

var errResultsTokenExpiring = errors.New("scoped results credentials are already due for refresh")

// Return transient Kubernetes errors to the reconciler. Invalid storage
// references, ownership and dependency checks must fail before execution.
func retryResultsSetup(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) || apierrors.IsTimeout(err) ||
		apierrors.IsServerTimeout(err) || apierrors.IsTooManyRequests(err) ||
		apierrors.IsServiceUnavailable(err) || apierrors.IsInternalError(err)
}

var bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,220}[a-z0-9]$`)

func NewResultsBackends(ctx context.Context, raw string, webhooks bool) (*ResultsBackends, error) {
	var entries []struct {
		Name string `json:"name"`
		kelos.ResultsStorage
	}

	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !json.Valid([]byte(raw)) {
		return nil, errors.New("invalid results backends JSON")
	}
	if err := decoder.Decode(&entries); err != nil {
		return nil, fmt.Errorf("invalid results backends: %w", err)
	}

	b := &ResultsBackends{
		locations: make(map[string]kelos.ResultsStorage, len(entries)),
		workers:   webhooks && len(entries) > 0,
	}
	for _, e := range entries {
		if _, ok := b.locations[e.Name]; ok || len(validation.IsDNS1123Subdomain(e.Name)) > 0 {
			return nil, fmt.Errorf("invalid or duplicate results backend name %q", e.Name)
		}
		if e.Type != "gcs" || !bucketPattern.MatchString(e.GCS.Bucket) {
			return nil, fmt.Errorf("invalid results backend %q: expected type gcs and a bucket", e.Name)
		}
		b.locations[e.Name] = e.ResultsStorage
	}
	if len(entries) == 0 {
		return b, nil
	}

	open := resultsRootSource(func() (oauth2.TokenSource, error) {
		return google.DefaultTokenSource(ctx, "https://www.googleapis.com/auth/cloud-platform")
	})
	if _, err := open(); err != nil {
		return nil, fmt.Errorf("results storage requires Google application default credentials: %w", err)
	}
	source := open.cached()
	b.mint = func(ctx context.Context, rules []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		ts, err := downscope.NewTokenSource(ctx, downscope.DownscopingConfig{RootSource: source, Rules: rules})
		if err != nil {
			return nil, err
		}
		return ts.Token()
	}

	return b, nil
}

func (b *ResultsBackends) resolve(ref *kelos.ResultsStorageReference, pinned *kelos.ResultsStorage) (*kelos.ResultsStorage, error) {
	if b != nil {
		if location, ok := b.locations[ref.Name]; ok {
			if pinned != nil && location != *pinned {
				return nil, fmt.Errorf("results backend %q no longer matches its pinned location", ref.Name)
			}
			return &location, nil
		}
	}
	return nil, fmt.Errorf("unknown results backend %q", ref.Name)
}

func pipelineOwner(t *kelos.Task) *metav1.OwnerReference {
	owner := metav1.GetControllerOf(t)
	if owner == nil || owner.Kind != "TaskPipeline" {
		return nil
	}
	return owner
}

// Verify the live pipeline, stage, index and rendered spec before granting
// pipeline-wide access. Labels and owner references alone are user writable.
func pipelineLocation(ctx context.Context, c client.Reader, t *kelos.Task) (*kelos.ResultsStorage, error) {
	owner := pipelineOwner(t)
	if owner == nil {
		return nil, nil
	}

	p := &kelos.TaskPipeline{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: owner.Name}, p); err != nil {
		return nil, err
	}
	if p.UID != owner.UID || p.Status.ResultsStorage == nil || p.DeletionTimestamp != nil {
		return nil, fmt.Errorf("invalid results owner for Task %q", t.Name)
	}

	index := pipelineTaskIndex(t)
	for i := range p.Spec.Stages {
		stage := &p.Spec.Stages[i]
		if stage.Name != t.Labels[taskPipelineStageLabel] {
			continue
		}

		items, err := pipelineMatrixItems(stage.Matrix)
		if err != nil || index < 0 || index >= len(items) {
			break
		}

		tasks, err := listPipelineTasks(ctx, c, p)
		if err != nil {
			return nil, err
		}
		expected, err := buildPipelineTask(p, stage, index, len(items), items[index], tasks)
		if err != nil {
			return nil, err
		}
		if t.Name == expected.Name && apiequality.Semantic.DeepEqual(t.Spec, expected.Spec) {
			if pinned := t.Status.ResultsStorage; pinned != nil && *pinned != *p.Status.ResultsStorage {
				return nil, errors.New("Task results storage differs from pipeline")
			}
			return p.Status.ResultsStorage, nil
		}
	}
	return nil, fmt.Errorf("Task %q does not match pipeline %q", t.Name, p.Name)
}

func (b *ResultsBackends) pin(ctx context.Context, c client.Client, t *kelos.Task) (bool, error) {
	location, err := pipelineLocation(ctx, c, t)
	if err != nil {
		return false, err
	}

	if pinned := t.Status.ResultsStorage; pinned != nil {
		_, err := b.resolve(t.Spec.ResultsStorageRef, pinned)
		return false, err
	}

	// Pin a new child to the pipeline's original location even if the operator
	// has withdrawn access. Only standalone Tasks resolve by name here.
	if location == nil {
		location, err = b.resolve(t.Spec.ResultsStorageRef, nil)
		if err != nil {
			return false, err
		}
	}

	t.Status.ResultsStorage = location
	return true, c.Status().Update(ctx, t)
}

func resultKey(t *kelos.Task) string {
	if p := pipelineOwner(t); p != nil {
		return string(p.UID) + "/" + string(t.UID)
	}
	return string(t.UID)
}

func readPrefixes(ctx context.Context, c client.Reader, t *kelos.Task) ([]string, error) {
	if owner := pipelineOwner(t); owner != nil {
		return []string{string(owner.UID)}, nil
	}

	prefixes := []string{resultKey(t)}
	for _, name := range t.Spec.DependsOn {
		dep := &kelos.Task{}
		if err := c.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: name}, dep); err != nil {
			return nil, err
		}

		ref := dep.Spec.ResultsStorageRef
		if ref == nil {
			continue
		}
		if ref.Name != t.Spec.ResultsStorageRef.Name {
			return nil, fmt.Errorf("dependency %q uses results backend %q, expected %q", name, ref.Name, t.Spec.ResultsStorageRef.Name)
		}
		if dep.Status.ResultsStorage == nil || *dep.Status.ResultsStorage != *t.Status.ResultsStorage {
			return nil, fmt.Errorf("dependency %q has a different pinned results location", name)
		}

		key := resultKey(dep)
		if dep.Status.Phase != kelos.TaskPhaseSucceeded || dep.Status.Results[results.KeyName] != key {
			return nil, fmt.Errorf("dependency %q has no committed results", name)
		}
		prefixes = append(prefixes, key)
	}
	return prefixes, nil
}

func boundary(bucket, prefix, role string) downscope.AccessBoundaryRule {
	resource := "projects/_/buckets/" + bucket
	return downscope.AccessBoundaryRule{
		AvailableResource:    "//storage.googleapis.com/" + resource,
		AvailablePermissions: []string{"inRole:roles/storage." + role},
		Condition:            &downscope.AvailabilityCondition{Expression: fmt.Sprintf("resource.name.startsWith(%q)", resource+"/objects/"+prefix+"/")},
	}
}

func (b *ResultsBackends) issue(ctx context.Context, t *kelos.Task, prefixes []string) (results.Credentials, error) {
	cred := results.Credentials{Bucket: t.Status.ResultsStorage.GCS.Bucket, Key: resultKey(t)}
	rules := []downscope.AccessBoundaryRule{boundary(cred.Bucket, cred.Key, "objectCreator")}

	for len(prefixes) > 0 {
		// Google permits ten access boundary rules per token. Only the first
		// token needs create access, and includes the worker's own read prefix.
		n := min(10-len(rules), len(prefixes))
		for _, prefix := range prefixes[:n] {
			rules = append(rules, boundary(cred.Bucket, prefix, "objectViewer"))
		}

		token, err := b.mint(ctx, rules)
		if err != nil || token == nil || token.AccessToken == "" || token.Expiry.IsZero() {
			return results.Credentials{}, fmt.Errorf("could not issue scoped credentials for results backend %q", t.Spec.ResultsStorageRef.Name)
		}

		cred.Tokens = append(cred.Tokens, results.Token{Prefixes: prefixes[:n], AccessToken: token.AccessToken, Expiry: token.Expiry})
		prefixes = prefixes[n:]
		rules = nil
	}
	return cred, nil
}

func jobResultsSecret(t *kelos.Task) string { return "kelos-results-" + string(t.UID) }

func resultsExpiry(cred results.Credentials) time.Time {
	expiry := cred.Tokens[0].Expiry
	for _, token := range cred.Tokens[1:] {
		if token.Expiry.Before(expiry) {
			expiry = token.Expiry
		}
	}
	return expiry
}

// previousCredentials returns the original read prefixes and earliest expiry.
func previousCredentials(data []byte, t *kelos.Task) ([]string, time.Time, error) {
	if len(data) == 0 {
		return nil, time.Time{}, nil
	}

	var prev results.Credentials
	if json.Unmarshal(data, &prev) != nil || prev.Key != resultKey(t) || prev.Bucket != t.Status.ResultsStorage.GCS.Bucket || len(prev.Tokens) == 0 {
		return nil, time.Time{}, errors.New("results Secret does not match execution")
	}

	var prefixes []string
	for _, token := range prev.Tokens {
		prefixes = append(prefixes, token.Prefixes...)
	}

	return prefixes, resultsExpiry(prev), nil
}

// ensureCredentials owns a single atomic Secret projection. Reject changes
// to dependency identities when rotating credentials.
func (b *ResultsBackends) ensureCredentials(ctx context.Context, c client.Client, t *kelos.Task, owner client.Object, name string) (time.Duration, error) {
	secret := &corev1.Secret{}
	key := client.ObjectKey{Namespace: t.Namespace, Name: name}
	err := c.Get(ctx, key, secret)
	create := apierrors.IsNotFound(err)
	if err != nil && !create {
		return tokenRefreshRetryInterval, err
	}
	if create {
		secret.Name = name
		secret.Namespace = t.Namespace
		if err := controllerutil.SetControllerReference(owner, secret, c.Scheme()); err != nil {
			return tokenRefreshRetryInterval, err
		}
	} else if !metav1.IsControlledBy(secret, owner) {
		return tokenRefreshRetryInterval, fmt.Errorf("results Secret %q has unexpected owner", name)
	}

	previous, expiry, err := previousCredentials(secret.Data[results.CredentialsFile], t)
	if err != nil {
		return tokenRefreshRetryInterval, err
	}
	if remaining := time.Until(expiry); remaining > tokenRefreshMargin {
		return remaining - tokenRefreshMargin, nil
	}

	if _, err := b.resolve(t.Spec.ResultsStorageRef, t.Status.ResultsStorage); err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}
	if _, err := pipelineLocation(ctx, c, t); err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}

	// Never authorize a prefix solely because it appeared in a Secret.
	prefixes, err := readPrefixes(ctx, c, t)
	if err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}
	if len(previous) > 0 && !slices.Equal(previous, prefixes) {
		return tokenRefreshFailureRetryAfter(expiry), errors.New("results dependency identity changed")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cred, err := b.issue(ctx, t, prefixes)
	if err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}

	// A metadata server may still supply a cached token. Keep the current
	// Secret intact until every replacement is outside the refresh window.
	remaining := time.Until(resultsExpiry(cred))
	if remaining <= tokenRefreshMargin {
		return tokenRefreshFailureRetryAfter(expiry), errResultsTokenExpiring
	}

	data, err := json.Marshal(cred)
	if err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}
	secret.Data = map[string][]byte{results.CredentialsFile: data}
	if create {
		err = c.Create(ctx, secret)
	} else {
		err = c.Update(ctx, secret)
	}

	if err != nil {
		return tokenRefreshFailureRetryAfter(expiry), err
	}
	return remaining - tokenRefreshMargin, nil
}
