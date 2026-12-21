package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/validation"
)

func newSessionSendCommand(cfg *ClientConfig) *cobra.Command {
	var consoleURL, tokenFile string
	var immediate bool
	command := &cobra.Command{
		Use:   "send NAME MESSAGE",
		Short: "Send a message to a ready Session through the Console",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, text := args[0], args[1]
			id, err := sendSessionMessage(cmd.Context(), consoleURL, tokenFile, cfg.ResolveNamespace(), name, text, immediate)
			if err != nil {
				return fmt.Errorf("sending message to Session %q: %w", name, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Session %q accepted message %s\n", name, id)
			return nil
		},
	}
	command.Flags().StringVar(&consoleURL, "console-url", "", "Console origin (required)")
	command.Flags().StringVar(&tokenFile, "token-file", "", "File containing a Console sender token (required)")
	command.Flags().BoolVar(&immediate, "immediate", false, "Send immediately as with Ctrl+Enter")
	return command
}

func sendSessionMessage(ctx context.Context, consoleURL, tokenFile, namespace, name, text string, immediate bool) (string, error) {
	target, err := url.Parse(consoleURL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil ||
		(target.Path != "" && target.Path != "/") || target.RawQuery != "" || target.ForceQuery || target.Fragment != "" {
		return "", errors.New("--console-url must be an HTTP or HTTPS origin")
	}
	if len(validation.IsDNS1123Label(namespace)) != 0 || len(validation.IsDNS1123Subdomain(name)) != 0 || strings.TrimSpace(text) == "" {
		return "", errors.New("a valid namespace, Session name and nonempty message are required")
	}
	if tokenFile == "" {
		return "", errors.New("--token-file is required")
	}
	data, err := os.ReadFile(tokenFile)
	if err != nil {
		return "", err
	}
	token := strings.TrimRight(string(data), "\r\n")
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return "", errors.New("invalid sender token")
	}
	body, err := json.Marshal(map[string]any{"text": text, "immediate": immediate})
	if err != nil {
		return "", err
	}
	target.Path = "/api/sessions/" + namespace + "/" + name + "/messages"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	client := http.Client{
		Timeout:       40 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		return "", fmt.Errorf("Console returned HTTP %d", response.StatusCode)
	}
	var receipt struct {
		RequestID string `json:"requestId"`
		Status    string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&receipt); err != nil || receipt.Status != "accepted" || receipt.RequestID == "" {
		return "", errors.New("invalid message receipt from Console")
	}
	return receipt.RequestID, nil
}
