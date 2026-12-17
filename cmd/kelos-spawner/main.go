package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/kelos-dev/agora"
	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/contextfetch"
	"github.com/kelos-dev/kelos/internal/githubapp"
	"github.com/kelos-dev/kelos/internal/logging"
	"github.com/kelos-dev/kelos/internal/reporting"
	"github.com/kelos-dev/kelos/internal/source"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(kelos.AddToScheme(scheme))
}

func main() {
	var name string
	var namespace string
	var githubOwner string
	var githubRepo string
	var ghProxyURL string
	var githubAPIBaseURL string
	var githubToken string
	var githubAppID string
	var githubAppInstallationID string
	var githubAppPrivateKey string
	var agoraSecretName string
	var jiraBaseURL string
	var jiraProject string
	var jiraJQL string
	var oneShot bool
	var electionID string
	var metricsAddr string

	flag.StringVar(&name, "taskspawner-name", "", "Name of the TaskSpawner to manage")
	flag.StringVar(&namespace, "taskspawner-namespace", "", "Namespace of the TaskSpawner")
	flag.StringVar(&githubOwner, "github-owner", "", "GitHub repository owner")
	flag.StringVar(&githubRepo, "github-repo", "", "GitHub repository name")
	flag.StringVar(&ghProxyURL, "gh-proxy-url", "", "Workspace ghproxy base URL for GitHub read requests")
	flag.StringVar(&githubAPIBaseURL, "github-api-base-url", "", "GitHub API base URL for enterprise servers (e.g. https://github.example.com/api/v3)")
	flag.StringVar(&githubToken, "github-token", "", "GitHub personal access token (env: GITHUB_TOKEN)")
	flag.StringVar(&githubAppID, "github-app-id", "", "GitHub App ID for installation token generation (env: GITHUB_APP_ID)")
	flag.StringVar(&githubAppInstallationID, "github-app-installation-id", "", "GitHub App installation ID (env: GITHUB_APP_INSTALLATION_ID)")
	flag.StringVar(&githubAppPrivateKey, "github-app-private-key", "", "GitHub App private key in PEM format (env: GITHUB_APP_PRIVATE_KEY)")
	flag.StringVar(&agoraSecretName, "agora-secret-name", "", "Secret supplying AGORA_URL and AGORA_TOKEN")
	flag.StringVar(&jiraBaseURL, "jira-base-url", "", "Jira instance base URL (e.g. https://mycompany.atlassian.net)")
	flag.StringVar(&jiraProject, "jira-project", "", "Jira project key")
	flag.StringVar(&jiraJQL, "jira-jql", "", "Optional JQL filter for Jira issues")
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metrics endpoint binds to.")
	flag.StringVar(&electionID, "leader-election-id", "", "Name of the Lease for this polling TaskSpawner")
	flag.BoolVar(&oneShot, "one-shot", false, "Run a single discovery cycle and exit (used by CronJob)")

	opts, applyVerbosity := logging.SetupZapOptions(flag.CommandLine)
	flag.Parse()

	if err := applyVerbosity(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	logger := zap.New(zap.UseFlagOptions(opts))
	ctrl.SetLogger(logger)
	log := ctrl.Log.WithName("spawner")

	// Fall back to environment variables for credentials not passed via flags.
	if githubToken == "" {
		githubToken = os.Getenv("GITHUB_TOKEN")
	}
	if githubAppID == "" {
		githubAppID = os.Getenv("GITHUB_APP_ID")
	}
	if githubAppInstallationID == "" {
		githubAppInstallationID = os.Getenv("GITHUB_APP_INSTALLATION_ID")
	}
	if githubAppPrivateKey == "" {
		githubAppPrivateKey = os.Getenv("GITHUB_APP_PRIVATE_KEY")
	}

	if name == "" || namespace == "" {
		log.Error(fmt.Errorf("--taskspawner-name and --taskspawner-namespace are required"), "invalid flags")
		os.Exit(1)
	}

	cfg, err := ctrl.GetConfig()
	if err != nil {
		log.Error(err, "unable to get kubeconfig")
		os.Exit(1)
	}

	cl, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		log.Error(err, "unable to create client")
		os.Exit(1)
	}

	ctx := ctrl.SetupSignalHandler()
	key := types.NamespacedName{Name: name, Namespace: namespace}

	log.Info("Starting spawner", "taskspawner", key, "oneShot", oneShot)

	httpClient := &http.Client{Transport: source.NewMetricsTransport(http.DefaultTransport)}

	tokenResolver := newGitHubTokenResolver(githubToken, githubAppID, githubAppInstallationID, githubAppPrivateKey, githubAPIBaseURL)
	reportingGitHubAppID := ""
	if githubToken == "" && githubAppID != "" && githubAppInstallationID != "" && githubAppPrivateKey != "" {
		reportingGitHubAppID = githubAppID
	}

	cfgArgs := spawnerRuntimeConfig{
		GitHubOwner:      githubOwner,
		GitHubRepo:       githubRepo,
		GitHubAPIBaseURL: githubAPIBaseURL,
		GitHubAppID:      reportingGitHubAppID,
		GHProxyURL:       ghProxyURL,
		TokenResolver:    tokenResolver,
		AgoraSecretName:  agoraSecretName,
		JiraUser:         os.Getenv("JIRA_USER"),
		JiraToken:        os.Getenv("JIRA_TOKEN"),
		JiraBaseURL:      jiraBaseURL,
		JiraProject:      jiraProject,
		JiraJQL:          jiraJQL,
		HTTPClient:       httpClient,
	}

	if agoraSecretName != "" {
		cfgArgs.Agora, err = agora.NewClient(os.Getenv("AGORA_URL"), os.Getenv("AGORA_TOKEN"), &http.Client{Timeout: 30 * time.Second})
		if err != nil {
			log.Error(err, "Invalid Agora configuration", "secret", agoraSecretName)
			os.Exit(1)
		}
	}

	if oneShot {
		if _, err := runOnce(ctx, cl, key, cfgArgs); err != nil {
			log.Error(err, "Cycle failed")
			os.Exit(1)
		}
		return
	}

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		LeaderElection:          electionID != "",
		LeaderElectionID:        electionID,
		LeaderElectionNamespace: namespace,
		Scheme:                  scheme,
		HealthProbeBindAddress:  "0",
		Metrics:                 metricsserver.Options{BindAddress: metricsAddr},
		Cache: cache.Options{
			DefaultNamespaces: map[string]cache.Config{
				namespace: {},
			},
		},
	})
	if err != nil {
		log.Error(err, "Unable to create manager")
		os.Exit(1)
	}

	if err := (&spawnerReconciler{
		Client: cl,
		Key:    key,
		Config: cfgArgs,
	}).SetupWithManager(mgr); err != nil {
		log.Error(err, "Unable to create controller")
		os.Exit(1)
	}

	if err := mgr.Start(ctx); err != nil {
		log.Error(err, "Manager exited with error")
		os.Exit(1)
	}
}

