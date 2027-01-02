package controller

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/githubapp"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

func newWorkerPoolTestScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(appsv1.AddToScheme(scheme))
	utilruntime.Must(rbacv1.AddToScheme(scheme))
	utilruntime.Must(kelos.AddToScheme(scheme))
	return scheme
}

func newTestWorkerPool(name, namespace string, replicas int32) *kelos.WorkerPool {
	return &kelos.WorkerPool{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: kelos.WorkerPoolSpec{
			Worker: kelos.WorkerSpec{
				Type: AgentTypeClaudeCode,
				Credentials: &kelos.Credentials{
					Type: kelos.CredentialTypeNone,
				},
				WorkspaceRef: &kelos.WorkspaceReference{
					Name: "test-workspace",
				},
			},
			Replicas: &replicas,
			VolumeClaimTemplate: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources: corev1.VolumeResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse("10Gi"),
					},
				},
			},
		},
	}
}

func newTestWorkspace(namespace string) *kelos.Workspace {
	return &kelos.Workspace{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace",
			Namespace: namespace,
		},
		Spec: kelos.WorkspaceSpec{
			Repo: "https://github.com/example/repo.git",
			Ref:  "main",
		},
	}
}

func newWorkerPoolReconciler(cl client.Client, scheme *runtime.Scheme) *WorkerPoolReconciler {
	return &WorkerPoolReconciler{
		Client:            cl,
		Scheme:            scheme,
		Recorder:          record.NewFakeRecorder(10),
		WorkerRunnerImage: "test-runner:latest",
		ClaudeCodeImage:   "test-claude-code:latest",
	}
}

func workerPoolLabelsForTest(poolName string) map[string]string {
	return map[string]string{
		"kelos.dev/workerpool":     poolName,
		"kelos.dev/component":      "worker",
		"kelos.dev/managed-by":     "kelos-controller",
		"kelos.dev/name":           "kelos",
		"kelos.dev/execution-mode": "persistent",
	}
}

func TestWorkerPoolReconciler_CreatesStatefulSet(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 3)
	ws := newTestWorkspace("default")

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var sts appsv1.StatefulSet
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts)
	require.NoError(t, err)

	assert.Equal(t, int32(3), *sts.Spec.Replicas)
	assert.Equal(t, workerPoolLabelsForTest("my-pool"), sts.Spec.Selector.MatchLabels)
	require.NotEmpty(t, sts.Spec.Template.Spec.Containers)
	assertAgentProcessCommand(t, sts.Spec.Template.Spec.Containers[0].Command, "/kelos/bin/kelos-worker-runner", false)
	require.Len(t, sts.Spec.VolumeClaimTemplates, 1)
	assert.Equal(t, WorkspaceVolumeName, sts.Spec.VolumeClaimTemplates[0].Name)
	expectedSize := resource.MustParse("10Gi")
	assert.True(t, sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage].Equal(expectedSize),
		"PVC storage size mismatch")
}

func TestWorkerPoolReconciler_LongPoolNameUsesBoundedLabelValue(t *testing.T) {
	poolName := strings.Repeat("a", 70)
	labels := workerPoolLabels(poolName)

	assert.LessOrEqual(t, len(labels[labelWorkerPool]), 63)
	assert.NotEqual(t, poolName, labels[labelWorkerPool])

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-long-0",
			Namespace: "default",
			Labels:    labels,
			Annotations: map[string]string{
				annotationPoolName: poolName,
			},
		},
	}
	requests := (&WorkerPoolReconciler{}).findPoolForPod(context.Background(), pod)

	require.Len(t, requests, 1)
	assert.Equal(t, poolName, requests[0].Name)
}

func TestWorkerPoolReconciler_ReconcilesTaskWithSameNameAsWorkerPool(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("shared", "default", 1)
	ws := newTestWorkspace("default")
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "shared",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "shared",
			},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-shared-0",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("shared"),
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, ws, task, pod).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "shared", Namespace: "default"},
	})
	require.NoError(t, err)

	var updatedTask kelos.Task
	err = cl.Get(context.Background(), types.NamespacedName{Name: "shared", Namespace: "default"}, &updatedTask)
	require.NoError(t, err)
	assert.Equal(t, "wp-shared-0", updatedTask.Status.PodName)
}

func TestWorkerPoolReconciler_WorkspaceCloneBranchPolicy(t *testing.T) {
	tests := []struct {
		name             string
		clone            *kelos.WorkspaceClone
		wantFlag         string
		wantNoArg        string
		wantFetchDefault bool
	}{
		{
			name:      "default clones every branch",
			clone:     nil,
			wantFlag:  "--no-single-branch",
			wantNoArg: "--single-branch",
		},
		{
			name:      "Ref clones a single branch",
			clone:     &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyRef},
			wantFlag:  "--single-branch",
			wantNoArg: "--no-single-branch",
		},
		{
			name:             "RefAndDefault clones a single branch and fetches the default branch",
			clone:            &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyRefAndDefault},
			wantFlag:         "--single-branch",
			wantNoArg:        "--no-single-branch",
			wantFetchDefault: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", 1)
			ws := newTestWorkspace("default")
			ws.Spec.Ref = "main"
			ws.Spec.Clone = tt.clone

			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.WorkerPool{}).
				WithObjects(pool, ws).
				Build()

			r := newWorkerPoolReconciler(cl, scheme)

			_, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
			})
			require.NoError(t, err)

			var sts appsv1.StatefulSet
			err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts)
			require.NoError(t, err)

			var gitClone *corev1.Container
			for i := range sts.Spec.Template.Spec.InitContainers {
				if sts.Spec.Template.Spec.InitContainers[i].Name == "git-clone" {
					gitClone = &sts.Spec.Template.Spec.InitContainers[i]
					break
				}
			}
			require.NotNil(t, gitClone)
			assert.Equal(t, []string{
				"--", "clone", "--branch", "main", tt.wantFlag, "--depth", "1",
				"--", ws.Spec.Repo, WorkspaceMountPath + "/repo",
			}, gitClone.Args)
			assert.NotContains(t, gitClone.Args, tt.wantNoArg)

			require.Len(t, gitClone.Command, 3)
			script := gitClone.Command[2]
			lsRemote := `head_ref=$(git -C /workspace/repo ls-remote --symref origin HEAD) || exit 1`
			if tt.wantFetchDefault {
				assert.Contains(t, script, `git "$@" && { (`+"\n"+lsRemote+"\n")
				assert.NotContains(t, script, "set -e", "set -e has no effect on the left of ||; the lines must exit explicitly")
				assert.Contains(t, script, `  git -C /workspace/repo remote set-branches --add origin "$default_branch" || exit 1`+"\n")
				assert.Contains(t, script, `  git -C /workspace/repo fetch --depth 1 origin "+refs/heads/$default_branch:refs/remotes/origin/$default_branch" || exit 1`+"\n")
				assert.Contains(t, script, "\n) || { rm -rf '/workspace/repo'; exit 1; }; }")
			} else {
				assert.Contains(t, script, `exec git "$@"`)
				assert.NotContains(t, script, lsRemote)
			}
		})
	}
}

