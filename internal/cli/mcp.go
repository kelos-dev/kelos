package cli

import (
	"cmp"
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/version"
)

func newMCPCommand(cfg *ClientConfig) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Serve read-only Session and Task status tools over MCP stdio",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, namespace, err := cfg.NewClient()
			if err != nil {
				return err
			}
			server, err := newMCPServer(cl, namespace)
			if err != nil {
				return err
			}
			return server.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}

type mcpName struct {
	Name string `json:"name"`
}

type mcpStatus struct {
	Name  string `json:"name"`
	Phase string `json:"phase"`
}

func newMCPStatus(name, phase string) mcpStatus {
	return mcpStatus{Name: name, Phase: cmp.Or(phase, "Unknown")}
}

type mcpSessionList struct {
	Sessions []mcpStatus `json:"sessions"`
}

func newMCPServer(reader client.Reader, namespace string) (*mcp.Server, error) {
	// An empty namespace would list Sessions across all namespaces.
	if len(validation.IsDNS1123Label(namespace)) != 0 {
		return nil, fmt.Errorf("invalid MCP namespace %q", namespace)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "kelos", Version: version.Version}, nil)
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_sessions",
		Description: "List Session names and phases in the configured namespace.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, mcpSessionList, error) {
		var list kelos.SessionList
		if err := reader.List(ctx, &list, client.InNamespace(namespace)); err != nil {
			return nil, mcpSessionList{}, fmt.Errorf("listing sessions: %s", mcpReadError(err))
		}
		out := mcpSessionList{Sessions: make([]mcpStatus, len(list.Items))}
		for i, session := range list.Items {
			out.Sessions[i] = newMCPStatus(session.Name, string(session.Status.Phase))
		}
		return nil, out, nil
	})

	get := func(ctx context.Context, kind, name string, obj client.Object) error {
		if len(validation.IsDNS1123Subdomain(name)) != 0 {
			return fmt.Errorf("invalid %s name %q", kind, name)
		}
		if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, obj); err != nil {
			return fmt.Errorf("getting %s %s: %s", kind, name, mcpReadError(err))
		}
		return nil
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_session",
		Description: "Get a Session's phase by name in the configured namespace.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpName) (*mcp.CallToolResult, mcpStatus, error) {
		var session kelos.Session
		err := get(ctx, "session", in.Name, &session)
		return nil, newMCPStatus(session.Name, string(session.Status.Phase)), err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_task",
		Description: "Get a Task's phase by name in the configured namespace.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpName) (*mcp.CallToolResult, mcpStatus, error) {
		var task kelos.Task
		err := get(ctx, "task", in.Name, &task)
		return nil, newMCPStatus(task.Name, string(task.Status.Phase)), err
	})
	return server, nil
}

// Kubernetes error messages may contain data outside the tool's output schema.
func mcpReadError(err error) string {
	switch {
	case apierrors.IsNotFound(err):
		return "not found"
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return "access denied"
	default:
		return "Kubernetes request failed"
	}
}
