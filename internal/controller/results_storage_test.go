package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google/downscope"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

func testResultsBackends() *ResultsBackends {
	return &ResultsBackends{
		workers: true,
		locations: map[string]kelos.ResultsStorage{
			"primary": {Type: "gcs", GCS: kelos.GCSResultsStorage{Bucket: "example-results"}},
		},
		mint: func(_ context.Context, rules []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
			return &oauth2.Token{AccessToken: "issued", Expiry: time.Now().Add(time.Hour)}, nil
		},
	}
}

func externalTask(name string) *kelos.Task {
	t := &kelos.Task{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name, UID: types.UID(name + "-uid"), Finalizers: []string{taskFinalizer}}}
	t.Spec.Worker = testPipelineTaskTemplate("").Worker
	t.Spec.Prompt = "Perform the task"
	t.Spec.ResultsStorageRef = &kelos.ResultsStorageReference{Name: "primary"}
	return t
}

func TestResultsJobLifecycle(t *testing.T) {
	ctx := t.Context()
	task := externalTask("produce")
	scheme := newWorkerPoolTestScheme()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).WithStatusSubresource(task).Build()
	r := &TaskReconciler{Client: c, Scheme: scheme, ResultsBackends: testResultsBackends(), JobBuilder: NewJobBuilder()}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)}
	reconcile := func() {
		_, err := r.Reconcile(ctx, req)
		require.NoError(t, err)
		require.NoError(t, c.Get(ctx, req.NamespacedName, task))
	}

	reconcile()
	require.Equal(t, "example-results", task.Status.ResultsStorage.GCS.Bucket)

	reconcile()
	var job batchv1.Job
	require.NoError(t, c.Get(ctx, req.NamespacedName, &job))
	require.NotNil(t, job.Spec.Template.Spec.AutomountServiceAccountToken)
	require.False(t, *job.Spec.Template.Spec.AutomountServiceAccountToken)
	agent := job.Spec.Template.Spec.Containers[0]
	require.Equal(t, task.Spec.Prompt+results.Instructions, agent.Args[0])
	require.Contains(t, agent.Env, corev1.EnvVar{Name: results.DirectoryEnv, Value: "/kelos-results"})
	require.Contains(t, agent.Env, corev1.EnvVar{Name: results.ReceiptEnv, Value: "/dev/termination-log"})
	require.Contains(t, agent.VolumeMounts, corev1.VolumeMount{Name: results.SecretVolume, MountPath: results.MountPath, ReadOnly: true})

	var s corev1.Secret
	require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "default", Name: jobResultsSecret(task)}, &s))
	require.True(t, metav1.IsControlledBy(&s, task))
	var cred results.Credentials
	require.NoError(t, json.Unmarshal(s.Data[results.CredentialsFile], &cred))
	require.Equal(t, "produce-uid", cred.Key)
	require.Equal(t, []string{"produce-uid"}, cred.Tokens[0].Prefixes)

	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "success", Namespace: "default", Labels: job.Labels}, Status: corev1.PodStatus{Phase: corev1.PodSucceeded}}
	require.NoError(t, controllerutil.SetControllerReference(&job, pod, scheme))
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: kelos.AgentContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: `{"uid":"produce-uid","key":"produce-uid","outputs":["branch: report","input-tokens: 13"]}`}}}}
	require.NoError(t, c.Create(ctx, pod))
	job.Status.Succeeded = 1
	require.NoError(t, c.Status().Update(ctx, &job))
	reconcile()
	require.Equal(t, kelos.TaskPhaseSucceeded, task.Status.Phase)
	require.Equal(t, "produce-uid", task.Status.Results["results-key"])
	require.Equal(t, "report", task.Status.Results["branch"])
	require.NotNil(t, task.Status.Usage)
	require.NotContains(t, task.Status.Results, "response")
}

