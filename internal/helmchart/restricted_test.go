package helmchart

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestRenderRestricted(t *testing.T) {
	live := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	data, err := render(manifests.ChartFS, "kelos-system", map[string]interface{}{
		"watchNamespaces":   []interface{}{"team-a", "team-b"},
		"admissionWebhooks": map[string]interface{}{"enabled": false},
		"consoleServer":     consoleOIDCValues(),
		"podMonitor":        map[string]interface{}{"enabled": true, "spawners": map[string]interface{}{"enabled": true}},
	}, crdClientProvider{client: live})
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Actions()) != 0 {
		t.Fatalf("unexpected cluster lookups: %v", live.Actions())
	}
	output := string(data)
	for _, bad := range []string{"ClusterRole", "clusterroles", "- subjectaccessreviews", "resources: [namespaces]", "kelos-telemetry", "kind: Certificate", "kind: Issuer", "kelos-webhook", "9443", "webhook-cert", "any: true"} {
		if strings.Contains(output, bad) {
			t.Errorf("unexpected %q in restricted installation", bad)
		}
	}
	for _, want := range []string{"--admission-webhooks=false", "--default-namespace=team-a", "- localsubjectaccessreviews", `matchNames: ["team-a","team-b"]`} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, name := range []string{"kelos-controller-manager", "kelos-console-server"} {
		if !strings.Contains(extractResource(t, output, "Deployment", name), "--watch-namespaces=team-a,team-b") {
			t.Errorf("missing watch scope on %s", name)
		}
	}
	objects := decodeObjects(t, data)
	for _, obj := range objects {
		if obj.GetNamespace() == "" {
			t.Errorf("cluster-scoped %s/%s", obj.GetKind(), obj.GetName())
		}
	}
	for _, ns := range []string{"team-a", "team-b"} {
		for _, name := range []string{"kelos-controller-role", "kelos-spawner-role", "kelos-worker-runner-role", "kelos-console-server-role", "kelos-console-user", "kelos-console-admin"} {
			found := false
			for _, role := range objectsOfKind(objects, "Role") {
				if role.GetName() == name && role.GetNamespace() == ns {
					found = true
				}
			}
			if !found {
				t.Errorf("missing Role %s/%s", ns, name)
			}
		}
	}
}

func TestRenderScopeOptions(t *testing.T) {
	for _, test := range []struct {
		name    string
		values  map[string]interface{}
		wantErr string
	}{
		{"invalid namespace", map[string]interface{}{"watchNamespaces": []interface{}{"team-a", ""}}, "watchNamespaces"},
		{"duplicate namespace", map[string]interface{}{"watchNamespaces": []interface{}{"team-a", "team-a"}}, "watchNamespaces"},
		{"invalid type", map[string]interface{}{"watchNamespaces": "team-a"}, "watchNamespaces"},
		{"default outside scope", map[string]interface{}{"watchNamespaces": []interface{}{"team-a"}, "consoleServer": map[string]interface{}{"enabled": true, "secretName": "token", "defaultNamespace": "other"}}, "defaultNamespace"},
		{"slack", map[string]interface{}{"watchNamespaces": []interface{}{"team-a"}, "slackServer": map[string]interface{}{"enabled": true}}, "watchNamespaces"},
		{"invalid admission", map[string]interface{}{"admissionWebhooks": map[string]interface{}{"enabled": "false"}}, "admissionWebhooks"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Render(manifests.ChartFS, test.values)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("expected error mentioning %q, got %v", test.wantErr, err)
			}
		})
	}
}