func TestWorkerPoolReconciler_CommitRefWorkspaceUsesCheckoutScript(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)
	ws := newTestWorkspace("default")
	ws.Spec.Ref = "0123456789abcdef0123456789abcdef01234567"

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var sts appsv1.StatefulSet
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts)
	require.NoError(t, err)

	var gitClone *corev1.Container
	for i := range sts.Spec.Template.Spec.InitContainers {
		if sts.Spec.Template.Spec.InitContainers[i].Name == "git-clone" {
			gitClone = &sts.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	require.NotNil(t, gitClone)
	require.Len(t, gitClone.Command, 3)
	assert.Contains(t, gitClone.Command[2], `fetch --depth 1 origin "$ref"`)
	assert.Equal(t, []string{"--", ws.Spec.Repo, WorkspaceMountPath + "/repo", ws.Spec.Ref}, gitClone.Args)
	for _, arg := range gitClone.Args {
		assert.NotEqual(t, "--branch", arg)
	}
}

func TestWorkerPoolReconciler_ExistingWorkspaceRefreshesCredentialConfig(t *testing.T) {
	refs := map[string]string{
		"branch": "main",
		"commit": "0123456789abcdef0123456789abcdef01234567",
	}
	for name, ref := range refs {
		t.Run(name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", 1)
			ws := newTestWorkspace("default")
			ws.Spec.Ref = ref
			ws.Spec.SecretRef = &kelos.SecretReference{Name: "github-token"}
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "github-token", Namespace: "default"},
				StringData: map[string]string{GitHubTokenSecretKey: "test-token"},
			}

			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.WorkerPool{}).
				WithObjects(pool, ws, secret).
				Build()
			r := newWorkerPoolReconciler(cl, scheme)

			_, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
			})
			require.NoError(t, err)

			var sts appsv1.StatefulSet
			require.NoError(t, cl.Get(context.Background(), types.NamespacedName{
				Name: "wp-my-pool", Namespace: "default",
			}, &sts))
			var script string
			for _, container := range sts.Spec.Template.Spec.InitContainers {
				if container.Name == "git-clone" {
					require.Len(t, container.Command, 3)
					script = container.Command[2]
					break
				}
			}
			require.NotEmpty(t, script)
			config := strings.Index(script, "config credential.username "+gitCredentialDefaultUsername)
			exit := strings.Index(script, "exit 0")
			if config == -1 || exit <= config {
				t.Fatalf("git-clone command does not refresh credentials before exiting: %q", script)
			}
		})
	}
}

func TestWorkerPoolReconciler_RejectsExtraContainerInitContainerNameCollision(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.Spec.Worker.PodOverrides = &kelos.PodOverrides{
		ExtraContainers: []corev1.Container{
			{Name: "sidecar", Image: "helper:latest"},
		},
		ExtraInitContainers: []corev1.Container{
			{Name: "sidecar", Image: "helper:latest"},
		},
	}
	ws := newTestWorkspace("default")

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "appears in both extraContainers and extraInitContainers")
}

func TestWorkerPoolReconciler_UpdatesRuntimeClassName(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)
	ws := newTestWorkspace("default")

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"}}
	stsKey := types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}

	_, err := r.Reconcile(context.Background(), req)
	require.NoError(t, err)

	var sts appsv1.StatefulSet
	require.NoError(t, cl.Get(context.Background(), stsKey, &sts))
	assert.Nil(t, sts.Spec.Template.Spec.RuntimeClassName)

	// Setting the field on a running pool must roll the StatefulSet.
	require.NoError(t, cl.Get(context.Background(), req.NamespacedName, pool))
	pool.Spec.Worker.PodOverrides = &kelos.PodOverrides{RuntimeClassName: ptr.To("gvisor")}
	require.NoError(t, cl.Update(context.Background(), pool))

	_, err = r.Reconcile(context.Background(), req)
	require.NoError(t, err)

	require.NoError(t, cl.Get(context.Background(), stsKey, &sts))
	require.NotNil(t, sts.Spec.Template.Spec.RuntimeClassName)
	assert.Equal(t, "gvisor", *sts.Spec.Template.Spec.RuntimeClassName)
}

func TestWorkerPoolReconciler_CreatesService(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 2)
	ws := newTestWorkspace("default")

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var svc corev1.Service
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &svc)
	require.NoError(t, err)

	assert.Equal(t, corev1.ClusterIPNone, svc.Spec.ClusterIP)
	assert.Equal(t, workerPoolLabelsForTest("my-pool"), svc.Spec.Selector)
}

func TestWorkerPoolReconciler_UpdatesReplicas(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 3)
	ws := newTestWorkspace("default")

	existingSTS := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("my-pool"),
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas:    int32Ptr(2),
			ServiceName: "wp-my-pool",
			Selector: &metav1.LabelSelector{
				MatchLabels: workerPoolLabelsForTest("my-pool"),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: workerPoolLabelsForTest("my-pool")},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "worker-runner", Image: "test"}}},
			},
		},
	}

	existingSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("my-pool"),
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: corev1.ClusterIPNone,
			Selector:  workerPoolLabelsForTest("my-pool"),
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws, existingSTS, existingSvc).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var sts appsv1.StatefulSet
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts)
	require.NoError(t, err)
	assert.Equal(t, int32(3), *sts.Spec.Replicas)
}

func reconcileWorkerPoolStatefulSet(t *testing.T, objs ...client.Object) appsv1.StatefulSet {
	t.Helper()
	scheme := newWorkerPoolTestScheme()
	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(objs...).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var sts appsv1.StatefulSet
	require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts))
	return sts
}

func TestWorkerPoolReconciler_PVCRetentionPolicyUnsetOnCreate(t *testing.T) {
	pool := newTestWorkerPool("my-pool", "default", 1)

	sts := reconcileWorkerPoolStatefulSet(t, pool, newTestWorkspace("default"))

	assert.Nil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
}

func TestWorkerPoolReconciler_PVCRetentionPolicyPropagatedOnCreate(t *testing.T) {
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
	}

	sts := reconcileWorkerPoolStatefulSet(t, pool, newTestWorkspace("default"))

	assert.Equal(t, &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
	}, sts.Spec.PersistentVolumeClaimRetentionPolicy)
}