// runReportingCycle lists all Tasks owned by the given TaskSpawner and runs
// reporting for each one that has GitHub reporting enabled. Running this
// in the same goroutine as the discovery loop avoids races between Task
// creation/deletion and annotation patching.
func runReportingCycle(ctx context.Context, cl client.Client, key types.NamespacedName, reporter *reporting.TaskReporter) error {
	var taskList kelos.TaskList
	if err := cl.List(ctx, &taskList,
		client.InNamespace(key.Namespace),
		client.MatchingLabels{"kelos.dev/taskspawner": key.Name},
	); err != nil {
		return fmt.Errorf("listing tasks for reporting: %w", err)
	}

	for i := range taskList.Items {
		if err := reporter.ReportTaskStatus(ctx, &taskList.Items[i]); err != nil {
			ctrl.Log.WithName("spawner").Error(err, "Reporting task status", "task", taskList.Items[i].Name)
			// Continue with remaining tasks rather than aborting the cycle
		}
	}
	return nil
}

const agoraDeliveryAnnotation = "kelos.dev/agora-delivery-id"

func taskNameForWorkItem(spawner string, item source.WorkItem) string {
	id := strings.ToLower(item.ID)
	if item.Agora != nil {
		id = strings.ReplaceAll(id, "_", "-")
		// The Job uses the Task name as a label. Preserve the delivery ID.
		if limit := 63 - len(id) - 1; limit > 0 && len(spawner) > limit {
			spawner = strings.TrimRight(spawner[:limit], ".-")
		}
	}
	return spawner + "-" + id
}

func runCycle(ctx context.Context, cl client.Client, key types.NamespacedName, cfg spawnerRuntimeConfig) error {
	return runDiscovery(ctx, cl, key, func(ts *kelos.TaskSpawner) (source.Source, error) {
		return buildSource(ctx, ts, cfg)
	})
}

