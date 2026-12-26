package cli

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func connectMCP(t *testing.T, reader client.Reader) *mcp.ClientSession {
	t.Helper()
	server, err := newMCPServer(reader, "team")
	require.NoError(t, err)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { ss.Close() })

	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(t.Context(), ct, &mcp.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	require.NoError(t, err)
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestMCPReadTools(t *testing.T) {
	session := testSession("office", "team")
	session.Spec.InitialPrompt = "private instructions"
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "audit", Namespace: "team"},
		Spec:       kelos.TaskSpec{Prompt: "private instructions"},
		Status:     kelos.TaskStatus{Phase: kelos.TaskPhaseRunning, Message: "private details"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		session, task, testSession("hidden", "other"),
		&kelos.Session{ObjectMeta: metav1.ObjectMeta{Name: "startup", Namespace: "team"}},
		&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "startup", Namespace: "team"}},
		&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "hidden", Namespace: "other"}},
	).Build()
	cs := connectMCP(t, cl)

	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		require.NotNil(t, tool.Annotations)
		require.True(t, tool.Annotations.ReadOnlyHint)
	}
	require.ElementsMatch(t, []string{"list_sessions", "get_session", "get_task"}, names)

	for _, tt := range []struct {
		tool string
		args map[string]string
		want string
	}{
		{"list_sessions", map[string]string{}, `{"sessions":[{"name":"office","phase":"Ready"},{"name":"startup","phase":"Unknown"}]}`},
		{"get_session", map[string]string{"name": "office"}, `{"name":"office","phase":"Ready"}`},
		{"get_task", map[string]string{"name": "audit"}, `{"name":"audit","phase":"Running"}`},
		{"get_session", map[string]string{"name": "startup"}, `{"name":"startup","phase":"Unknown"}`},
		{"get_task", map[string]string{"name": "startup"}, `{"name":"startup","phase":"Unknown"}`},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
			require.NoError(t, err)
			require.False(t, result.IsError)
			data, err := json.Marshal(result.StructuredContent)
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(data))
			require.Len(t, result.Content, 1)
			require.JSONEq(t, tt.want, result.Content[0].(*mcp.TextContent).Text)
		})
	}

	for _, tt := range []struct {
		tool string
		args map[string]string
		want string
	}{
		{"list_sessions", map[string]string{"namespace": "other"}, "namespace"},
		{"get_session", map[string]string{"name": "office", "namespace": "other"}, "namespace"},
		{"get_task", map[string]string{}, "name"},
		{"get_session", map[string]string{"name": ""}, "invalid session name"},
		{"get_task", map[string]string{"name": "../hidden"}, "invalid task name"},
		{"get_session", map[string]string{"name": "hidden"}, "session hidden: not found"},
		{"get_task", map[string]string{"name": "hidden"}, "task hidden: not found"},
	} {
		result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
		require.NoError(t, err)
		require.True(t, result.IsError, "%s %v", tt.tool, tt.args)
		require.Nil(t, result.StructuredContent)
		require.Contains(t, result.Content[0].(*mcp.TextContent).Text, tt.want)
	}
}

func TestMCPEmptyList(t *testing.T) {
	cs := connectMCP(t, fake.NewClientBuilder().WithScheme(scheme).Build())
	result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_sessions"})
	require.NoError(t, err)
	require.Equal(t, map[string]any{"sessions": []any{}}, result.StructuredContent)
}

func TestMCPInvalidNamespace(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	for _, namespace := range []string{"", "team/other", ".."} {
		_, err := newMCPServer(cl, namespace)
		require.Error(t, err)
	}
}

func TestMCPRedactsKubernetesErrors(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return apierrors.NewForbidden(kelos.Resource("tasks"), "audit", errors.New("private details"))
		},
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return errors.New("private details")
		},
	}).Build()
	cs := connectMCP(t, cl)
	for _, tt := range []struct {
		tool string
		args map[string]string
		want string
	}{
		{"get_task", map[string]string{"name": "audit"}, "getting task audit: access denied"},
		{"list_sessions", map[string]string{}, "listing sessions: Kubernetes request failed"},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			result, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
			require.NoError(t, err)
			require.True(t, result.IsError)
			require.Nil(t, result.StructuredContent)
			require.Len(t, result.Content, 1)
			require.Equal(t, tt.want, result.Content[0].(*mcp.TextContent).Text)
		})
	}
}