func TestWorkerPoolReconciler_PVCRetentionPolicyUpdatesExistingStatefulSet(t *testing.T) {
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}

	// Build the StatefulSet as the controller would for the same pool, but
	// with the API server's Retain/Retain default, so the retention policy is
	// the only difference.
	scheme := newWorkerPoolTestScheme()
	r := newWorkerPoolReconciler(fake.NewClientBuilder().WithScheme(scheme).Build(), scheme)
	ws := newTestWorkspace("default")
	existingSTS, err := r.buildStatefulSet(pool, "wp-my-pool", "wp-my-pool", &ws.Spec, nil)
	require.NoError(t, err)
	existingSTS.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}

	sts := reconcileWorkerPoolStatefulSet(t, pool, ws, existingSTS)

	assert.Equal(t, &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}, sts.Spec.PersistentVolumeClaimRetentionPolicy)
}

func TestWorkerPoolReconciler_PVCRetentionPolicyRevertsToDefaultWhenUnset(t *testing.T) {
	pool := newTestWorkerPool("my-pool", "default", 1)

	// The StatefulSet carries a Delete/Delete policy from an earlier pool spec;
	// the pool no longer sets one, so reconcile should clear it.
	scheme := newWorkerPoolTestScheme()
	r := newWorkerPoolReconciler(fake.NewClientBuilder().WithScheme(scheme).Build(), scheme)
	ws := newTestWorkspace("default")
	existingSTS, err := r.buildStatefulSet(pool, "wp-my-pool", "wp-my-pool", &ws.Spec, nil)
	require.NoError(t, err)
	existingSTS.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
	}

	sts := reconcileWorkerPoolStatefulSet(t, pool, ws, existingSTS)

	assert.Nil(t, sts.Spec.PersistentVolumeClaimRetentionPolicy)
}

func TestWorkerPoolReconciler_PVCRetentionPolicyOnlyUpdateEventNamesChange(t *testing.T) {
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}

	scheme := newWorkerPoolTestScheme()
	builder := newWorkerPoolReconciler(fake.NewClientBuilder().WithScheme(scheme).Build(), scheme)
	ws := newTestWorkspace("default")
	existingSTS, err := builder.buildStatefulSet(pool, "wp-my-pool", "wp-my-pool", &ws.Spec, nil)
	require.NoError(t, err)
	existingSTS.Spec.PersistentVolumeClaimRetentionPolicy = nil

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.WorkerPool{}).
		WithObjects(pool, ws, existingSTS).
		Build()
	recorder := record.NewFakeRecorder(10)
	r := newWorkerPoolReconciler(cl, scheme)
	r.Recorder = recorder
	_, err = r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	var events []string
	for len(recorder.Events) > 0 {
		events = append(events, <-recorder.Events)
	}
	assert.Contains(t, events, "Normal StatefulSetUpdated Updated StatefulSet wp-my-pool: PVC retention policy")
}

func TestPVCRetentionPolicyEqual_TreatsUnsetAsRetain(t *testing.T) {
	retainAll := &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenDeleted: appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
		WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
	}
	deleteOnScale := &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
		WhenScaled: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
	}

	assert.True(t, pvcRetentionPolicyEqual(nil, retainAll))
	assert.True(t, pvcRetentionPolicyEqual(&appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{}, retainAll))
	assert.False(t, pvcRetentionPolicyEqual(nil, deleteOnScale))
	assert.False(t, pvcRetentionPolicyEqual(retainAll, deleteOnScale))
}

func TestWorkerPoolReconciler_StatusPhases(t *testing.T) {
	tests := []struct {
		name          string
		replicas      int32
		stsReplicas   int32
		readyReplicas int32
		wantPhase     kelos.WorkerPoolPhase
	}{
		{
			name:          "Pending when both zero",
			replicas:      3,
			stsReplicas:   0,
			readyReplicas: 0,
			wantPhase:     kelos.WorkerPoolPhasePending,
		},
		{
			name:          "Scaling when partial",
			replicas:      3,
			stsReplicas:   3,
			readyReplicas: 1,
			wantPhase:     kelos.WorkerPoolPhaseScaling,
		},
		{
			name:          "Ready when all ready",
			replicas:      3,
			stsReplicas:   3,
			readyReplicas: 3,
			wantPhase:     kelos.WorkerPoolPhaseReady,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", tt.replicas)
			ws := newTestWorkspace("default")

			existingSTS := &appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "wp-my-pool",
					Namespace: "default",
					Labels:    workerPoolLabelsForTest("my-pool"),
				},
				Spec: appsv1.StatefulSetSpec{
					Replicas:    &tt.replicas,
					ServiceName: "wp-my-pool",
					Selector: &metav1.LabelSelector{
						MatchLabels: workerPoolLabelsForTest("my-pool"),
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{Labels: workerPoolLabelsForTest("my-pool")},
						Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "worker-runner", Image: "test"}}},
					},
				},
				Status: appsv1.StatefulSetStatus{
					Replicas:      tt.stsReplicas,
					ReadyReplicas: tt.readyReplicas,
				},
			}

			existingSvc := &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "wp-my-pool",
					Namespace: "default",
					Labels:    workerPoolLabelsForTest("my-pool"),
				},
				Spec: corev1.ServiceSpec{
					ClusterIP: corev1.ClusterIPNone,
					Selector:  workerPoolLabelsForTest("my-pool"),
				},
			}

			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.WorkerPool{}).
				WithObjects(pool, ws, existingSTS, existingSvc).
				Build()

			r := newWorkerPoolReconciler(cl, scheme)

			_, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
			})
			require.NoError(t, err)

			var updatedPool kelos.WorkerPool
			err = cl.Get(context.Background(), types.NamespacedName{Name: "my-pool", Namespace: "default"}, &updatedPool)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPhase, updatedPool.Status.Phase)
		})
	}
}

func TestWorkerPoolReconciler_AssignsTask(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 2)

	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-task",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "my-pool",
			},
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool-0",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("my-pool"),
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, newTestWorkspace("default"), task, pod).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
	})
	require.NoError(t, err)

	var updatedTask kelos.Task
	err = cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask)
	require.NoError(t, err)
	assert.Equal(t, "wp-my-pool-0", updatedTask.Status.PodName)
	assert.Equal(t, kelos.TaskPhasePending, updatedTask.Status.Phase)

	var updatedPod corev1.Pod
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool-0", Namespace: "default"}, &updatedPod)
	require.NoError(t, err)
	assert.Equal(t, "test-task", updatedPod.Annotations[kelos.AnnotationWorkerAssignedTask])
	assert.Empty(t, updatedPod.Annotations[kelos.AnnotationWorkerTaskStatus])
}

func TestWorkerPoolReconciler_TaskCompletionSucceeded(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)

	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-task",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "my-pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:   kelos.TaskPhaseRunning,
			PodName: "wp-my-pool-0",
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool-0",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("my-pool"),
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask: "test-task",
				kelos.AnnotationWorkerTaskStatus:   "succeeded",
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, task, pod).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	reads := 0
	r.podOutputReader = func(context.Context, string, string, string) ([]string, map[string]string) {
		reads++
		if reads == 1 {
			return nil, nil
		}
		return []string{"branch: feature/test"}, map[string]string{"branch": "feature/test"}
	}

	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
	})
	require.NoError(t, err)
	assert.Equal(t, outputRetryInterval, result.RequeueAfter)

	var updatedTask kelos.Task
	err = cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask)
	require.NoError(t, err)
	assert.Equal(t, kelos.TaskPhaseSucceeded, updatedTask.Status.Phase)
	assert.NotNil(t, updatedTask.Status.CompletionTime)
	assert.Empty(t, updatedTask.Status.Results)

	result, err = r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
	})
	require.NoError(t, err)
	assert.Zero(t, result.RequeueAfter)

	err = cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"branch": "feature/test"}, updatedTask.Status.Results)
	assert.Equal(t, 2, reads)
}