func runDiscovery(ctx context.Context, cl client.Client, key types.NamespacedName, build func(*kelos.TaskSpawner) (source.Source, error)) (err error) {
	start := time.Now()
	defer func() {
		discoveryDurationSeconds.Observe(time.Since(start).Seconds())
		if err != nil {
			discoveryErrorsTotal.Inc()
		}
	}()

	log := ctrl.Log.WithName("spawner")
	var ts kelos.TaskSpawner
	if err := cl.Get(ctx, key, &ts); err != nil {
		return fmt.Errorf("fetching TaskSpawner: %w", err)
	}

	// Check if suspended
	if ts.Spec.Suspend != nil && *ts.Spec.Suspend {
		log.Info("TaskSpawner is suspended, skipping cycle")
		if ts.Status.Phase != kelos.TaskSpawnerPhaseSuspended {
			// Re-fetch to get the latest resource version before status update
			if err := cl.Get(ctx, key, &ts); err != nil {
				return fmt.Errorf("re-fetching TaskSpawner for suspend status: %w", err)
			}
			// Re-validate after re-fetch: user may have un-suspended between checks
			if ts.Spec.Suspend == nil || !*ts.Spec.Suspend {
				return nil
			}
			if ts.Status.Phase == kelos.TaskSpawnerPhaseSuspended {
				return nil
			}
			ts.Status.Phase = kelos.TaskSpawnerPhaseSuspended
			ts.Status.Message = "Suspended by user"
			meta.SetStatusCondition(&ts.Status.Conditions, metav1.Condition{
				Type:               "Suspended",
				Status:             metav1.ConditionTrue,
				Reason:             "UserSuspended",
				Message:            "TaskSpawner is suspended by user",
				ObservedGeneration: ts.Generation,
			})
			if err := cl.Status().Update(ctx, &ts); err != nil {
				return fmt.Errorf("updating status for suspend: %w", err)
			}
		}
		return nil
	}

	src, err := build(&ts)
	if err != nil {
		return fmt.Errorf("building source: %w", err)
	}
	items, err := src.Discover(ctx)
	if err != nil {
		return fmt.Errorf("discovering items: %w", err)
	}

	itemsDiscoveredTotal.Add(float64(len(items)))
	log.Info("discovered items", "count", len(items))

	// Build set of already-created Tasks by listing them from the API.
	// This is resilient to spawner restarts (status may lag behind actual Tasks).
	var existingTaskList kelos.TaskList
	if err := cl.List(ctx, &existingTaskList,
		client.InNamespace(ts.Namespace),
		client.MatchingLabels{"kelos.dev/taskspawner": ts.Name},
	); err != nil {
		return fmt.Errorf("listing existing Tasks: %w", err)
	}

	existingTaskMap := make(map[string]*kelos.Task)
	acceptedDeliveries := make(map[string]bool)
	activeTasks := 0
	for i := range existingTaskList.Items {
		t := &existingTaskList.Items[i]
		// The label selector can match Tasks left by a since-recreated
		// TaskSpawner of the same name (stale controller owner UID). Only Tasks
		// this spawner actually owns count for deduplication and concurrency; a
		// same-name Task owned by someone else must fall through to the create
		// path and surface as a collision rather than silently suppress work.
		if !taskbuilder.TaskBelongsToSpawner(t, ts.Name, ts.UID) {
			continue
		}
		existingTaskMap[t.Name] = t
		if id := t.Annotations[agoraDeliveryAnnotation]; id != "" {
			acceptedDeliveries[id] = true
		}
		if t.Status.Phase != kelos.TaskPhaseSucceeded && t.Status.Phase != kelos.TaskPhaseFailed {
			activeTasks++
		}
	}

	var createErrs []error
	var newItems []source.WorkItem
	for _, item := range items {
		// A Task may have committed before the spawner could acknowledge its
		// delivery. Recover by delivery ID even if the name template changed.
		if item.Agora != nil && acceptedDeliveries[item.ID] {
			if err := item.Agora.Accept(ctx, nil); err != nil {
				createErrs = append(createErrs, fmt.Errorf("delivery %s: %w", item.ID, err))
			}
			continue
		}
		// Resolve the Task name the same way BuildTask will, so a configured
		// nameTemplate is honored when matching against existing Tasks for
		// deduplication. The name template renders from the work item's base
		// variables (context sources are not available at this stage).
		taskName, err := taskbuilder.ResolveTaskName(taskNameForWorkItem(ts.Name, item), &ts.Spec.TaskTemplate, source.WorkItemToTemplateVars(item))
		if err != nil {
			// A name resolution failure is a configuration problem (bad template,
			// missing key, empty result) affecting every item. Fail the cycle and
			// record it on the TaskSpawner status instead of silently dropping all
			// matching items while reporting a successful discovery.
			return recordCycleFailure(ctx, cl, key, fmt.Errorf("resolving task name for item %s: %w", item.ID, err))
		}
		existing, found := existingTaskMap[taskName]
		if !found {
			newItems = append(newItems, item)
			continue
		}

		if item.Agora != nil {
			createErrs = append(createErrs, fmt.Errorf("task %s already exists for a different delivery", taskName))
			continue
		}

		// Retrigger: when the source provides a trigger time and the existing
		// task is completed, check whether a new trigger arrived after the task
		// finished. If so, delete the completed task so a new one can be created.
		// Note: if creation is later blocked by maxConcurrency or maxTotalTasks,
		// the item will be picked up as new on the next cycle since the old task
		// no longer exists.
		if !item.TriggerTime.IsZero() &&
			(existing.Status.Phase == kelos.TaskPhaseSucceeded || existing.Status.Phase == kelos.TaskPhaseFailed) &&
			existing.Status.CompletionTime != nil &&
			item.TriggerTime.After(existing.Status.CompletionTime.Time) {

			if err := cl.Delete(ctx, existing); err != nil && !apierrors.IsNotFound(err) {
				log.Error(err, "Deleting completed task for retrigger", "task", taskName)
				continue
			}
			log.Info("Deleted completed task for retrigger", "task", taskName)
			newItems = append(newItems, item)
		}
	}

	// Sort new items by priority labels when configured
	if priorityLabels := priorityLabelsForTaskSpawner(&ts); len(priorityLabels) > 0 {
		source.SortByLabelPriority(newItems, priorityLabels)
	}

	maxConcurrency := int32(0)
	if ts.Spec.MaxConcurrency != nil {
		maxConcurrency = *ts.Spec.MaxConcurrency
	}

	maxTotalTasks := 0
	if ts.Spec.MaxTotalTasks != nil {
		maxTotalTasks = int(*ts.Spec.MaxTotalTasks)
	}

	var contextFetcher *contextfetch.Fetcher
	if len(ts.Spec.TaskTemplate.ContextSources) > 0 {
		contextFetcher = &contextfetch.Fetcher{
			Client:     cl,
			HTTPClient: http.DefaultClient,
			Namespace:  ts.Namespace,
			Logger:     log,
		}
	}

	newTasksCreated := 0
	for _, item := range newItems {
		// Enforce max concurrency limit
		if maxConcurrency > 0 && int32(activeTasks) >= maxConcurrency {
			log.Info("Max concurrency reached, skipping remaining items", "activeTasks", activeTasks, "maxConcurrency", maxConcurrency)
			break
		}

		// Enforce max total tasks limit
		if maxTotalTasks > 0 && ts.Status.TotalTasksCreated+newTasksCreated >= maxTotalTasks {
			log.Info("Max total tasks reached, skipping remaining items", "totalCreated", ts.Status.TotalTasksCreated+newTasksCreated, "maxTotalTasks", maxTotalTasks)
			break
		}

		// Default name used when no nameTemplate is configured; BuildTask
		// resolves the final name (honoring nameTemplate) and sets task.Name.
		defaultName := taskNameForWorkItem(ts.Name, item)

		templateVars := source.WorkItemToTemplateVars(item)

		// Enrich with external context sources
		if contextFetcher != nil {
			contextData, err := contextFetcher.FetchAll(ctx, ts.Spec.TaskTemplate.ContextSources, templateVars)
			if err != nil {
				log.Error(err, "Fetching context sources", "item", item.ID)
				createErrs = append(createErrs, fmt.Errorf("item %s: fetching context sources: %w", item.ID, err))
				continue
			}
			templateVars["Context"] = contextData
		}

		tb, err := taskbuilder.NewTaskBuilder(cl)
		if err != nil {
			log.Error(err, "creating task builder", "item", item.ID)
			createErrs = append(createErrs, fmt.Errorf("item %s: creating task builder: %w", item.ID, err))
			continue
		}

		task, err := tb.BuildTask(
			defaultName,
			ts.Namespace,
			&ts.Spec.TaskTemplate,
			templateVars,
			&taskbuilder.SpawnerRef{
				Name:       ts.Name,
				UID:        string(ts.UID),
				APIVersion: kelos.GroupVersion.String(),
				Kind:       "TaskSpawner",
			},
		)
		if err != nil {
			log.Error(err, "building task", "item", item.ID)
			createErrs = append(createErrs, fmt.Errorf("item %s: building task: %w", item.ID, err))
			continue
		}
		if err := tb.AssignSpawnerCredential(&ts, task); err != nil {
			log.Error(err, "Assigning TaskSpawner credential", "item", item.ID)
			createErrs = append(createErrs, fmt.Errorf("item %s: assigning TaskSpawner credential: %w", item.ID, err))
			continue
		}

		srcAnnotations := sourceAnnotations(&ts, item)
		if len(srcAnnotations) > 0 {
			if task.Annotations == nil {
				task.Annotations = make(map[string]string)
			}
			for k, v := range srcAnnotations {
				task.Annotations[k] = v
			}
		}

		// Propagate upstream repo for fork workflows. Explicit template
		// value takes precedence; otherwise derive from the source repo
		// override (githubIssues.repo or githubPullRequests.repo).
		if task.Spec.UpstreamRepo == "" {
			if upstreamRepo := deriveUpstreamRepo(&ts); upstreamRepo != "" {
				task.Spec.UpstreamRepo = upstreamRepo
			}
		}

		store := func() error {
			if err := cl.Create(ctx, task); err != nil {
				if !apierrors.IsAlreadyExists(err) {
					return fmt.Errorf("creating Task %s: %w", task.Name, err)
				}
				return checkExistingTask(ctx, cl, &ts, task.Name, item)
			}
			log.Info("Created Task", "task", task.Name, "item", item.ID)
			newTasksCreated++
			activeTasks++
			return nil
		}
		if item.Agora != nil {
			err = item.Agora.Accept(ctx, store)
		} else {
			err = store()
		}
		if err != nil {
			log.Error(err, "Processing work item", "item", item.ID, "task", task.Name)
			createErrs = append(createErrs, fmt.Errorf("item %s: %w", item.ID, err))
		}
	}

	tasksCreatedTotal.Add(float64(newTasksCreated))

	// Update status in a single batch
	if err := cl.Get(ctx, key, &ts); err != nil {
		return fmt.Errorf("re-fetching TaskSpawner for status update: %w", err)
	}

	cycleErr := errors.Join(createErrs...)

	now := metav1.Now()
	ts.Status.Phase = kelos.TaskSpawnerPhaseRunning
	ts.Status.LastDiscoveryTime = &now
	ts.Status.TotalDiscovered = len(items)
	ts.Status.TotalTasksCreated += newTasksCreated
	ts.Status.ActiveTasks = activeTasks
	ts.Status.Message = fmt.Sprintf("Discovered %d items, created %d tasks total", ts.Status.TotalDiscovered, ts.Status.TotalTasksCreated)
	if cycleErr != nil {
		ts.Status.Message = fmt.Sprintf("Discovered %d items, created %d tasks total; %d creation error(s): %v", ts.Status.TotalDiscovered, ts.Status.TotalTasksCreated, len(createErrs), cycleErr)
	}

	// Record whether task creation hit errors this cycle so a persistent
	// namespace name collision surfaces on the resource instead of the spawner
	// reporting healthy.
	setDiscoveryErrorCondition(&ts, cycleErr)

	// Clear Suspended condition since we are running
	meta.SetStatusCondition(&ts.Status.Conditions, metav1.Condition{
		Type:               "Suspended",
		Status:             metav1.ConditionFalse,
		Reason:             "Running",
		Message:            "TaskSpawner is running",
		ObservedGeneration: ts.Generation,
	})

	// Surface whether the spawner's maxTotalTasks limit has been reached, so
	// clients and tests can observe that task creation has stopped for that
	// reason while the limit itself is still enforced above.
	conditionStatus := metav1.ConditionFalse
	conditionReason := "LimitAvailable"
	conditionMessage := "maxTotalTasks limit has not been reached"
	if maxTotalTasks > 0 && ts.Status.TotalTasksCreated >= maxTotalTasks {
		conditionStatus = metav1.ConditionTrue
		conditionReason = "LimitReached"
		conditionMessage = fmt.Sprintf("Total tasks created (%d) has reached maxTotalTasks (%d)", ts.Status.TotalTasksCreated, maxTotalTasks)
	}
	for _, conditionType := range []string{"MaxTotalTasksReached", "TaskBudgetExhausted"} {
		meta.SetStatusCondition(&ts.Status.Conditions, metav1.Condition{
			Type:               conditionType,
			Status:             conditionStatus,
			Reason:             conditionReason,
			Message:            conditionMessage,
			ObservedGeneration: ts.Generation,
		})
	}

	if err := cl.Status().Update(ctx, &ts); err != nil {
		return fmt.Errorf("updating TaskSpawner status: %w", err)
	}

	// Surface per-item creation failures (e.g. a rendered name colliding with a
	// Task owned by another spawner) after status has been updated, so the
	// reconciler records the error and other items are still processed. A cycle
	// that hit creation errors is not a success, so do not count it as one.
	if cycleErr != nil {
		return cycleErr
	}

	// Count the cycle as successful only after the status write commits.
	discoveryTotal.Inc()

	return nil
}

