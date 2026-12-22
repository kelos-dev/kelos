package helmchart

import (
	"testing"

	"github.com/stretchr/testify/require"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	"sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestResultsHelm(t *testing.T) {
	values := map[string]any{"resultsStorage": map[string]any{"backends": []any{map[string]any{"name": "primary", "type": "gcs", "gcs": map[string]any{"bucket": "example-results"}}}}, "controllerServiceAccountAnnotations": map[string]any{"iam.gke.io/gcp-service-account": "example@example.iam.gserviceaccount.com"}}
	data, err := Render(manifests.ChartFS, values)
	require.NoError(t, err)
	require.Contains(t, string(data), "--results-backends=")
	require.Contains(t, string(data), "example-results")
	require.Contains(t, string(data), "iam.gke.io/gcp-service-account")
	var webhook admissionregistrationv1.MutatingWebhookConfiguration
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "MutatingWebhookConfiguration", "kelos-results-worker")), &webhook))
	require.Len(t, webhook.Webhooks, 1)
	w := webhook.Webhooks[0]
	require.Equal(t, "true", w.ObjectSelector.MatchLabels["kelos.dev/results-worker"])
	require.Equal(t, []string{"pods"}, w.Rules[0].Resources)
	require.Equal(t, []admissionregistrationv1.OperationType{admissionregistrationv1.Create}, w.Rules[0].Operations)
	values["admissionWebhooks"] = map[string]any{"enabled": false}
	data, err = Render(manifests.ChartFS, values)
	require.NoError(t, err)
	require.NotContains(t, string(data), "/mutate-results-worker")
}