func TestWorkerPoolReconciler_TaskCompletionFailed(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)

	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-task",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "my-pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:   kelos.TaskPhaseRunning,
			PodName: "wp-my-pool-0",
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool-0",
			Namespace: "default",
			Labels:    workerPoolLabelsForTest("my-pool"),
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask:   "test-task",
				kelos.AnnotationWorkerTaskStatus:     "failed",
				kelos.AnnotationWorkerTaskFailReason: "OOM killed",
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, task, pod).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
	})
	require.NoError(t, err)

	var updatedTask kelos.Task
	err = cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask)
	require.NoError(t, err)
	assert.Equal(t, kelos.TaskPhaseFailed, updatedTask.Status.Phase)
	assert.Equal(t, "OOM killed", updatedTask.Status.Message)
	assert.NotNil(t, updatedTask.Status.CompletionTime)
}

// durationSampleCount returns the number of observations recorded by
// taskDurationSeconds for the given label values.
func durationSampleCount(t *testing.T, labels ...string) uint64 {
	t.Helper()
	observer, err := taskDurationSeconds.GetMetricWithLabelValues(labels...)
	require.NoError(t, err)
	var pb dto.Metric
	require.NoError(t, observer.(prometheus.Metric).Write(&pb))
	return pb.GetHistogram().GetSampleCount()
}

// TestWorkerPoolReconciler_CompleteTaskRecordsCompletionMetrics covers the
// WorkerPool completion path, which previously set the terminal phase without
// ever incrementing taskCompletedTotal or observing taskDurationSeconds, so
// every Task served by a WorkerPool was absent from both metrics.
func TestWorkerPoolReconciler_CompleteTaskRecordsCompletionMetrics(t *testing.T) {
	scheme := newWorkerPoolTestScheme()

	startTime := metav1.NewTime(time.Now().Add(-90 * time.Second))
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-task",
			Namespace: "default",
			Labels:    map[string]string{taskbuilder.SpawnerLabel: "wp-spawner"},
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "my-pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:     kelos.TaskPhaseRunning,
			PodName:   "wp-my-pool-0",
			StartTime: &startTime,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}).
		WithObjects(task).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	labels := []string{"default", AgentTypeClaudeCode, "wp-spawner", string(kelos.TaskPhaseSucceeded)}
	completedBefore := testutil.ToFloat64(taskCompletedTotal.WithLabelValues(labels...))
	durationBefore := durationSampleCount(t, labels...)

	require.NoError(t, r.completeTask(context.Background(), task, kelos.TaskPhaseSucceeded, ""))

	assert.Equal(t, completedBefore+1, testutil.ToFloat64(taskCompletedTotal.WithLabelValues(labels...)),
		"expected taskCompletedTotal to increment once on the transition to a terminal phase")
	assert.Equal(t, durationBefore+1, durationSampleCount(t, labels...),
		"expected taskDurationSeconds to record one observation")

	// completeTask is reachable again on a re-reconcile of an already-terminal
	// Task; it must not double-count.
	require.NoError(t, r.completeTask(context.Background(), task, kelos.TaskPhaseSucceeded, ""))

	assert.Equal(t, completedBefore+1, testutil.ToFloat64(taskCompletedTotal.WithLabelValues(labels...)),
		"expected no further taskCompletedTotal increment for an already-terminal Task")
	assert.Equal(t, durationBefore+1, durationSampleCount(t, labels...),
		"expected no further taskDurationSeconds observation for an already-terminal Task")
}

// TestWorkerPoolReconciler_CompleteTaskSkipsDurationWithoutStartTime ensures a
// Task that never recorded a start time still counts as completed.
func TestWorkerPoolReconciler_CompleteTaskSkipsDurationWithoutStartTime(t *testing.T) {
	scheme := newWorkerPoolTestScheme()

	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "no-start-task",
			Namespace: "default",
			Labels:    map[string]string{taskbuilder.SpawnerLabel: "no-start-spawner"},
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do something",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "my-pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:   kelos.TaskPhasePending,
			PodName: "wp-my-pool-0",
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}).
		WithObjects(task).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)

	labels := []string{"default", AgentTypeClaudeCode, "no-start-spawner", string(kelos.TaskPhaseFailed)}
	completedBefore := testutil.ToFloat64(taskCompletedTotal.WithLabelValues(labels...))
	durationBefore := durationSampleCount(t, labels...)

	require.NoError(t, r.completeTask(context.Background(), task, kelos.TaskPhaseFailed, "Worker pod was deleted"))

	assert.Equal(t, completedBefore+1, testutil.ToFloat64(taskCompletedTotal.WithLabelValues(labels...)))
	assert.Equal(t, durationBefore, durationSampleCount(t, labels...),
		"expected no duration observation when StartTime is nil")
}

func TestRequestWorkerPodTaskCancellationMarksAssignedTask(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool-0",
			Namespace: "default",
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask: "test-task",
				kelos.AnnotationWorkerTaskStatus:   "running",
			},
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(pod).
		Build()

	released, err := requestWorkerPodTaskCancellation(context.Background(), cl, pod, "test-task")
	require.NoError(t, err)
	assert.False(t, released)

	var updatedPod corev1.Pod
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool-0", Namespace: "default"}, &updatedPod)
	require.NoError(t, err)
	assert.Equal(t, "test-task", updatedPod.Annotations[kelos.AnnotationWorkerAssignedTask])
	assert.Equal(t, "running", updatedPod.Annotations[kelos.AnnotationWorkerTaskStatus])
	assert.Equal(t, "test-task", updatedPod.Annotations[kelos.AnnotationWorkerCancelTask])
}

func TestRequestWorkerPodTaskCancellationClearsTerminalAssignment(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-my-pool-0",
			Namespace: "default",
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask:   "test-task",
				kelos.AnnotationWorkerTaskStatus:     "failed",
				kelos.AnnotationWorkerTaskFailReason: "task was cancelled",
				kelos.AnnotationWorkerCancelTask:     "test-task",
			},
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(pod).
		Build()

	released, err := requestWorkerPodTaskCancellation(context.Background(), cl, pod, "test-task")
	require.NoError(t, err)
	assert.True(t, released)

	var updatedPod corev1.Pod
	err = cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool-0", Namespace: "default"}, &updatedPod)
	require.NoError(t, err)
	assert.NotContains(t, updatedPod.Annotations, kelos.AnnotationWorkerAssignedTask)
	assert.NotContains(t, updatedPod.Annotations, kelos.AnnotationWorkerTaskStatus)
	assert.NotContains(t, updatedPod.Annotations, kelos.AnnotationWorkerTaskFailReason)
	assert.NotContains(t, updatedPod.Annotations, kelos.AnnotationWorkerCancelTask)
	assert.Equal(t, "1", updatedPod.Annotations[kelos.AnnotationWorkerTasksCompleted])
}