// A concurrent create can win after the Task list was read. A name alone
// does not establish that this spawner accepted the current delivery.
func checkExistingTask(ctx context.Context, cl client.Client, ts *kelos.TaskSpawner, name string, item source.WorkItem) error {
	var existing kelos.Task
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ts.Namespace, Name: name}, &existing); err != nil {
		return fmt.Errorf("reading existing Task %s: %w", name, err)
	}
	if !taskbuilder.TaskBelongsToSpawner(&existing, ts.Name, ts.UID) {
		return fmt.Errorf("task %s name collides with an existing Task not owned by spawner %s", name, ts.Name)
	}
	if item.Agora != nil && existing.Annotations[agoraDeliveryAnnotation] != item.ID {
		return fmt.Errorf("task %s already exists for a different delivery", name)
	}
	return nil
}

// conditionDiscoveryError is set on a TaskSpawner when a discovery cycle fails
// to create one or more Tasks (e.g. a name collision or an unresolvable
// nameTemplate), so the failure is visible on the resource.
const conditionDiscoveryError = "DiscoveryError"

// setDiscoveryErrorCondition records (or clears) the DiscoveryError condition
// based on whether the cycle hit creation errors.
func setDiscoveryErrorCondition(ts *kelos.TaskSpawner, cycleErr error) {
	status := metav1.ConditionFalse
	reason := "NoErrors"
	message := "Task creation succeeded for all discovered items"
	if cycleErr != nil {
		status = metav1.ConditionTrue
		reason = "TaskCreationFailed"
		message = cycleErr.Error()
	}
	meta.SetStatusCondition(&ts.Status.Conditions, metav1.Condition{
		Type:               conditionDiscoveryError,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: ts.Generation,
	})
}

