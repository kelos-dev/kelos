package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/distribution/reference"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	cradmission "sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/admission"
	"github.com/kelos-dev/kelos/internal/controller"
	"github.com/kelos-dev/kelos/internal/conversion"
	"github.com/kelos-dev/kelos/internal/githubapp"
	"github.com/kelos-dev/kelos/internal/logging"
	"github.com/kelos-dev/kelos/internal/telemetry"
	"github.com/kelos-dev/kelos/internal/version"
	"github.com/kelos-dev/kelos/internal/watchscope"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(kelos.AddToScheme(scheme))
}

func validateImageVersion(imageVersion string) error {
	if strings.TrimSpace(imageVersion) == "" {
		return fmt.Errorf("--version must not be empty")
	}
	named, err := reference.ParseNormalizedNamed("example.com/image")
	if err != nil {
		return err
	}
	if _, err := reference.WithTag(named, imageVersion); err != nil {
		return fmt.Errorf("invalid --version %q: %w", imageVersion, err)
	}
	return nil
}

func imageForVersion(image, imageVersion string) (string, error) {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return "", err
	}
	if !reference.IsNameOnly(named) {
		return image, nil
	}
	tagged, err := reference.WithTag(named, imageVersion)
	if err != nil {
		return "", err
	}
	return reference.FamiliarString(tagged), nil
}

func cacheOptions(namespaces []string) cache.Options {
	options := cache.Options{
		// Node heartbeats also use Leases. Cache only the locks Kelos reconciles.
		ByObject: map[client.Object]cache.ByObject{
			&coordinationv1.Lease{}: {Label: labels.SelectorFromSet(labels.Set{"kelos.dev/component": "spawner"})},
		},
	}
	if len(namespaces) > 0 {
		options.DefaultNamespaces = make(map[string]cache.Config, len(namespaces))
		for _, name := range namespaces {
			options.DefaultNamespaces[name] = cache.Config{}
		}
	}
	return options
}

