package controller

import (
	"context"
	"fmt"

	coordinationv1 "k8s.io/api/coordination/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func spawnerElectionName(ts *kelos.TaskSpawner) string {
	return "kelos-poller-" + ts.Name
}

func (r *TaskSpawnerReconciler) ensureSpawnerElection(ctx context.Context, ts *kelos.TaskSpawner) error {
	meta := metav1.ObjectMeta{Name: spawnerElectionName(ts), Namespace: ts.Namespace}
	// Precreate the Lease so the pollers only need permission to renew this named lock.
	for _, resource := range []client.Object{
		&coordinationv1.Lease{ObjectMeta: meta},
		&rbacv1.Role{ObjectMeta: meta},
		&rbacv1.RoleBinding{ObjectMeta: meta},
	} {
		_, err := controllerutil.CreateOrUpdate(ctx, r.Client, resource, func() error {
			if resource.GetResourceVersion() != "" && !metav1.IsControlledBy(resource, ts) {
				return fmt.Errorf("%T %s already exists with a different owner", resource, meta.Name)
			}
			switch obj := resource.(type) {
			case *coordinationv1.Lease:
				if obj.Labels == nil {
					obj.Labels = make(map[string]string)
				}
				obj.Labels["kelos.dev/component"] = "spawner"
			case *rbacv1.Role:
				obj.Rules = []rbacv1.PolicyRule{{
					APIGroups: []string{coordinationv1.GroupName}, Resources: []string{"leases"},
					ResourceNames: []string{meta.Name}, Verbs: []string{"get", "update"},
				}}
			case *rbacv1.RoleBinding:
				obj.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: meta.Name}
				obj.Subjects = []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: SpawnerServiceAccount, Namespace: meta.Namespace}}
			}
			return controllerutil.SetControllerReference(ts, resource, r.Scheme)
		})
		if err != nil {
			return fmt.Errorf("reconciling TaskSpawner %s election resource %T: %w", ts.Name, resource, err)
		}
	}
	return nil
}
