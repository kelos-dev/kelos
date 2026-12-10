package helmchart

import (
	"slices"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	sigyaml "sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestRender_WebhookRoleCanCreateTaskPipelines(t *testing.T) {
	vals := map[string]interface{}{
		"webhookServer": map[string]interface{}{
			"sources": map[string]interface{}{
				"generic": map[string]interface{}{
					"enabled":    true,
					"secretName": "generic-webhook-secret",
				},
			},
		},
	}
	data, err := Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	var role rbacv1.ClusterRole
	if err := sigyaml.Unmarshal([]byte(extractResource(t, string(data), "ClusterRole", "kelos-webhook-role")), &role); err != nil {
		t.Fatalf("parsing kelos-webhook-role: %v", err)
	}
	for _, verb := range []string{"create", "get"} {
		allowed := false
		for _, rule := range role.Rules {
			if slices.Contains(rule.APIGroups, "kelos.dev") && slices.Contains(rule.Resources, "taskpipelines") && slices.Contains(rule.Verbs, verb) {
				allowed = true
			}
		}
		if !allowed {
			t.Errorf("kelos-webhook-role does not allow %s on taskpipelines, rules: %#v", verb, role.Rules)
		}
	}
}