func TestWorkerPoolReconciler_MapsWorkspaceChangesToWorkerPools(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	ws := newTestWorkspace("default")
	pool := newTestWorkerPool("matching-pool", "default", 1)
	other := newTestWorkerPool("other-pool", "default", 1)
	other.Spec.Worker.WorkspaceRef = &kelos.WorkspaceReference{Name: "other-workspace"}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(ws, pool, other).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	requests := r.findPoolsForWorkspace(context.Background(), ws)

	assert.ElementsMatch(t, []reconcileRequestName{{namespace: "default", name: "matching-pool"}}, requestNames(requests))
}

func TestWorkerPoolReconciler_MapsAgentConfigChangesToWorkerPools(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	agentConfig := &kelos.AgentConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "shared-config", Namespace: "default"},
	}
	pool := newTestWorkerPool("matching-pool", "default", 1)
	pool.Spec.Worker.AgentConfigRefs = []kelos.AgentConfigReference{{Name: "shared-config"}}
	other := newTestWorkerPool("other-pool", "default", 1)
	other.Spec.Worker.AgentConfigRefs = []kelos.AgentConfigReference{{Name: "other-config"}}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(agentConfig, pool, other).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	requests := r.findPoolsForAgentConfig(context.Background(), agentConfig)

	assert.ElementsMatch(t, []reconcileRequestName{{namespace: "default", name: "matching-pool"}}, requestNames(requests))
}

func TestWorkerPoolReconciler_MapsSecretChangesToWorkerPools(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "shared-secret", Namespace: "default"},
	}
	ws := newTestWorkspace("default")
	ws.Spec.SecretRef = &kelos.SecretReference{Name: "shared-secret"}
	workspacePool := newTestWorkerPool("workspace-pool", "default", 1)
	credentialsPool := newTestWorkerPool("credentials-pool", "default", 1)
	credentialsPool.Spec.Worker.Credentials = &kelos.Credentials{
		Type:      kelos.CredentialTypeAPIKey,
		SecretRef: &kelos.SecretReference{Name: "shared-secret"},
	}
	other := newTestWorkerPool("other-pool", "default", 1)
	other.Spec.Worker.WorkspaceRef = &kelos.WorkspaceReference{Name: "other-workspace"}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(secret, ws, workspacePool, credentialsPool, other).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	requests := r.findPoolsForSecret(context.Background(), secret)

	assert.ElementsMatch(t, []reconcileRequestName{
		{namespace: "default", name: "workspace-pool"},
		{namespace: "default", name: "credentials-pool"},
	}, requestNames(requests))
}

func TestWorkerTaskLogSegmentScopesOutputsToTask(t *testing.T) {
	logData := "---KELOS_TASK_START--- task-a\n" +
		"---KELOS_OUTPUTS_START---\n" +
		"old: output\n" +
		"---KELOS_OUTPUTS_END---\n" +
		"---KELOS_TASK_END--- task-a\n" +
		"---KELOS_TASK_START--- task-b\n" +
		"setup failed\n" +
		"---KELOS_TASK_END--- task-b\n"

	segment := workerTaskLogSegment(logData, "task-b")
	assert.Contains(t, segment, "setup failed")
	assert.NotContains(t, segment, "old: output")
	assert.Nil(t, ParseOutputs(segment))
}

func TestWorkerPoolReconciler_SkipsUnavailablePods(t *testing.T) {
	tests := []struct {
		name string
		pod  *corev1.Pod
	}{
		{
			name: "Pod not running",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "wp-my-pool-0",
					Namespace: "default",
					Labels:    workerPoolLabelsForTest("my-pool"),
				},
				Status: corev1.PodStatus{
					Phase: corev1.PodPending,
				},
			},
		},
		{
			name: "Pod has DeletionTimestamp",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "wp-my-pool-0",
					Namespace:         "default",
					Labels:            workerPoolLabelsForTest("my-pool"),
					DeletionTimestamp: &metav1.Time{},
					Finalizers:        []string{"test-finalizer"},
				},
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning,
				},
			},
		},
		{
			name: "Pod already has assigned task",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "wp-my-pool-0",
					Namespace: "default",
					Labels:    workerPoolLabelsForTest("my-pool"),
					Annotations: map[string]string{
						kelos.AnnotationWorkerAssignedTask: "other-task",
					},
				},
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", 1)

			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-task",
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Do something",
					WorkerPoolRef: &kelos.WorkerPoolReference{
						Name: "my-pool",
					},
				},
			}

			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
				WithObjects(pool, task, tt.pod).
				Build()

			r := newWorkerPoolReconciler(cl, scheme)

			result, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
			})
			require.NoError(t, err)
			assert.NotZero(t, result.RequeueAfter, "Expected requeue when no pods available")

			var updatedTask kelos.Task
			err = cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask)
			require.NoError(t, err)
			assert.Empty(t, updatedTask.Status.PodName)
		})
	}
}

func TestIsPodAvailable_EmptyAnnotationTreatedAsAvailable(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-pool-0",
			Namespace: "default",
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask: "",
			},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}
	assert.True(t, isPodAvailable(pod), "pod with empty assigned-task annotation should be available")

	pod.Annotations[kelos.AnnotationWorkerAssignedTask] = "some-task"
	assert.False(t, isPodAvailable(pod), "pod with non-empty assigned-task annotation should not be available")
}

func TestWorkerPoolReconciler_FindWorkerPoolTasksForBudgetOnlyBudgetBlocked(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	budget := &kelos.TaskBudget{ObjectMeta: metav1.ObjectMeta{Name: "budget", Namespace: "default"}}
	blocked := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "blocked", Namespace: "default"},
		Spec: kelos.TaskSpec{
			WorkerPoolRef: &kelos.WorkerPoolReference{Name: "pool"},
		},
		Status: kelos.TaskStatus{
			Phase: kelos.TaskPhaseWaiting,
			Conditions: []metav1.Condition{{
				Type:   "BudgetBlocked",
				Status: metav1.ConditionTrue,
			}},
		},
	}
	waitingOtherReason := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "waiting-other-reason", Namespace: "default"},
		Spec: kelos.TaskSpec{
			WorkerPoolRef: &kelos.WorkerPoolReference{Name: "pool"},
		},
		Status: kelos.TaskStatus{Phase: kelos.TaskPhaseWaiting},
	}
	jobBacked := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "job-backed", Namespace: "default"},
		Status: kelos.TaskStatus{
			Phase: kelos.TaskPhaseWaiting,
			Conditions: []metav1.Condition{{
				Type:   "BudgetBlocked",
				Status: metav1.ConditionTrue,
			}},
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}).
		WithObjects(budget, blocked, waitingOtherReason, jobBacked).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	requests := r.findWorkerPoolTasksForBudget(context.Background(), budget)
	require.Len(t, requests, 1)
	assert.Equal(t, types.NamespacedName{Name: "blocked", Namespace: "default"}, requests[0].NamespacedName)
}