// recordCycleFailure marks the TaskSpawner as failed with an actionable message
// for cycle-level errors that abort before the normal status update (e.g. an
// unresolvable nameTemplate), then returns the original error.
func recordCycleFailure(ctx context.Context, cl client.Client, key types.NamespacedName, cycleErr error) error {
	var ts kelos.TaskSpawner
	if getErr := cl.Get(ctx, key, &ts); getErr != nil {
		return errors.Join(cycleErr, fmt.Errorf("fetching TaskSpawner to record failure: %w", getErr))
	}
	// Do not advance LastDiscoveryTime: the cycle aborted without processing the
	// discovered ticks, and CronSource uses that watermark as the lower bound for
	// the next discovery. Advancing it here would permanently skip the ticks that
	// this failed cycle did not create Tasks for once the configuration is fixed.
	ts.Status.Phase = kelos.TaskSpawnerPhaseFailed
	ts.Status.Message = cycleErr.Error()
	setDiscoveryErrorCondition(&ts, cycleErr)
	if updErr := cl.Status().Update(ctx, &ts); updErr != nil {
		return errors.Join(cycleErr, fmt.Errorf("updating TaskSpawner status: %w", updErr))
	}
	return cycleErr
}

// sourceAnnotations records the source identity used for redelivery and reporting.
func sourceAnnotations(ts *kelos.TaskSpawner, item source.WorkItem) map[string]string {
	if item.Agora != nil {
		return map[string]string{agoraDeliveryAnnotation: item.ID}
	}
	if ts.Spec.When.GitHubIssues == nil && ts.Spec.When.GitHubPullRequests == nil {
		return nil
	}

	kind := "issue"
	if item.Kind == "PR" {
		kind = "pull-request"
	}

	annotations := map[string]string{
		reporting.AnnotationSourceKind:   kind,
		reporting.AnnotationSourceNumber: strconv.Itoa(item.Number),
	}

	if reportingEnabled(ts) {
		annotations[reporting.AnnotationGitHubReporting] = "enabled"
		annotations[reporting.AnnotationGitHubCommentMode] = string(resolvedCommentMode(ts))
	}

	if checksReportingEnabled(ts) {
		annotations[reporting.AnnotationGitHubChecks] = "enabled"
		if item.HeadSHA != "" {
			annotations[reporting.AnnotationSourceSHA] = item.HeadSHA
		}
		if name := resolvedCheckName(ts); name != "" {
			annotations[reporting.AnnotationGitHubCheckName] = name
		}
	}

	return annotations
}