func TestResultsJobSetup(t *testing.T) {
	ctx := t.Context()
	task := externalTask("setup")
	scheme := newWorkerPoolTestScheme()
	b := testResultsBackends()
	pinned := b.locations["primary"]
	task.Status.ResultsStorage = &pinned
	unavailable := true
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).WithStatusSubresource(task).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.Secret); ok && unavailable {
					return apierrors.NewServiceUnavailable("temporary Secret write failure")
				}
				return c.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &TaskReconciler{Client: c, Scheme: scheme, ResultsBackends: b, JobBuilder: NewJobBuilder()}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)}
	_, err := r.Reconcile(ctx, req)
	require.True(t, apierrors.IsServiceUnavailable(err))
	require.NoError(t, c.Get(ctx, req.NamespacedName, task))
	require.False(t, isTerminalTaskPhase(task.Status.Phase))

	unavailable = false
	mint := b.mint
	b.mint = func(context.Context, []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		return &oauth2.Token{AccessToken: "stale", Expiry: time.Now().Add(time.Minute)}, nil
	}
	res, err := r.Reconcile(ctx, req)
	require.NoError(t, err)
	require.Equal(t, tokenRefreshRetryInterval, res.RequeueAfter)
	require.True(t, apierrors.IsNotFound(c.Get(ctx, req.NamespacedName, &batchv1.Job{})))

	b.mint = mint
	_, err = r.Reconcile(ctx, req)
	require.NoError(t, err)
	require.NoError(t, c.Get(ctx, req.NamespacedName, &batchv1.Job{}))
}

func TestResultsJobInitialMintFailure(t *testing.T) {
	task := externalTask("mint")
	scheme := newWorkerPoolTestScheme()
	b := testResultsBackends()
	pinned := b.locations["primary"]
	task.Status.ResultsStorage = &pinned
	b.mint = func(context.Context, []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		return nil, fmt.Errorf("provider error")
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).WithStatusSubresource(task).Build()
	r := &TaskReconciler{Client: c, Scheme: scheme, ResultsBackends: b, JobBuilder: NewJobBuilder()}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)}
	_, err := r.Reconcile(t.Context(), req)
	require.NoError(t, err)
	require.NoError(t, c.Get(t.Context(), req.NamespacedName, task))
	require.Equal(t, kelos.TaskPhaseFailed, task.Status.Phase)
	require.Contains(t, task.Status.Message, "could not issue scoped credentials")
	require.NotContains(t, task.Status.Message, "provider error")
}

func TestResultsBackendIdentity(t *testing.T) {
	ctx := t.Context()
	for _, config := range []string{`[{"name":"bad","type":"s3"}]`, `[{"name":"gcs","type":"gcs","gcs":{"bucket":""}}]`, `[{"name":"a","type":"gcs","gcs":{"bucket":"abc"}},{"name":"a","type":"gcs","gcs":{"bucket":"abc"}}]`} {
		_, err := NewResultsBackends(ctx, config, true)
		require.Error(t, err)
	}
	b := testResultsBackends()
	task := externalTask("consumer")
	dep := externalTask("dep")
	task.Spec.DependsOn = []string{dep.Name}
	pin := b.locations["primary"]
	task.Status.ResultsStorage = &pin
	dep.Status.ResultsStorage = &pin
	dep.Status.Phase = kelos.TaskPhaseSucceeded
	dep.Status.Results = map[string]string{"results-key": resultKey(dep)}
	c := fake.NewClientBuilder().WithScheme(newWorkerPoolTestScheme()).WithObjects(dep).Build()
	prefixes, err := readPrefixes(ctx, c, task)
	require.NoError(t, err)
	require.Equal(t, []string{"consumer-uid", "dep-uid"}, prefixes)
	b.locations["alias"] = pin
	task.Spec.ResultsStorageRef.Name = "alias"
	_, err = readPrefixes(ctx, c, task)
	require.ErrorContains(t, err, "expected \"alias\"")
	task.Spec.ResultsStorageRef.Name = "primary"
	b.locations["primary"] = kelos.ResultsStorage{Type: "gcs", GCS: kelos.GCSResultsStorage{Bucket: "other"}}
	_, err = b.resolve(task.Spec.ResultsStorageRef, &pin)
	require.ErrorContains(t, err, "pinned")
	delete(b.locations, "primary")
	_, err = b.resolve(task.Spec.ResultsStorageRef, &pin)
	require.ErrorContains(t, err, "unknown")
}