func TestWorkerPoolReconciler_ClearsAssignmentWhenTaskRecordCreateFails(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	costUSD := resource.MustParse("1")
	pool := newTestWorkerPool("pool", "default", 1)
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: "default", UID: "task-uid"},
		Spec: kelos.TaskSpec{
			Prompt: "test",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:   kelos.TaskPhaseRunning,
			PodName: "wp-pool-0",
			Usage:   &kelos.TaskUsage{CostUSD: &costUSD},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-pool-0",
			Namespace: "default",
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask: "task-1",
				kelos.AnnotationWorkerTaskStatus:   "succeeded",
			},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, task, pod).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*kelos.TaskRecord); ok {
					return errors.New("transient taskrecord create failure")
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "task-1", Namespace: "default"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transient taskrecord create failure")

	var updatedPod corev1.Pod
	require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "wp-pool-0", Namespace: "default"}, &updatedPod))
	assert.Empty(t, updatedPod.Annotations[kelos.AnnotationWorkerAssignedTask])
}

func TestWorkerPoolReconciler_TerminalRetryClearsLeakedAssignment(t *testing.T) {
	scheme := newWorkerPoolTestScheme()
	costUSD := resource.MustParse("1")
	completionTime := metav1.Now()
	pool := newTestWorkerPool("pool", "default", 1)
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: "default", UID: "task-uid"},
		Spec: kelos.TaskSpec{
			Prompt: "test",
			WorkerPoolRef: &kelos.WorkerPoolReference{
				Name: "pool",
			},
		},
		Status: kelos.TaskStatus{
			Phase:          kelos.TaskPhaseSucceeded,
			PodName:        "wp-pool-0",
			CompletionTime: &completionTime,
			Usage:          &kelos.TaskUsage{CostUSD: &costUSD},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wp-pool-0",
			Namespace: "default",
			Annotations: map[string]string{
				kelos.AnnotationWorkerAssignedTask: "task-1",
				kelos.AnnotationWorkerTaskStatus:   "succeeded",
			},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, task, pod).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "task-1", Namespace: "default"},
	})
	require.NoError(t, err)

	var updatedPod corev1.Pod
	require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "wp-pool-0", Namespace: "default"}, &updatedPod))
	assert.Empty(t, updatedPod.Annotations[kelos.AnnotationWorkerAssignedTask])

	var record kelos.TaskRecord
	require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "task-uid", Namespace: "default"}, &record))
}

func TestPodTemplateSpecEqual_IgnoresAPIDefaults(t *testing.T) {
	gracePeriod := int64(30)
	desired := corev1.PodSpec{
		ServiceAccountName: WorkerRunnerServiceAccount,
		Containers:         []corev1.Container{{Name: kelos.AgentContainerName, Image: "agent:v1"}},
	}
	stored := desired.DeepCopy()
	stored.RestartPolicy = corev1.RestartPolicyAlways
	stored.DNSPolicy = corev1.DNSClusterFirst
	stored.SchedulerName = "default-scheduler"
	stored.TerminationGracePeriodSeconds = &gracePeriod

	assert.True(t, podTemplateSpecEqual(*stored, desired))

	changed := desired.DeepCopy()
	changed.Containers[0].Image = "agent:v2"
	assert.False(t, podTemplateSpecEqual(desired, *changed))
}

func TestWorkerPoolReconciler_MintsGitHubAppTokenSecret(t *testing.T) {
	// A GitHub App-backed workspace is now supported: the reconciler mints a
	// derived <pool>-github-token Secret and points the StatefulSet at it,
	// mounting the token as a file so refreshes propagate into running pods.
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	expiresAt := time.Now().Add(1 * time.Hour).UTC().Truncate(time.Second)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"token":      "ghs_minted_token",
			"expires_at": expiresAt.Format(time.RFC3339),
		})
	}))
	defer server.Close()

	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)

	ws := &kelos.Workspace{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace",
			Namespace: "default",
		},
		Spec: kelos.WorkspaceSpec{
			Repo: "https://github.com/example/repo.git",
			Ref:  "main",
			SecretRef: &kelos.SecretReference{
				Name: "github-app-secret",
			},
		},
	}

	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "github-app-secret",
			Namespace: "default",
		},
		Data: map[string][]byte{
			"appID":          []byte("12345"),
			"installationID": []byte("67890"),
			"privateKey":     keyPEM,
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, ws, appSecret).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	r.TokenClient = &githubapp.TokenClient{BaseURL: server.URL, Client: server.Client()}

	_, err = r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	// A derived token Secret was minted, owned by the pool, with the token
	// and refresh annotations.
	var tokenSecret corev1.Secret
	require.NoError(t, cl.Get(context.Background(),
		types.NamespacedName{Name: "my-pool-github-token", Namespace: "default"}, &tokenSecret))
	assert.Equal(t, "ghs_minted_token", tokenSecret.StringData["GITHUB_TOKEN"])
	assert.Equal(t, "github-app-secret", tokenSecret.Annotations["kelos.dev/github-app-secret"])
	assert.Equal(t, expiresAt.Format(time.RFC3339), tokenSecret.Annotations["kelos.dev/token-expires-at"])
	require.Len(t, tokenSecret.OwnerReferences, 1)
	assert.Equal(t, "my-pool", tokenSecret.OwnerReferences[0].Name)

	// The StatefulSet points at the derived Secret via the token-file volume
	// and exposes KELOS_GITHUB_TOKEN_FILE.
	var sts appsv1.StatefulSet
	require.NoError(t, cl.Get(context.Background(),
		types.NamespacedName{Name: workerPoolStatefulSetName("my-pool"), Namespace: "default"}, &sts))

	var tokenVolume *corev1.Volume
	for i := range sts.Spec.Template.Spec.Volumes {
		if sts.Spec.Template.Spec.Volumes[i].Name == GitHubTokenVolumeName {
			tokenVolume = &sts.Spec.Template.Spec.Volumes[i]
			break
		}
	}
	require.NotNil(t, tokenVolume, "expected token-file volume %q", GitHubTokenVolumeName)
	require.NotNil(t, tokenVolume.Secret)
	assert.Equal(t, "my-pool-github-token", tokenVolume.Secret.SecretName)

	main := sts.Spec.Template.Spec.Containers[0]
	assert.Contains(t, envValue(main.Env, "KELOS_GITHUB_TOKEN_FILE"), GitHubTokenMountPath)
	assert.True(t, hasVolumeMount(main.VolumeMounts, GitHubTokenVolumeName, GitHubTokenMountPath),
		"main container should mount the token file volume")
}

