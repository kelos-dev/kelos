package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"

	"github.com/kelos-dev/kelos/internal/sessionartifact"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
	clientset "github.com/kelos-dev/kelos/pkg/generated/clientset/versioned"
	clientv1alpha2 "github.com/kelos-dev/kelos/pkg/generated/clientset/versioned/typed/api/v1alpha2"
)

func selfCopy(destination string) error {
	source, err := os.Executable()
	if err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--self-copy" {
		if err := selfCopy(os.Args[2]); err != nil {
			fmt.Fprintf(os.Stderr, "Self-copy failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: kelos-session-runtime <serve|health|client|send|attachment|artifact>")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "agora-mcp":
		if err := loadAgoraMailbox().ServeMCP(context.Background(), &mcp.StdioTransport{}); err != nil {
			fmt.Fprintln(os.Stderr, "Agora MCP connection failed")
			os.Exit(1)
		}
	case "serve":
		runServe()
	case "health":
		runHealth()
	case "client":
		runClient()
	case "send":
		var request sessionruntime.ClientRequest
		if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
			fmt.Fprintf(os.Stderr, "Reading Session message failed: %v\n", err)
			os.Exit(1)
		}
		if err := sessionruntime.SendMessage(envOrDefault("KELOS_SESSION_SOCKET", sessionruntime.DefaultSocketPath), request); err != nil {
			fmt.Fprintf(os.Stderr, "Sending Session message failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(request.RequestID)
	case "attachment":
		runAttachment()
	case "artifact":
		if len(os.Args) == 4 && os.Args[2] == "export" {
			if err := sessionartifact.Export(os.Args[3], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "Cannot export artifact")
				os.Exit(1)
			}
			return
		}
		flags := flag.NewFlagSet("artifact publish", flag.ExitOnError)
		key := flags.String("name", "default", "Session-local artifact name")
		flags.Usage = func() {
			fmt.Fprintln(os.Stderr, "Usage: kelos-session-runtime artifact publish [--name NAME] PAGE.html")
			flags.PrintDefaults()
		}
		if len(os.Args) < 3 || os.Args[2] != "publish" {
			flags.Usage()
			os.Exit(2)
		}
		flags.Parse(os.Args[3:])
		if flags.NArg() != 1 {
			flags.Usage()
			os.Exit(2)
		}
		client, name, podUID, err := sessionClientFromEnvironment()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		path, err := sessionartifact.Publish(context.Background(), client, name, podUID, *key, flags.Arg(0))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Publishing artifact %q for Session %q failed: %v\n", *key, name, err)
			os.Exit(1)
		}
		fmt.Println(path)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n", os.Args[1])
		os.Exit(2)
	}
}

func runAttachment() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: kelos-session-runtime attachment <put|get|workspace-image>")
		os.Exit(2)
	}
	store, err := sessionruntime.NewAttachmentStore(envOrDefault("KELOS_SESSION_STATE_DIR", sessionruntime.DefaultStateDir))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Creating Session attachment store failed: %v\n", err)
		os.Exit(1)
	}
	switch os.Args[2] {
	case "put":
		flags := flag.NewFlagSet("attachment put", flag.ExitOnError)
		name := flags.String("name", "", "Original attachment file name")
		_ = flags.Parse(os.Args[3:])
		if *name == "" {
			fmt.Fprintln(os.Stderr, "Attachment name must not be empty")
			os.Exit(2)
		}
		attachment, err := store.Put(*name, os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Storing Session attachment failed: %v\n", err)
			os.Exit(1)
		}
		if err := json.NewEncoder(os.Stdout).Encode(attachment); err != nil {
			fmt.Fprintf(os.Stderr, "Writing Session attachment metadata failed: %v\n", err)
			os.Exit(1)
		}
	case "get", "workspace-image":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "Expected one attachment ID or workspace image path")
			os.Exit(2)
		}
		var attachment sessionruntime.Attachment
		var data *os.File
		if os.Args[2] == "workspace-image" {
			workingDir := envOrDefault("KELOS_SESSION_WORKING_DIR", sessionruntime.DefaultWorkingDir)
			attachment, data, err = sessionruntime.OpenWorkspaceImage(workingDir, os.Args[3])
		} else {
			attachment, data, err = store.Open(os.Args[3])
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Opening Session attachment failed: %v\n", err)
			os.Exit(1)
		}
		defer data.Close()
		if err := json.NewEncoder(os.Stdout).Encode(attachment); err != nil {
			fmt.Fprintf(os.Stderr, "Writing Session attachment metadata failed: %v\n", err)
			os.Exit(1)
		}
		if _, err := io.CopyN(os.Stdout, data, attachment.SizeBytes); err != nil {
			fmt.Fprintf(os.Stderr, "Writing Session attachment data failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Unknown attachment command %q\n", os.Args[2])
		os.Exit(2)
	}
}