// reportingEnabled returns true when GitHub comment reporting is configured
// and enabled on the TaskSpawner. This only covers polling-based sources
// (Issues, PRs); webhook-based reporting is handled by the webhook server
// and its handler.
func reportingEnabled(ts *kelos.TaskSpawner) bool {
	if ts.Spec.When.GitHubIssues != nil && ts.Spec.When.GitHubIssues.Reporting != nil {
		rep := ts.Spec.When.GitHubIssues.Reporting
		return rep.Enabled || rep.Comments != nil
	}
	if ts.Spec.When.GitHubPullRequests != nil && ts.Spec.When.GitHubPullRequests.Reporting != nil {
		rep := ts.Spec.When.GitHubPullRequests.Reporting
		return rep.Enabled || rep.Comments != nil
	}
	return false
}

// resolvedCommentMode returns the configured comment mode. The deprecated
// Enabled field and an empty Comments configuration retain PerTask behavior.
func resolvedCommentMode(ts *kelos.TaskSpawner) kelos.GitHubCommentMode {
	var rep *kelos.GitHubReporting
	if ts.Spec.When.GitHubIssues != nil {
		rep = ts.Spec.When.GitHubIssues.Reporting
	} else if ts.Spec.When.GitHubPullRequests != nil {
		rep = ts.Spec.When.GitHubPullRequests.Reporting
	}
	if rep != nil && rep.Comments != nil && rep.Comments.Mode != "" {
		return rep.Comments.Mode
	}
	return kelos.GitHubCommentModePerTask
}