func TestResultsPipelineGrants(t *testing.T) {
	p := testTaskPipeline("matrix", []kelos.PipelineStage{{Name: "scan", TaskTemplate: testPipelineTaskTemplate("scan")}})
	p.Spec.ResultsStorageRef = &kelos.ResultsStorageReference{Name: "primary"}
	r, c := testTaskPipelineReconciler(t, p)
	b := testResultsBackends()
	r.ResultsBackends = b
	reconcileTaskPipeline(t, r, p)
	reconcileTaskPipeline(t, r, p)
	task := &kelos.Task{}
	require.NoError(t, c.Get(t.Context(), client.ObjectKey{Namespace: p.Namespace, Name: "matrix-scan"}, task))
	require.Equal(t, p.Spec.ResultsStorageRef, task.Spec.ResultsStorageRef)
	pinned, err := b.pin(t.Context(), c, task)
	require.NoError(t, err)
	require.True(t, pinned)
	task.UID = "child"
	prefixes, err := readPrefixes(t.Context(), c, task)
	require.NoError(t, err)
	require.Equal(t, []string{"matrix-uid"}, prefixes)

	var batches [][]downscope.AccessBoundaryRule
	b.mint = func(_ context.Context, rules []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		batches = append(batches, rules)
		return &oauth2.Token{AccessToken: "scoped", Expiry: time.Now().Add(time.Hour)}, nil
	}
	_, err = b.issue(t.Context(), task, prefixes)
	require.NoError(t, err)
	require.Len(t, batches, 1)
	require.Len(t, batches[0], 2)
	require.Equal(t, []string{"inRole:roles/storage.objectCreator"}, batches[0][0].AvailablePermissions)
	require.Contains(t, batches[0][0].Condition.Expression, "/objects/matrix-uid/child/")
	require.Equal(t, []string{"inRole:roles/storage.objectViewer"}, batches[0][1].AvailablePermissions)
	require.Contains(t, batches[0][1].Condition.Expression, "/objects/matrix-uid/")

	original := task.Status.ResultsStorage
	task.Status.ResultsStorage = &kelos.ResultsStorage{Type: "gcs", GCS: kelos.GCSResultsStorage{Bucket: "other"}}
	_, err = b.pin(t.Context(), c, task)
	require.ErrorContains(t, err, "differs from pipeline")
	task.Status.ResultsStorage = original

	task.Spec.Prompt = "forged"
	_, err = b.pin(t.Context(), c, task)
	require.ErrorContains(t, err, "does not match")
}

func TestResultsTokenBatches(t *testing.T) {
	b := testResultsBackends()
	mint := b.mint
	b.mint = func(ctx context.Context, rules []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		require.LessOrEqual(t, len(rules), 10)
		return mint(ctx, rules)
	}

	standalone := externalTask("consumer")
	pinned := b.locations["primary"]
	standalone.Status.ResultsStorage = &pinned
	prefixes := []string{resultKey(standalone)}
	for i := range 20 {
		prefixes = append(prefixes, fmt.Sprintf("dep-%d", i))
	}
	cred, err := b.issue(t.Context(), standalone, prefixes)
	require.NoError(t, err)
	require.Len(t, cred.Tokens, 3)
	require.Len(t, cred.Tokens[0].Prefixes, 9)
	require.Len(t, cred.Tokens[1].Prefixes, 10)
	require.Len(t, cred.Tokens[2].Prefixes, 2)

	cred.Tokens[1].Expiry = time.Now().Add(20 * time.Minute)
	data, err := json.Marshal(cred)
	require.NoError(t, err)
	previous, expiry, err := previousCredentials(data, standalone)
	require.NoError(t, err)
	require.Equal(t, prefixes, previous)
	require.True(t, expiry.Equal(cred.Tokens[1].Expiry))
}

func TestResultsWorkerOptIn(t *testing.T) {
	ctx := t.Context()
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("workers", "default", 1)
	ws := newTestWorkspace("default")
	task := externalTask("produce")
	task.Spec.Worker = nil
	task.Spec.WorkerPoolRef = &kelos.WorkerPoolReference{Name: pool.Name}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(task).WithObjects(pool, ws, task).Build()
	r := newWorkerPoolReconciler(c, scheme)
	build := func() corev1.PodTemplateSpec {
		sts, err := r.buildStatefulSet(pool, "wp-workers", "wp-workers", &ws.Spec, nil)
		require.NoError(t, err)
		return sts.Spec.Template
	}
	original := build()
	r.ResultsBackends = testResultsBackends()
	require.Equal(t, original, build())

	for range 2 {
		_, err := r.reconcileTask(ctx, task)
		require.NoError(t, err)
		require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(task), task))
	}
	require.Equal(t, kelos.TaskPhaseFailed, task.Status.Phase)
	require.Contains(t, task.Status.Message, "spec.enableExternalResults")
	require.Empty(t, task.Status.PodName)

	pool.Spec.EnableExternalResults = true
	enabled := build()
	require.Equal(t, "true", enabled.Labels[results.WorkerLabel])
	require.False(t, podTemplateSpecEqual(original.Spec, enabled.Spec))
}