func main() {
	var metricsAddr string
	var watchNamespaces watchscope.Namespaces
	var admissionWebhooks bool
	var resultsConfig string
	var enableLeaderElection bool
	var probeAddr string
	var kelosVersion string
	var claudeCodeImage string
	var claudeCodeImagePullPolicy string
	var codexImage string
	var codexImagePullPolicy string
	var geminiImage string
	var geminiImagePullPolicy string
	var openCodeImage string
	var openCodeImagePullPolicy string
	var cursorImage string
	var cursorImagePullPolicy string
	var copilotImage string
	var copilotImagePullPolicy string
	var spawnerReplicas int
	var ghproxyReplicas int
	var spawnerImage string
	var spawnerImagePullPolicy string
	var spawnerResourceRequests string
	var spawnerResourceLimits string
	var ghProxyImage string
	var ghProxyImagePullPolicy string
	var ghProxyResourceRequests string
	var ghProxyResourceLimits string
	var ghProxyCacheTTL time.Duration
	var telemetryReport bool
	var telemetryEndpoint string
	var telemetryEnvironment string
	var telemetryNamespace string
	var codexAuthRefresherSchedule string
	var workerRunnerImage string
	var workerRunnerImagePullPolicy string
	var agoraURL string
	var sessionRuntimeImage string
	var sessionRuntimeImagePullPolicy string

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.Var(&watchNamespaces, "watch-namespaces", "Comma-separated namespaces to reconcile using namespace-local Roles. Omit for all namespaces.")
	flag.StringVar(&resultsConfig, "results-backends", "[]", "JSON list of named external results storage backends.")
	flag.BoolVar(&admissionWebhooks, "admission-webhooks", true, "Serve admission webhooks.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.StringVar(&kelosVersion, "version", version.Version, "The shared tag applied to untagged managed images.")
	flag.StringVar(&claudeCodeImage, "claude-code-image", controller.ClaudeCodeImageRepository, "The image repository or tagged image to use for Claude Code agent containers.")
	flag.StringVar(&claudeCodeImagePullPolicy, "claude-code-image-pull-policy", "", "The image pull policy for Claude Code agent containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&codexImage, "codex-image", controller.CodexImageRepository, "The image repository or tagged image to use for Codex agent containers.")
	flag.StringVar(&codexImagePullPolicy, "codex-image-pull-policy", "", "The image pull policy for Codex agent containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&geminiImage, "gemini-image", controller.GeminiImageRepository, "The image repository or tagged image to use for Gemini CLI agent containers.")
	flag.StringVar(&geminiImagePullPolicy, "gemini-image-pull-policy", "", "The image pull policy for Gemini CLI agent containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&openCodeImage, "opencode-image", controller.OpenCodeImageRepository, "The image repository or tagged image to use for OpenCode agent containers.")
	flag.StringVar(&openCodeImagePullPolicy, "opencode-image-pull-policy", "", "The image pull policy for OpenCode agent containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&cursorImage, "cursor-image", controller.CursorImageRepository, "The image repository or tagged image to use for Cursor CLI agent containers.")
	flag.StringVar(&cursorImagePullPolicy, "cursor-image-pull-policy", "", "The image pull policy for Cursor CLI agent containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&copilotImage, "copilot-image", controller.CopilotImageRepository, "The image repository or tagged image to use for GitHub Copilot CLI agent containers.")
	flag.StringVar(&copilotImagePullPolicy, "copilot-image-pull-policy", "", "The image pull policy for GitHub Copilot CLI agent containers (e.g., Always, Never, IfNotPresent).")
	flag.IntVar(&spawnerReplicas, "spawner-replicas", controller.DefaultServiceReplicas, "Number of pods per spawner Deployment.")
	flag.IntVar(&ghproxyReplicas, "ghproxy-replicas", controller.DefaultServiceReplicas, "Number of pods per ghproxy Deployment.")
	flag.StringVar(&spawnerImage, "spawner-image", controller.SpawnerImageRepository, "The image repository or tagged image to use for spawner Deployments.")
	flag.StringVar(&spawnerImagePullPolicy, "spawner-image-pull-policy", "", "The image pull policy for spawner Deployments (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&spawnerResourceRequests, "spawner-resource-requests", "", "Resource requests for spawner containers as comma-separated name=value pairs (e.g., cpu=250m,memory=512Mi).")
	flag.StringVar(&spawnerResourceLimits, "spawner-resource-limits", "", "Resource limits for spawner containers as comma-separated name=value pairs (e.g., cpu=1,memory=1Gi).")
	flag.StringVar(&ghProxyImage, "ghproxy-image", controller.GHProxyImageRepository, "The image repository or tagged image to use for workspace ghproxy Deployments.")
	flag.StringVar(&ghProxyImagePullPolicy, "ghproxy-image-pull-policy", "", "The image pull policy for workspace ghproxy Deployments (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&ghProxyResourceRequests, "ghproxy-resource-requests", "", "Resource requests for workspace ghproxy containers as comma-separated name=value pairs (e.g., cpu=50m,memory=64Mi).")
	flag.StringVar(&ghProxyResourceLimits, "ghproxy-resource-limits", "", "Resource limits for workspace ghproxy containers as comma-separated name=value pairs (e.g., cpu=200m,memory=128Mi).")
	flag.DurationVar(&ghProxyCacheTTL, "ghproxy-cache-ttl", 0, "Cache TTL for workspace ghproxy instances (e.g., 30s, 1m). When set, passed as --cache-ttl to ghproxy containers. Zero means use the ghproxy default (15s).")
	flag.BoolVar(&telemetryReport, "telemetry-report", false, "Run a one-shot telemetry report and exit.")
	flag.StringVar(&telemetryEndpoint, "telemetry-endpoint", telemetry.DefaultPostHogEndpoint, "The PostHog endpoint for sending telemetry reports.")
	flag.StringVar(&telemetryEnvironment, "telemetry-environment", "production", "The environment label for telemetry reports (e.g., production, development).")
	flag.StringVar(&telemetryNamespace, "telemetry-namespace", "", "The namespace that stores the telemetry installation ID. Required with --telemetry-report.")
	flag.StringVar(&codexAuthRefresherSchedule, "codex-auth-refresher-schedule", controller.DefaultCodexAuthRefreshSchedule, "Cron schedule for managed Codex OAuth refresher CronJobs.")
	flag.StringVar(&workerRunnerImage, "worker-runner-image", controller.WorkerRunnerImageRepository, "The image repository or tagged image to use for worker-runner containers in WorkerPool StatefulSets.")
	flag.StringVar(&workerRunnerImagePullPolicy, "worker-runner-image-pull-policy", "", "The image pull policy for worker-runner containers (e.g., Always, Never, IfNotPresent).")
	flag.StringVar(&sessionRuntimeImage, "session-runtime-image", controller.SessionRuntimeImageRepository, "The image repository or tagged image used to inject the runtime into Session Pods.")
	flag.StringVar(&sessionRuntimeImagePullPolicy, "session-runtime-image-pull-policy", "", "The image pull policy for the Session runtime image (e.g., Always, Never, IfNotPresent).")

	opts, applyVerbosity := logging.SetupZapOptions(flag.CommandLine)
	flag.StringVar(&agoraURL, "agora-url", "", "Enable native Session mailboxes at this HTTPS Agora base URL.")
	flag.Parse()
	var agora *controller.AgoraProvisioner
	var agoraCA []byte
	if ca, ok := os.LookupEnv("KELOS_AGORA_CA_CRT"); ok {
		agoraCA = []byte(ca)
	}
	if token := os.Getenv("KELOS_AGORA_PROVISIONING_TOKEN"); agoraURL != "" || token != "" || agoraCA != nil {
		var err error
		agora, err = controller.NewAgoraProvisioner(agoraURL, token, agoraCA)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	if len(watchNamespaces) > 0 && telemetryReport {
		fmt.Fprintln(os.Stderr, "Error: --telemetry-report requires cluster-wide access")
		os.Exit(1)
	}

	if err := applyVerbosity(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if err := validateImageVersion(kelosVersion); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	imageFlags := []struct {
		name  string
		value *string
	}{
		{name: "claude-code-image", value: &claudeCodeImage},
		{name: "codex-image", value: &codexImage},
		{name: "gemini-image", value: &geminiImage},
		{name: "opencode-image", value: &openCodeImage},
		{name: "cursor-image", value: &cursorImage},
		{name: "copilot-image", value: &copilotImage},
		{name: "spawner-image", value: &spawnerImage},
		{name: "ghproxy-image", value: &ghProxyImage},
		{name: "worker-runner-image", value: &workerRunnerImage},
		{name: "session-runtime-image", value: &sessionRuntimeImage},
	}
	for _, imageFlag := range imageFlags {
		resolved, err := imageForVersion(*imageFlag.value, kelosVersion)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: invalid --%s %q: %v\n", imageFlag.name, *imageFlag.value, err)
			os.Exit(1)
		}
		*imageFlag.value = resolved
	}

	if spawnerReplicas < 1 || spawnerReplicas > math.MaxInt32 {
		fmt.Fprintln(os.Stderr, "Error: --spawner-replicas must be a positive int32")
		os.Exit(1)
	}
	if ghproxyReplicas < 1 || ghproxyReplicas > math.MaxInt32 {
		fmt.Fprintln(os.Stderr, "Error: --ghproxy-replicas must be a positive int32")
		os.Exit(1)
	}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(opts)))

	// Parse resource flags.
	var spawnerResources *corev1.ResourceRequirements
	requests, err := controller.ParseResourceList(spawnerResourceRequests)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing --spawner-resource-requests: %v\n", err)
		os.Exit(1)
	}
	limits, err := controller.ParseResourceList(spawnerResourceLimits)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing --spawner-resource-limits: %v\n", err)
		os.Exit(1)
	}
	if requests != nil || limits != nil {
		spawnerResources = &corev1.ResourceRequirements{
			Requests: requests,
			Limits:   limits,
		}
	}
	var ghProxyResources *corev1.ResourceRequirements
	ghProxyRequests, err := controller.ParseResourceList(ghProxyResourceRequests)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing --ghproxy-resource-requests: %v\n", err)
		os.Exit(1)
	}
	ghProxyLimits, err := controller.ParseResourceList(ghProxyResourceLimits)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing --ghproxy-resource-limits: %v\n", err)
		os.Exit(1)
	}
	if ghProxyRequests != nil || ghProxyLimits != nil {
		ghProxyResources = &corev1.ResourceRequirements{
			Requests: ghProxyRequests,
			Limits:   ghProxyLimits,
		}
	}
	if telemetryReport {
		if telemetryNamespace == "" {
			fmt.Fprintln(os.Stderr, "Error: --telemetry-namespace is required with --telemetry-report")
			os.Exit(1)
		}
		log := ctrl.Log.WithName("telemetry")
		cfg := ctrl.GetConfigOrDie()

		c, err := client.New(cfg, client.Options{Scheme: scheme})
		if err != nil {
			setupLog.Error(err, "Unable to create client for telemetry")
			os.Exit(1)
		}

		clientset, err := kubernetes.NewForConfig(cfg)
		if err != nil {
			setupLog.Error(err, "Unable to create clientset for telemetry")
			os.Exit(1)
		}

		phClient, err := telemetry.NewPostHogClient(telemetryEndpoint)
		if err != nil {
			setupLog.Error(err, "Unable to create PostHog client")
			os.Exit(1)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := telemetry.Run(ctx, log, c, clientset, phClient, telemetryEnvironment, telemetryNamespace); err != nil {
			setupLog.Error(err, "Telemetry report failed")
			os.Exit(1)
		}
		os.Exit(0)
	}
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Cache:                  cacheOptions(watchNamespaces),
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "kelos-controller-leader-election",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	metrics.Registry.MustRegister(controller.NewSessionUsageCollector(mgr.GetCache()))
	clientset, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		setupLog.Error(err, "unable to create Kubernetes clientset")
		os.Exit(1)
	}

	backends, err := controller.NewResultsBackends(context.Background(), resultsConfig, admissionWebhooks)
	if err != nil {
		setupLog.Error(err, "Unable to configure results storage")
		os.Exit(1)
	}
	jobBuilder := controller.NewJobBuilder()
	jobBuilder.ClaudeCodeImage = claudeCodeImage
	jobBuilder.ClaudeCodeImagePullPolicy = corev1.PullPolicy(claudeCodeImagePullPolicy)
	jobBuilder.CodexImage = codexImage
	jobBuilder.CodexImagePullPolicy = corev1.PullPolicy(codexImagePullPolicy)
	jobBuilder.GeminiImage = geminiImage
	jobBuilder.GeminiImagePullPolicy = corev1.PullPolicy(geminiImagePullPolicy)
	jobBuilder.OpenCodeImage = openCodeImage
	jobBuilder.OpenCodeImagePullPolicy = corev1.PullPolicy(openCodeImagePullPolicy)
	jobBuilder.CursorImage = cursorImage
	jobBuilder.CursorImagePullPolicy = corev1.PullPolicy(cursorImagePullPolicy)
	jobBuilder.CopilotImage = copilotImage
	jobBuilder.CopilotImagePullPolicy = corev1.PullPolicy(copilotImagePullPolicy)
	if err = (&controller.TaskReconciler{
		ResultsBackends: backends,
		Client:          mgr.GetClient(),
		Scheme:          mgr.GetScheme(),
		JobBuilder:      jobBuilder,
		Clientset:       clientset,
		TokenClient:     githubapp.NewTokenClient(),
		Recorder:        mgr.GetEventRecorderFor("kelos-controller"),
		BranchLocker:    controller.NewBranchLocker(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Task")
		os.Exit(1)
	}
	if err = (&controller.TaskPipelineReconciler{
		ResultsBackends: backends,
		Client:          mgr.GetClient(),
		Scheme:          mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Unable to create controller", "controller", "TaskPipeline")
		os.Exit(1)
	}
	if err = (&controller.SessionReconciler{
		Agora:                         agora,
		Client:                        mgr.GetClient(),
		Scheme:                        mgr.GetScheme(),
		JobBuilder:                    jobBuilder,
		SessionRuntimeImage:           sessionRuntimeImage,
		SessionRuntimeImagePullPolicy: corev1.PullPolicy(sessionRuntimeImagePullPolicy),
		Recorder:                      mgr.GetEventRecorderFor("kelos-controller"),
		TokenClient:                   githubapp.NewTokenClient(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Unable to create controller", "controller", "Session")
		os.Exit(1)
	}
	if err = (&controller.SessionSpawnerReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Unable to create controller", "controller", "SessionSpawner")
		os.Exit(1)
	}

	deploymentBuilder := controller.NewDeploymentBuilder()
	deploymentBuilder.Replicas = int32(spawnerReplicas)
	deploymentBuilder.SpawnerImage = spawnerImage
	deploymentBuilder.SpawnerImagePullPolicy = corev1.PullPolicy(spawnerImagePullPolicy)
	deploymentBuilder.SpawnerResources = spawnerResources
	workspaceProxyBuilder := controller.NewWorkspaceGHProxyBuilder()
	workspaceProxyBuilder.Replicas = int32(ghproxyReplicas)
	workspaceProxyBuilder.GHProxyImage = ghProxyImage
	workspaceProxyBuilder.GHProxyImagePullPolicy = corev1.PullPolicy(ghProxyImagePullPolicy)
	workspaceProxyBuilder.GHProxyResources = ghProxyResources
	workspaceProxyBuilder.GHProxyCacheTTL = ghProxyCacheTTL
	if err = (&controller.WorkspaceReconciler{
		Client:       mgr.GetClient(),
		Scheme:       mgr.GetScheme(),
		ProxyBuilder: workspaceProxyBuilder,
		Recorder:     mgr.GetEventRecorderFor("kelos-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Workspace")
		os.Exit(1)
	}
	if err = (&controller.TaskSpawnerReconciler{
		NamespacedRBAC:    len(watchNamespaces) > 0,
		Client:            mgr.GetClient(),
		Scheme:            mgr.GetScheme(),
		DeploymentBuilder: deploymentBuilder,
		Recorder:          mgr.GetEventRecorderFor("kelos-controller"),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "TaskSpawner")
		os.Exit(1)
	}
	if err = (&controller.WebhookGatewayReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "WebhookGateway")
		os.Exit(1)
	}
	refresherBuilder := controller.NewCodexAuthRefresherBuilder()
	refresherBuilder.Schedule = codexAuthRefresherSchedule
	refresherBuilder.CodexImage = codexImage
	refresherBuilder.ImagePullPolicy = corev1.PullPolicy(codexImagePullPolicy)
	if err = (&controller.CodexAuthRefresherReconciler{
		Client:  mgr.GetClient(),
		Scheme:  mgr.GetScheme(),
		Builder: refresherBuilder,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "CodexAuthRefresher")
		os.Exit(1)
	}
	if err = (&controller.TaskBudgetReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "TaskBudget")
		os.Exit(1)
	}
	if err = (&controller.TaskRecordReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "TaskRecord")
		os.Exit(1)
	}
	if err = (&controller.WorkerPoolReconciler{
		ResultsBackends:             backends,
		NamespacedRBAC:              len(watchNamespaces) > 0,
		Client:                      mgr.GetClient(),
		Scheme:                      mgr.GetScheme(),
		Recorder:                    mgr.GetEventRecorderFor("kelos-controller"),
		Clientset:                   clientset,
		TokenClient:                 githubapp.NewTokenClient(),
		WorkerRunnerImage:           workerRunnerImage,
		WorkerRunnerImagePullPolicy: corev1.PullPolicy(workerRunnerImagePullPolicy),
		ClaudeCodeImage:             claudeCodeImage,
		ClaudeCodeImagePullPolicy:   corev1.PullPolicy(claudeCodeImagePullPolicy),
		CodexImage:                  codexImage,
		CodexImagePullPolicy:        corev1.PullPolicy(codexImagePullPolicy),
		GeminiImage:                 geminiImage,
		GeminiImagePullPolicy:       corev1.PullPolicy(geminiImagePullPolicy),
		OpenCodeImage:               openCodeImage,
		OpenCodeImagePullPolicy:     corev1.PullPolicy(openCodeImagePullPolicy),
		CursorImage:                 cursorImage,
		CursorImagePullPolicy:       corev1.PullPolicy(cursorImagePullPolicy),
		CopilotImage:                copilotImage,
		CopilotImagePullPolicy:      corev1.PullPolicy(copilotImagePullPolicy),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "WorkerPool")
		os.Exit(1)
	}

	// Conversion registrations share the /convert endpoint and dispatch by GVK.
	registrations := conversion.WebhookRegistrations()
	for _, registration := range registrations {
		if err := ctrl.NewWebhookManagedBy(mgr, registration.Object).
			WithConverter(registration.Converter).
			Complete(); err != nil {
			setupLog.Error(err, "unable to create conversion webhook", "object", fmt.Sprintf("%T", registration.Object))
			os.Exit(1)
		}
	}

	if admissionWebhooks {
		mgr.GetWebhookServer().Register("/mutate-results-worker", &cradmission.Webhook{Handler: &admission.ResultsWorker{}})
		if err := ctrl.NewWebhookManagedBy(mgr, &kelos.TaskBudget{}).
			WithValidator(&admission.TaskBudgetValidator{}).
			Complete(); err != nil {
			setupLog.Error(err, "unable to create validating webhook", "object", "TaskBudget")
			os.Exit(1)
		}
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	readyName, readyCheck := "ping", healthz.Ping
	if admissionWebhooks || len(registrations) > 0 {
		readyName, readyCheck = "webhook", mgr.GetWebhookServer().StartedChecker()
	}
	if err := mgr.AddReadyzCheck(readyName, readyCheck); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
