package controller

import (
	"testing"

	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestWorkloadRoleBindings(t *testing.T) {
	for _, kind := range []string{"Role", "ClusterRole"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			cl := fake.NewClientBuilder().Build()
			scoped := kind == "Role"
			spawner := &TaskSpawnerReconciler{Client: cl, NamespacedRBAC: scoped}
			pool := &WorkerPoolReconciler{Client: cl, NamespacedRBAC: scoped}
			for range 2 {
				require.NoError(t, spawner.ensureSpawnerRBAC(ctx, "team-a"))
				require.NoError(t, pool.ensureWorkerRBAC(ctx, "team-a"))
			}
			for _, name := range []string{"kelos-spawner", "kelos-worker-runner"} {
				var binding rbacv1.RoleBinding
				require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "team-a", Name: name}, &binding))
				require.Equal(t, rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: kind, Name: name + "-role"}, binding.RoleRef)
			}

			spawner.NamespacedRBAC = !scoped
			pool.NamespacedRBAC = !scoped
			require.ErrorContains(t, spawner.ensureSpawnerRBAC(ctx, "team-a"), "RoleBinding team-a/kelos-spawner must reference")
			require.ErrorContains(t, pool.ensureWorkerRBAC(ctx, "team-a"), "RoleBinding team-a/kelos-worker-runner must reference")
		})
	}
}