func TestResultsWorkerPoolConfiguration(t *testing.T) {
	ctx := t.Context()
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("workers", "default", 1)
	pool.Spec.EnableExternalResults = true
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(pool).WithObjects(pool, newTestWorkspace(pool.Namespace)).Build()
	r := newWorkerPoolReconciler(c, scheme)
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(pool)}
	reconcile := func() {
		_, err := r.Reconcile(ctx, req)
		require.NoError(t, err)
		require.NoError(t, c.Get(ctx, req.NamespacedName, pool))
	}

	r.ResultsBackends = &ResultsBackends{}
	reconcile()
	require.Equal(t, kelos.WorkerPoolPhaseFailed, pool.Status.Phase)
	require.Contains(t, pool.Status.Message, "configured results backend")

	r.ResultsBackends = testResultsBackends()
	r.ResultsBackends.workers = false
	reconcile()
	require.Equal(t, kelos.WorkerPoolPhaseFailed, pool.Status.Phase)
	require.Contains(t, pool.Status.Message, "admission webhooks")
	key := client.ObjectKey{Namespace: pool.Namespace, Name: workerPoolStatefulSetName(pool.Name)}
	var sts appsv1.StatefulSet
	require.True(t, apierrors.IsNotFound(c.Get(ctx, key, &sts)))

	r.ResultsBackends.workers = true
	reconcile()
	require.Equal(t, kelos.WorkerPoolPhasePending, pool.Status.Phase)
	require.NoError(t, c.Get(ctx, key, &sts))
	require.Equal(t, "true", sts.Spec.Template.Labels[results.WorkerLabel])
}

func TestResultsWorkerAssignment(t *testing.T) {
	ctx := t.Context()
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("workers", "default", 1)
	pool.UID = "pool-uid"
	pool.Spec.EnableExternalResults = true
	ws := newTestWorkspace("default")
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: workerPoolStatefulSetName(pool.Name), Namespace: "default", UID: "sts-uid"}}
	require.NoError(t, controllerutil.SetControllerReference(pool, sts, scheme))
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker-0", Namespace: "default", UID: "worker-uid", Labels: workerPoolLabels(pool.Name)}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	require.NoError(t, controllerutil.SetControllerReference(sts, pod, scheme))
	pod.Labels[results.WorkerLabel] = "true"
	pod.Spec.ServiceAccountName = WorkerRunnerServiceAccount
	pod.Spec.Volumes = []corev1.Volume{{Name: results.SecretVolume, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "kelos-worker-results-test"}}}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&kelos.Task{}).WithObjects(pool, ws, pod, sts).Build()
	r := newWorkerPoolReconciler(c, scheme)
	r.ResultsBackends = testResultsBackends()
	for _, name := range []string{"first", "second"} {
		task := externalTask(name)
		task.Spec.Worker = nil
		task.Spec.WorkerPoolRef = &kelos.WorkerPoolReference{Name: pool.Name}
		require.NoError(t, c.Create(ctx, task))
		if name == "second" {
			// Simulate a restart between the Pod claim and the Task status update.
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(pod), pod))
			pod.Annotations[kelos.AnnotationWorkerAssignedTask] = task.Name
			pod.Annotations[results.AssignmentAnnotation] = string(task.UID)
			require.NoError(t, c.Update(ctx, pod))
		}
		for range 2 {
			_, err := r.reconcileTask(ctx, task)
			require.NoError(t, err)
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(task), task))
		}
		require.Equal(t, pod.Name, task.Status.PodName)
		if name == "first" {
			mint := r.ResultsBackends.mint
			r.ResultsBackends.mint = func(context.Context, []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
				return nil, fmt.Errorf("temporary provider failure")
			}
			res, err := r.reconcileTask(ctx, task)
			require.NoError(t, err)
			require.Equal(t, tokenRefreshRetryInterval, res.RequeueAfter)
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(task), task))
			require.Equal(t, kelos.TaskPhasePending, task.Status.Phase)
			r.ResultsBackends.mint = mint
		}
		_, err := r.reconcileTask(ctx, task)
		require.NoError(t, err)
		var secret corev1.Secret
		key := client.ObjectKey{Namespace: "default", Name: workerResultsSecret(pod)}
		require.NoError(t, c.Get(ctx, key, &secret))
		require.True(t, metav1.IsControlledBy(&secret, pod))
		require.Contains(t, string(secret.Data[results.CredentialsFile]), string(task.UID))
		require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(pod), pod))
		pod.Annotations[kelos.AnnotationWorkerTaskStatus] = "succeeded"
		pod.Annotations[results.ReceiptAnnotation] = fmt.Sprintf(`{"uid":%q,"key":%q}`, task.UID, task.UID)
		require.NoError(t, c.Update(ctx, pod))
		_, err = r.reconcileTask(ctx, task)
		require.NoError(t, err)
		require.Equal(t, string(task.UID), task.Status.Results["results-key"])
		require.NoError(t, c.Get(ctx, key, &secret))
		require.Empty(t, secret.Data)
	}
}