func TestRenderScopeAndAdmissionIndependent(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		values := map[string]interface{}{"admissionWebhooks": map[string]interface{}{"enabled": scoped}}
		if scoped {
			values["watchNamespaces"] = []interface{}{"team-a", "team-b"}
		}
		data, err := render(manifests.ChartFS, "kelos-control", values, nil)
		if err != nil {
			t.Fatal(err)
		}
		objects := decodeObjects(t, data)
		if scoped {
			findObject(t, objects, "Role", "kelos-controller-role")
			obj := findObject(t, objects, "ValidatingWebhookConfiguration", "kelos-validating-webhook-configuration.kelos-control")
			var config admissionv1.ValidatingWebhookConfiguration
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &config); err != nil {
				t.Fatal(err)
			}
			if len(config.Webhooks) != 1 {
				t.Fatalf("expected one TaskBudget webhook, got %d", len(config.Webhooks))
			}
			selector, err := metav1.LabelSelectorAsSelector(config.Webhooks[0].NamespaceSelector)
			if err != nil {
				t.Fatal(err)
			}
			for ns, want := range map[string]bool{"team-a": true, "team-b": true, "kelos-control": false, "excluded": false} {
				if selector.Matches(labels.Set{corev1.LabelMetadataName: ns}) != want {
					t.Errorf("webhook selector %q should match namespace %q = %t", selector, ns, want)
				}
			}
		} else {
			findObject(t, objects, "ClusterRole", "kelos-controller-role")
			findObject(t, objects, "ClusterRole", "kelos-spawner-role")
			findObject(t, objects, "ClusterRoleBinding", "kelos-controller-rolebinding")
			if len(objectsOfKind(objects, "ValidatingWebhookConfiguration")) != 0 {
				t.Fatal("admission webhook still enabled")
			}
		}
	}
}

func TestMinimalCRDs(t *testing.T) {
	data, err := os.ReadFile("../manifests/minimal/install-crd-minimal.yaml")
	if err != nil {
		t.Fatal(err)
	}
	minimal := decodeObjects(t, data)
	full := decodeObjects(t, manifests.InstallCRD)
	if len(minimal) != len(full) {
		t.Fatalf("minimal CRD count = %d, want %d", len(minimal), len(full))
	}
	for _, crd := range full {
		expected := crd.Object["spec"].(map[string]interface{})
		versions := expected["versions"].([]interface{})
		if len(versions) != 1 {
			t.Fatalf("%s requires a single storage version", crd.GetName())
		}
		version := versions[0].(map[string]interface{})
		delete(version, "additionalPrinterColumns")
		version["schema"] = map[string]interface{}{"openAPIV3Schema": map[string]interface{}{"type": "object", "x-kubernetes-preserve-unknown-fields": true}}
		got := findObject(t, minimal, "CustomResourceDefinition", crd.GetName())
		if !reflect.DeepEqual(got.Object["spec"], expected) || len(got.GetAnnotations()) != 0 {
			t.Errorf("unexpected minimal definition for %s: %+v", crd.GetName(), got.Object)
		}
	}
}

type deploymentClientProvider struct {
	client dynamic.Interface
}

func (p deploymentClientProvider) GetClientFor(apiVersion, kind string) (dynamic.NamespaceableResourceInterface, bool, error) {
	return p.client.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}), true, nil
}

func TestScopedUpgradeProtectsOwnedNamespace(t *testing.T) {
	chart, err := loadChart(manifests.ChartFS)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]interface{}{"watchNamespaces": []interface{}{"team-a"}, "admissionWebhooks": map[string]interface{}{"enabled": false}}
	if err := chartutil.ProcessDependenciesWithMerge(chart, values); err != nil {
		t.Fatal(err)
	}
	vals, err := chartutil.ToRenderValues(chart, values, chartutil.ReleaseOptions{Name: "kelos", Namespace: "kelos-system", IsUpgrade: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	scheme := runtime.NewScheme()
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, scoped := range []bool{true, false} {
		deployment := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "kelos-system", Name: "kelos-controller-manager"}}
		container := corev1.Container{Name: "manager", Args: []string{"--leader-elect"}}
		if scoped {
			container.Args = append(container.Args, "--watch-namespaces=team-a")
		}
		deployment.Spec.Template.Spec.Containers = []corev1.Container{container}
		_, err := engine.RenderWithClientProvider(chart, vals, deploymentClientProvider{client: dynamicfake.NewSimpleDynamicClient(scheme, deployment)})
		if scoped && err != nil {
			t.Fatal(err)
		}
		if !scoped && (err == nil || !strings.Contains(err.Error(), "can delete its Namespace")) {
			t.Fatalf("expected unsafe upgrade to fail, got %v", err)
		}
	}
}