func TestWorkerPoolReconciler_RefusesForeignOwnedTokenSecret(t *testing.T) {
	// A Task and a WorkerPool can share a name in a namespace and both derive
	// <name>-github-token. If a derived token Secret named <pool>-github-token
	// already exists but is controlled by another resource, the reconciler must
	// refuse to refresh or mount it rather than clobber the other owner's token
	// and mis-tie garbage collection.
	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.UID = "pool-uid"

	ws := &kelos.Workspace{
		ObjectMeta: metav1.ObjectMeta{Name: "test-workspace", Namespace: "default"},
		Spec: kelos.WorkspaceSpec{
			Repo:      "https://github.com/example/repo.git",
			Ref:       "main",
			SecretRef: &kelos.SecretReference{Name: "github-app-secret"},
		},
	}

	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "github-app-secret", Namespace: "default"},
		Data: map[string][]byte{
			"appID":          []byte("12345"),
			"installationID": []byte("67890"),
			"privateKey":     []byte("-----BEGIN RSA PRIVATE KEY-----\nfake\n-----END RSA PRIVATE KEY-----"),
		},
	}

	// A pre-existing token Secret controlled by a Task of the same name.
	controller := true
	foreignToken := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-pool-github-token",
			Namespace: "default",
			Annotations: map[string]string{
				"kelos.dev/github-app-secret": "github-app-secret",
				"kelos.dev/token-expires-at":  time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: kelos.GroupVersion.String(),
				Kind:       "Task",
				Name:       "my-pool",
				UID:        "task-uid",
				Controller: &controller,
			}},
		},
		StringData: map[string]string{"GITHUB_TOKEN": "ghs_task_token"},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, ws, appSecret, foreignToken).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	r.TokenClient = &githubapp.TokenClient{}

	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not controlled by this WorkerPool")

	// The other owner's token was left untouched.
	var after corev1.Secret
	require.NoError(t, cl.Get(context.Background(),
		types.NamespacedName{Name: "my-pool-github-token", Namespace: "default"}, &after))
	require.Len(t, after.OwnerReferences, 1)
	assert.Equal(t, "task-uid", string(after.OwnerReferences[0].UID))
}

func TestWorkerPoolReconciler_ReMintsTokenOnWorkspaceSecretChange(t *testing.T) {
	// When an existing pool's Workspace switches from GitHub App Secret A to
	// Secret B, the derived <pool>-github-token Secret already exists, so the
	// mint path is skipped. The refresh path keys off the derived Secret's
	// kelos.dev/github-app-secret annotation, so without re-minting the pool
	// would keep serving the stale Secret A credential. The reconciler must
	// detect the annotation mismatch and re-mint from the current SecretRef.
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	expiresAt := time.Now().Add(1 * time.Hour).UTC().Truncate(time.Second)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"token":      "ghs_token_from_secret_b",
			"expires_at": expiresAt.Format(time.RFC3339),
		})
	}))
	defer server.Close()

	scheme := newWorkerPoolTestScheme()
	pool := newTestWorkerPool("my-pool", "default", 1)
	pool.UID = "pool-uid"

	// The Workspace now points at Secret B.
	ws := &kelos.Workspace{
		ObjectMeta: metav1.ObjectMeta{Name: "test-workspace", Namespace: "default"},
		Spec: kelos.WorkspaceSpec{
			Repo:      "https://github.com/example/repo.git",
			Ref:       "main",
			SecretRef: &kelos.SecretReference{Name: "github-app-secret-b"},
		},
	}

	appSecretB := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "github-app-secret-b", Namespace: "default"},
		Data: map[string][]byte{
			"appID":          []byte("12345"),
			"installationID": []byte("67890"),
			"privateKey":     keyPEM,
		},
	}

	// A pre-existing derived token Secret, controlled by the pool, minted from
	// the old Secret A and still far from expiry (so the refresh path alone
	// would not re-mint it).
	controller := true
	derived := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-pool-github-token",
			Namespace: "default",
			Annotations: map[string]string{
				"kelos.dev/github-app-secret": "github-app-secret-a",
				"kelos.dev/token-expires-at":  time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: kelos.GroupVersion.String(),
				Kind:       "WorkerPool",
				Name:       "my-pool",
				UID:        "pool-uid",
				Controller: &controller,
			}},
		},
		StringData: map[string]string{"GITHUB_TOKEN": "ghs_token_from_secret_a"},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
		WithObjects(pool, ws, appSecretB, derived).
		Build()

	r := newWorkerPoolReconciler(cl, scheme)
	r.TokenClient = &githubapp.TokenClient{BaseURL: server.URL, Client: server.Client()}

	_, err = r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
	})
	require.NoError(t, err)

	// The derived Secret was re-minted from Secret B: the token and the source
	// annotation both track the current workspace credential.
	var after corev1.Secret
	require.NoError(t, cl.Get(context.Background(),
		types.NamespacedName{Name: "my-pool-github-token", Namespace: "default"}, &after))
	assert.Equal(t, "ghs_token_from_secret_b", after.StringData["GITHUB_TOKEN"])
	assert.Equal(t, "github-app-secret-b", after.Annotations["kelos.dev/github-app-secret"])
}

func envValue(env []corev1.EnvVar, name string) string {
	for _, e := range env {
		if e.Name == name {
			return e.Value
		}
	}
	return ""
}

func hasVolumeMount(mounts []corev1.VolumeMount, name, path string) bool {
	for _, m := range mounts {
		if m.Name == name && m.MountPath == path {
			return true
		}
	}
	return false
}

func int32Ptr(v int32) *int32 { return &v }

type reconcileRequestName struct {
	namespace string
	name      string
}

func requestNames(requests []ctrl.Request) []reconcileRequestName {
	names := make([]reconcileRequestName, 0, len(requests))
	for _, request := range requests {
		names = append(names, reconcileRequestName{
			namespace: request.Namespace,
			name:      request.Name,
		})
	}
	return names
}