func TestResultsRootTokenRefresh(t *testing.T) {
	opens := 0
	source := resultsRootSource(func() (oauth2.TokenSource, error) {
		opens++
		expiry := time.Now().Add(time.Hour)
		if opens == 1 {
			expiry = time.Now().Add(tokenRefreshMargin / 2)
		}
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: fmt.Sprint(opens), Expiry: expiry}), nil
	}).cached()

	for _, want := range []string{"1", "2", "2"} {
		token, err := source.Token()
		require.NoError(t, err)
		require.Equal(t, want, token.AccessToken)
	}
	require.Equal(t, 2, opens)
}

func TestResultsRotationAndRevocation(t *testing.T) {
	ctx := t.Context()
	task := externalTask("rotate")
	b := testResultsBackends()
	pinned := b.locations["primary"]
	task.Status.ResultsStorage = &pinned
	c := fake.NewClientBuilder().WithScheme(newWorkerPoolTestScheme()).WithObjects(task).Build()
	name := jobResultsSecret(task)
	key := client.ObjectKey{Name: name, Namespace: task.Namespace}
	_, err := b.ensureCredentials(ctx, c, task, task, name)
	require.NoError(t, err)

	var secret corev1.Secret
	expire := func() time.Time {
		require.NoError(t, c.Get(ctx, key, &secret))
		var cred results.Credentials
		require.NoError(t, json.Unmarshal(secret.Data[results.CredentialsFile], &cred))
		cred.Tokens[0].Expiry = time.Now().Add(40 * time.Second)
		data, err := json.Marshal(cred)
		require.NoError(t, err)
		secret.Data[results.CredentialsFile] = data
		require.NoError(t, c.Update(ctx, &secret))
		return cred.Tokens[0].Expiry
	}
	expiry := expire()
	version := secret.ResourceVersion
	attempts := 0
	b.mint = func(context.Context, []downscope.AccessBoundaryRule) (*oauth2.Token, error) {
		attempts++
		return &oauth2.Token{AccessToken: fmt.Sprintf("token-%d", attempts), Expiry: expiry}, nil
	}
	next, err := b.ensureCredentials(ctx, c, task, task, name)
	require.ErrorIs(t, err, errResultsTokenExpiring)
	require.Positive(t, next)
	require.LessOrEqual(t, next, 20*time.Second)
	require.NoError(t, c.Get(ctx, key, &secret))
	require.Equal(t, version, secret.ResourceVersion)

	expiry = time.Now().Add(time.Hour)
	next, err = b.ensureCredentials(ctx, c, task, task, name)
	require.NoError(t, err)
	require.Greater(t, next, 54*time.Minute)
	require.NoError(t, c.Get(ctx, key, &secret))
	require.Contains(t, string(secret.Data[results.CredentialsFile]), "token-2")

	expire()
	b.locations["primary"] = kelos.ResultsStorage{Type: "gcs", GCS: kelos.GCSResultsStorage{Bucket: "remapped"}}
	_, err = b.ensureCredentials(ctx, c, task, task, name)
	require.ErrorContains(t, err, "pinned")
	delete(b.locations, "primary")
	_, err = b.ensureCredentials(ctx, c, task, task, name)
	require.ErrorContains(t, err, "unknown")
	require.Equal(t, 2, attempts)
}

func TestResultsReceiptValidation(t *testing.T) {
	task := externalTask("task")
	for _, data := range []string{"", `{"uid":"task-uid"}`, `{"uid":"other","key":"task-uid"}`, `{"uid":"task-uid","key":"other"}`, `{"uid":"task-uid","key":"task-uid","outputs":["response: text"]}`} {
		_, m, err := completionResults(task, data, true)
		require.Error(t, err)
		require.NotContains(t, m, "results-key")
		require.NotContains(t, m, "response")
	}
	_, m, err := completionResults(task, `{"uid":"task-uid","key":"task-uid","outputs":["cost-usd: 1"]}`, false)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"cost-usd": "1"}, m)
}