// checksReportingEnabled returns true when GitHub Checks API reporting is
// configured and enabled on the TaskSpawner.
func checksReportingEnabled(ts *kelos.TaskSpawner) bool {
	if ts.Spec.When.GitHubPullRequests != nil && ts.Spec.When.GitHubPullRequests.Reporting != nil && ts.Spec.When.GitHubPullRequests.Reporting.Checks != nil {
		return true
	}
	return false
}

// resolvedCheckName returns the configured check name, or empty string for
// the default.
func resolvedCheckName(ts *kelos.TaskSpawner) string {
	if ts.Spec.When.GitHubPullRequests != nil && ts.Spec.When.GitHubPullRequests.Reporting != nil && ts.Spec.When.GitHubPullRequests.Reporting.Checks != nil {
		return ts.Spec.When.GitHubPullRequests.Reporting.Checks.Name
	}
	return ""
}

type resolvedGitHubCommentPolicy struct {
	TriggerComment    string
	ExcludeComments   []string
	AllowedUsers      []string
	AllowedTeams      []string
	MinimumPermission string
}

func githubTeamRefsToStrings(teams []kelos.GitHubTeamRef) []string {
	if len(teams) == 0 {
		return nil
	}

	out := make([]string, len(teams))
	for i, team := range teams {
		out[i] = string(team)
	}
	return out
}

func resolveGitHubCommentPolicy(policy *kelos.GitHubCommentPolicy) resolvedGitHubCommentPolicy {
	if policy == nil {
		return resolvedGitHubCommentPolicy{}
	}

	return resolvedGitHubCommentPolicy{
		TriggerComment:    policy.TriggerComment,
		ExcludeComments:   append([]string(nil), policy.ExcludeComments...),
		AllowedUsers:      append([]string(nil), policy.AllowedUsers...),
		AllowedTeams:      githubTeamRefsToStrings(policy.AllowedTeams),
		MinimumPermission: policy.MinimumPermission,
	}
}