func TestWorkerPoolReconciler_RejectsRestrictedWorkspace(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*kelos.WorkspaceSpec)
		wantErr string
	}{
		{
			name:    "clone paths",
			mutate:  func(ws *kelos.WorkspaceSpec) { ws.Clone = &kelos.WorkspaceClone{Paths: []string{"docs"}} },
			wantErr: "workspace clone.paths is not supported by WorkerPools",
		},
		{
			name:    "gitDir Remove",
			mutate:  func(ws *kelos.WorkspaceSpec) { ws.Clone = &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirRemove} },
			wantErr: "workspace clone.gitDir Remove is not supported by WorkerPools",
		},
		{
			name:   "gitDir Keep",
			mutate: func(ws *kelos.WorkspaceSpec) { ws.Clone = &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirKeep} },
		},
		{
			name:    "agentGitHubToken None",
			mutate:  func(ws *kelos.WorkspaceSpec) { ws.AgentGitHubToken = kelos.WorkspaceAgentGitHubTokenNone },
			wantErr: "workspace agentGitHubToken None is not supported by WorkerPools",
		},
		{
			name:    "agentGitHubToken ReadOnly",
			mutate:  func(ws *kelos.WorkspaceSpec) { ws.AgentGitHubToken = kelos.WorkspaceAgentGitHubTokenReadOnly },
			wantErr: "workspace agentGitHubToken ReadOnly is not supported by WorkerPools",
		},
		{
			name:   "agentGitHubToken Token",
			mutate: func(ws *kelos.WorkspaceSpec) { ws.AgentGitHubToken = kelos.WorkspaceAgentGitHubTokenToken },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", 1)
			// A pool that was Ready before its Workspace became unsupported
			// must not keep reporting Ready.
			pool.Status.Phase = kelos.WorkerPoolPhaseReady
			ws := newTestWorkspace("default")
			tt.mutate(&ws.Spec)
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.WorkerPool{}).
				WithObjects(pool, ws).
				Build()

			r := newWorkerPoolReconciler(cl, scheme)
			_, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "my-pool", Namespace: "default"},
			})

			var sts appsv1.StatefulSet
			getErr := cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &sts)
			// An unsupported Workspace is not retried with backoff; the
			// Workspace watch re-enqueues the pool when it changes.
			require.NoError(t, err)
			if tt.wantErr == "" {
				require.NoError(t, getErr)
				return
			}
			assert.Error(t, getErr, "no StatefulSet should be created for an unsupported Workspace")

			// The rejection happens before any pool resources are touched.
			var svc corev1.Service
			assert.Error(t, cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool", Namespace: "default"}, &svc),
				"no Service should be created for an unsupported Workspace")

			events := r.Recorder.(*record.FakeRecorder).Events
			require.Len(t, events, 1)
			event := <-events
			assert.Contains(t, event, "Warning UnsupportedWorkspace Workspace test-workspace: "+tt.wantErr)

			var updated kelos.WorkerPool
			require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "my-pool", Namespace: "default"}, &updated))
			assert.Equal(t, kelos.WorkerPoolPhaseFailed, updated.Status.Phase)
			assert.Equal(t, "Workspace test-workspace: "+tt.wantErr, updated.Status.Message)
		})
	}
}

func TestWorkerPoolReconciler_AssignTaskChecksWorkspaceRestrictions(t *testing.T) {
	tests := []struct {
		name             string
		workspaceMissing bool
		agentGitHubToken kelos.WorkspaceAgentGitHubToken
		wantPhase        kelos.TaskPhase
		wantPod          string
		wantRequeueAfter time.Duration
	}{
		{name: "existing workers keep serving an unrestricted Workspace", agentGitHubToken: kelos.WorkspaceAgentGitHubTokenToken, wantPhase: kelos.TaskPhasePending, wantPod: "wp-my-pool-0", wantRequeueAfter: 10 * time.Second},
		{name: "existing workers stop taking Tasks once the Workspace is restricted", agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone, wantPhase: kelos.TaskPhaseFailed},
		{name: "existing workers reject a read-only Workspace", agentGitHubToken: kelos.WorkspaceAgentGitHubTokenReadOnly, wantPhase: kelos.TaskPhaseFailed},
		{name: "existing workers wait while the Workspace is missing", workspaceMissing: true, wantRequeueAfter: 5 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newWorkerPoolTestScheme()
			pool := newTestWorkerPool("my-pool", "default", 1)
			ws := newTestWorkspace("default")
			ws.Spec.AgentGitHubToken = tt.agentGitHubToken
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{Name: "test-task", Namespace: "default"},
				Spec: kelos.TaskSpec{
					Type:          AgentTypeClaudeCode,
					Prompt:        "Do something",
					WorkerPoolRef: &kelos.WorkerPoolReference{Name: "my-pool"},
				},
			}
			// A worker pod built before the Workspace changed.
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "wp-my-pool-0", Namespace: "default", Labels: workerPoolLabelsForTest("my-pool")},
				Status:     corev1.PodStatus{Phase: corev1.PodRunning},
			}
			objects := []client.Object{pool, task, pod}
			if !tt.workspaceMissing {
				objects = append(objects, ws)
			}
			cl := fake.NewClientBuilder().
				WithScheme(scheme).
				WithStatusSubresource(&kelos.Task{}, &kelos.WorkerPool{}).
				WithObjects(objects...).
				Build()

			result, err := newWorkerPoolReconciler(cl, scheme).Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "test-task", Namespace: "default"},
			})
			require.NoError(t, err)
			assert.Equal(t, tt.wantRequeueAfter, result.RequeueAfter)

			var updatedTask kelos.Task
			require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "test-task", Namespace: "default"}, &updatedTask))
			assert.Equal(t, tt.wantPhase, updatedTask.Status.Phase)
			assert.Equal(t, tt.wantPod, updatedTask.Status.PodName)

			var updatedPod corev1.Pod
			require.NoError(t, cl.Get(context.Background(), types.NamespacedName{Name: "wp-my-pool-0", Namespace: "default"}, &updatedPod))
			wantAssignment := ""
			if tt.wantPod != "" {
				wantAssignment = "test-task"
			}
			assert.Equal(t, wantAssignment, updatedPod.Annotations[kelos.AnnotationWorkerAssignedTask])
			if tt.wantPhase == kelos.TaskPhaseFailed {
				assert.Equal(t, "WorkerPool my-pool cannot run Tasks: Workspace test-workspace: workspace agentGitHubToken "+string(tt.agentGitHubToken)+" is not supported by WorkerPools", updatedTask.Status.Message)
			}
		})
	}
}

func TestWorkerPoolCopilotImage(t *testing.T) {
	pool := newTestWorkerPool("copilot-pool", "default", 1)
	pool.Spec.Worker.Type = "copilot"
	r := &WorkerPoolReconciler{CopilotImage: "ghcr.io/kelos-dev/copilot:v1", CopilotImagePullPolicy: corev1.PullAlways}
	sts, err := r.buildStatefulSet(pool, "wp-copilot-pool", "svc", &newTestWorkspace("default").Spec, nil)
	require.NoError(t, err)
	agent := sts.Spec.Template.Spec.Containers[0]
	assert.Equal(t, r.CopilotImage, agent.Image)
	assert.Equal(t, corev1.PullAlways, agent.ImagePullPolicy)
	assert.Equal(t, "copilot", envValue(agent.Env, "KELOS_AGENT_TYPE"))
	assertAgentProcessCommand(t, agent.Command, "/kelos/bin/kelos-worker-runner", true)
}