func loadAgoraMailbox() *sessionruntime.AgoraMailbox {
	const dir = "/var/run/secrets/kelos-agora/"
	endpoint, err := os.ReadFile(dir + "url")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot read Agora endpoint")
		os.Exit(1)
	}
	token, err := os.ReadFile(dir + "token")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot read Agora token")
		os.Exit(1)
	}
	ca, err := os.ReadFile(dir + "ca.crt")
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "Cannot read Agora ca.crt")
		os.Exit(1)
	}
	mailbox, err := sessionruntime.NewAgoraMailbox(string(endpoint), string(token), ca)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Invalid Agora mailbox configuration")
		os.Exit(1)
	}
	return mailbox
}

func runServe() {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	agora := flags.Bool("agora", false, "Receive messages from the mounted Session mailbox")
	_ = flags.Parse(os.Args[2:])
	agentType := os.Getenv("KELOS_AGENT_TYPE")
	if agentType == "" {
		fmt.Fprintln(os.Stderr, "Invalid configuration: KELOS_AGENT_TYPE must be set")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	sessionClient, sessionName, podUID, err := sessionClientFromEnvironment()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid configuration: %v\n", err)
		os.Exit(1)
	}
	publisher, err := sessionruntime.NewSessionStatusPublisher(sessionClient, sessionName, podUID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid configuration: %v\n", err)
		os.Exit(1)
	}
	config := sessionruntime.Config{
		SocketPath:           envOrDefault("KELOS_SESSION_SOCKET", sessionruntime.DefaultSocketPath),
		StateDir:             envOrDefault("KELOS_SESSION_STATE_DIR", sessionruntime.DefaultStateDir),
		WorkingDir:           envOrDefault("KELOS_SESSION_WORKING_DIR", sessionruntime.DefaultWorkingDir),
		AgentType:            agentType,
		Model:                os.Getenv("KELOS_MODEL"),
		Effort:               os.Getenv("KELOS_EFFORT"),
		PluginDir:            os.Getenv("KELOS_PLUGIN_DIR"),
		Environment:          os.Environ(),
		PublishSessionStatus: publisher,
		SessionName:          sessionName,
		PodUID:               podUID,
		SessionClient:        sessionClient,
	}
	if *agora {
		config.Agora = loadAgoraMailbox()
	}
	if err := sessionruntime.Run(ctx, config); err != nil {
		fmt.Fprintf(os.Stderr, "Session runtime failed: %v\n", err)
		os.Exit(1)
	}
}

func sessionClientFromEnvironment() (clientv1alpha2.SessionInterface, string, types.UID, error) {
	sessionName := os.Getenv("KELOS_SESSION_NAME")
	namespace := os.Getenv("KELOS_SESSION_NAMESPACE")
	podUID := types.UID(os.Getenv("KELOS_SESSION_POD_UID"))
	if sessionName == "" || namespace == "" || podUID == "" {
		return nil, "", "", fmt.Errorf("KELOS_SESSION_NAME, KELOS_SESSION_NAMESPACE, and KELOS_SESSION_POD_UID must be set")
	}
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, "", "", fmt.Errorf("loading in-cluster Kubernetes configuration: %w", err)
	}
	client, err := clientset.NewForConfig(config)
	if err != nil {
		return nil, "", "", fmt.Errorf("creating Kubernetes client: %w", err)
	}
	return client.ApiV1alpha2().Sessions(namespace), sessionName, podUID, nil
}

func runHealth() {
	flags := flag.NewFlagSet("health", flag.ExitOnError)
	socket := flags.String("socket", envOrDefault("KELOS_SESSION_SOCKET", sessionruntime.DefaultSocketPath), "Session runtime socket")
	_ = flags.Parse(os.Args[2:])
	if err := sessionruntime.Health(*socket); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runClient() {
	flags := flag.NewFlagSet("client", flag.ExitOnError)
	socket := flags.String("socket", envOrDefault("KELOS_SESSION_SOCKET", sessionruntime.DefaultSocketPath), "Session runtime socket")
	_ = flags.Parse(os.Args[2:])
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	err := sessionruntime.RunJSONClient(ctx, *socket)
	if err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "Session client failed: %v\n", err)
		os.Exit(1)
	}
}