func buildSource(ctx context.Context, ts *kelos.TaskSpawner, cfg spawnerRuntimeConfig) (source.Source, error) {
	if a := ts.Spec.When.Agora; a != nil {
		// A Secret change rolls the Deployment. The outgoing pod must not use
		// its mailbox with a different TaskSpawner configuration.
		if a.SecretRef.Name != cfg.AgoraSecretName {
			return nil, fmt.Errorf("Agora Secret %s is not mounted in this spawner", a.SecretRef.Name)
		}
		return source.NewAgoraSource(cfg.Agora, a.AllowedSenders)
	}

	if ts.Spec.When.GitHubIssues != nil {
		gh := ts.Spec.When.GitHubIssues
		commentPolicy := resolveGitHubCommentPolicy(gh.CommentPolicy)
		baseURL := cfg.GitHubAPIBaseURL
		token := ""
		if cfg.GHProxyURL != "" {
			baseURL = cfg.GHProxyURL
		} else if cfg.TokenResolver != nil {
			resolvedToken, err := cfg.TokenResolver(ctx)
			if err != nil {
				return nil, err
			}
			token = resolvedToken
		}
		return &source.GitHubSource{
			Owner:             cfg.GitHubOwner,
			Repo:              cfg.GitHubRepo,
			Types:             gh.Types,
			Labels:            gh.Labels,
			ExcludeLabels:     gh.ExcludeLabels,
			State:             gh.State,
			Assignee:          gh.Assignee,
			Author:            gh.Author,
			ExcludeAuthors:    gh.ExcludeAuthors,
			Token:             token,
			BaseURL:           baseURL,
			Client:            cfg.HTTPClient,
			TriggerComment:    commentPolicy.TriggerComment,
			ExcludeComments:   commentPolicy.ExcludeComments,
			AllowedUsers:      commentPolicy.AllowedUsers,
			AllowedTeams:      commentPolicy.AllowedTeams,
			MinimumPermission: commentPolicy.MinimumPermission,
			PriorityLabels:    gh.PriorityLabels,
		}, nil
	}

	if ts.Spec.When.GitHubPullRequests != nil {
		gh := ts.Spec.When.GitHubPullRequests
		commentPolicy := resolveGitHubCommentPolicy(gh.CommentPolicy)
		baseURL := cfg.GitHubAPIBaseURL
		token := ""
		if cfg.GHProxyURL != "" {
			baseURL = cfg.GHProxyURL
		} else if cfg.TokenResolver != nil {
			resolvedToken, err := cfg.TokenResolver(ctx)
			if err != nil {
				return nil, err
			}
			token = resolvedToken
		}

		src := &source.GitHubPullRequestSource{
			Owner:             cfg.GitHubOwner,
			Repo:              cfg.GitHubRepo,
			Labels:            gh.Labels,
			ExcludeLabels:     gh.ExcludeLabels,
			State:             gh.State,
			Author:            gh.Author,
			ExcludeAuthors:    gh.ExcludeAuthors,
			Token:             token,
			BaseURL:           baseURL,
			Client:            cfg.HTTPClient,
			ReviewState:       gh.ReviewState,
			TriggerComment:    commentPolicy.TriggerComment,
			ExcludeComments:   commentPolicy.ExcludeComments,
			AllowedUsers:      commentPolicy.AllowedUsers,
			AllowedTeams:      commentPolicy.AllowedTeams,
			MinimumPermission: commentPolicy.MinimumPermission,
			Draft:             gh.Draft,
			PriorityLabels:    gh.PriorityLabels,
		}
		if gh.FilePatterns != nil {
			src.FileInclude = gh.FilePatterns.Include
			src.FileExclude = gh.FilePatterns.Exclude
		}
		return src, nil
	}

	if ts.Spec.When.Jira != nil {
		return &source.JiraSource{
			BaseURL: cfg.JiraBaseURL,
			Project: cfg.JiraProject,
			JQL:     cfg.JiraJQL,
			User:    cfg.JiraUser,
			Token:   cfg.JiraToken,
		}, nil
	}

	if ts.Spec.When.Cron != nil {
		var lastDiscovery time.Time
		if ts.Status.LastDiscoveryTime != nil {
			lastDiscovery = ts.Status.LastDiscoveryTime.Time
		} else {
			lastDiscovery = ts.CreationTimestamp.Time
		}
		return &source.CronSource{
			Schedule:          ts.Spec.When.Cron.Schedule,
			LastDiscoveryTime: lastDiscovery,
		}, nil
	}

	return nil, fmt.Errorf("no source configured in TaskSpawner %s/%s", ts.Namespace, ts.Name)
}

// newGitHubTokenResolver returns a function that resolves a GitHub API token.
// It prefers a static PAT, then falls back to GitHub App credentials.
func newGitHubTokenResolver(token, appID, installID, privateKey, apiBaseURL string) func(context.Context) (string, error) {
	if token != "" {
		return func(context.Context) (string, error) { return token, nil }
	}
	if appID == "" || installID == "" || privateKey == "" {
		return nil
	}

	creds, err := githubapp.ParseCredentials(map[string][]byte{
		"appID":          []byte(appID),
		"installationID": []byte(installID),
		"privateKey":     []byte(privateKey),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse GitHub App credentials: %v\n", err)
		os.Exit(1)
	}

	tc := githubapp.NewTokenClient()
	if apiBaseURL != "" {
		tc.BaseURL = apiBaseURL
	}
	return githubapp.NewTokenProvider(tc, creds).Token
}

func priorityLabelsForTaskSpawner(ts *kelos.TaskSpawner) []string {
	if ts.Spec.When.GitHubIssues != nil {
		return ts.Spec.When.GitHubIssues.PriorityLabels
	}
	if ts.Spec.When.GitHubPullRequests != nil {
		return ts.Spec.When.GitHubPullRequests.PriorityLabels
	}
	return nil
}

// deriveUpstreamRepo extracts the owner/repo from the githubIssues.repo or
// githubPullRequests.repo override, returning it in "owner/repo" format.
// Returns an empty string when no override is configured.
func deriveUpstreamRepo(ts *kelos.TaskSpawner) string {
	var repoOverride string
	if ts.Spec.When.GitHubIssues != nil && ts.Spec.When.GitHubIssues.Repo != "" {
		repoOverride = ts.Spec.When.GitHubIssues.Repo
	} else if ts.Spec.When.GitHubPullRequests != nil && ts.Spec.When.GitHubPullRequests.Repo != "" {
		repoOverride = ts.Spec.When.GitHubPullRequests.Repo
	}
	return source.GitHubRepositoryName(repoOverride)
}

func parsePollInterval(s string) time.Duration {
	if s == "" {
		return 5 * time.Minute
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		// Try parsing as plain number (seconds)
		if n, err := strconv.Atoi(s); err == nil {
			return time.Duration(n) * time.Second
		}
		return 5 * time.Minute
	}
	return d
}
