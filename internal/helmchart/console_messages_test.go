package helmchart

import (
	"strings"
	"testing"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestRenderConsoleMessageSenders(t *testing.T) {
	console := map[string]interface{}{"enabled": true, "secretName": "console-token", "messageSendersSecret": "agent-senders"}
	data, err := Render(manifests.ChartFS, map[string]interface{}{"consoleServer": console})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--message-senders-file=/var/run/secrets/kelos-message-senders/senders.json",
		"mountPath: /var/run/secrets/kelos-message-senders", `secretName: "agent-senders"`, "key: senders.json",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
	proxy := consoleOIDCValues()
	proxy["messageSendersSecret"] = "agent-senders"
	if _, err := Render(manifests.ChartFS, map[string]interface{}{"consoleServer": proxy}); err == nil {
		t.Fatal("sender tokens accepted with proxy authentication")
	}
}
