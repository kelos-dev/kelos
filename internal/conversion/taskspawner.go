package conversion

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	v1alpha1 "github.com/kelos-dev/kelos/api/v1alpha1"
	v1alpha2 "github.com/kelos-dev/kelos/api/v1alpha2"
)

// preservedNameTemplateAnnotation carries taskTemplate.nameTemplate (a
// v1alpha2-only field) across a v1alpha1 round-trip so a client that reads and
// writes the object through v1alpha1 does not silently drop it. v1alpha1 does
// not gain the capability — the value only survives in this annotation.
const preservedNameTemplateAnnotation = "kelos.dev/v1alpha2-name-template"

// preservedConcurrencyGroupAnnotation carries the group of Task
// spec.concurrency and TaskSpawner taskTemplate.concurrency (v1alpha2-only
// fields) across a v1alpha1 round-trip so a client that reads and writes the
// object through v1alpha1 does not silently move Tasks back into the default
// branch group. For Tasks it also keeps such writes from failing the
// immutable-spec rule. v1alpha1 does not gain the capability — the value only
// survives in this annotation.
const preservedConcurrencyGroupAnnotation = "kelos.dev/v1alpha2-concurrency-group"

// preservedContextGitHubAppAuthAnnotation carries the githubAppAuth blocks of
// taskTemplate.contextSources (a v1alpha2-only field) across a v1alpha1
// round-trip, keyed by context source name. Without it a client that reads and
// writes the object through v1alpha1 would silently drop GitHub App
// authentication from a stored v1alpha2 TaskSpawner.
const preservedContextGitHubAppAuthAnnotation = "kelos.dev/v1alpha2-context-github-app-auth"

// preservedTaskSpawnerCredentialsAnnotation carries spec.credentials across a
// v1alpha1 round-trip. v1alpha1 receives one credential as a valid fallback,
// while the complete set remains in this annotation for restoration.
const preservedTaskSpawnerCredentialsAnnotation = "kelos.dev/v1alpha2-taskspawner-credentials"

// preservedGitHubCommentsReportingAnnotation carries v1alpha2 comment
// reporting configuration across a v1alpha1 round-trip. v1alpha1 receives
// enabled: true as a functional fallback while the complete configuration is
// restored when the object returns to v1alpha2.
const preservedGitHubCommentsReportingAnnotation = "kelos.dev/v1alpha2-github-comments-reporting"

// preservedWebhookGatewayRefsAnnotation carries v1alpha2 gateway references
// across a v1alpha1 round-trip without exposing the capability in v1alpha1.
const preservedWebhookGatewayRefsAnnotation = "kelos.dev/v1alpha2-webhook-gateway-refs"

// preservedGitHubWebhookExcludeFiltersAnnotation carries
// spec.when.githubWebhook.excludeFilters (a v1alpha2-only field) across a
// v1alpha1 round-trip. Silently dropping an exclusion rule re-admits the events
// it suppressed, so the value survives here even though v1alpha1 does not gain
// the capability.
const preservedGitHubWebhookExcludeFiltersAnnotation = "kelos.dev/v1alpha2-github-webhook-exclude-filters"

type preservedWebhookGatewayRefs struct {
	GitHub  *v1alpha2.GatewayReference `json:"github,omitempty"`
	Linear  *v1alpha2.GatewayReference `json:"linear,omitempty"`
	Generic *v1alpha2.GatewayReference `json:"generic,omitempty"`
}

// preservedSlackExcludeFiltersAnnotation carries spec.when.slack.excludeFilters
// (a v1alpha2-only field) across a v1alpha1 round-trip so a client that reads
// and writes the object through v1alpha1 does not silently drop it. v1alpha1
// does not gain the capability — the value only survives in this annotation.
// Silently dropping an exclusion re-admits the events it suppressed, which is
// why the value is preserved rather than left to fall away.
const preservedSlackExcludeFiltersAnnotation = "kelos.dev/v1alpha2-slack-exclude-filters"

// preservedRuntimeClassNameAnnotation carries the task template's
// podOverrides.runtimeClassName across a v1alpha1 round-trip. Dropping it
// would run every later Task outside the sandbox it selects.
const preservedRuntimeClassNameAnnotation = "kelos.dev/v1alpha2-runtime-class-name"

// preservedSlackReactionTriggersAnnotation carries the reaction triggers in
// spec.when.slack.triggers (spec.when.slack.triggers[].reaction is a
// v1alpha2-only field) across a v1alpha1 round-trip so a client that reads and
// writes the object through v1alpha1 does not silently drop them. v1alpha1
// does not gain the capability — the reaction triggers are removed from the
// v1alpha1 triggers list, where they would read as empty triggers that fire on
// every bot mention, and survive only in this annotation.
const preservedSlackReactionTriggersAnnotation = "kelos.dev/v1alpha2-slack-reaction-triggers"

// preservedPipelineTemplateAnnotation carries spec.pipelineTemplate across a
// v1alpha1 round-trip. v1alpha1 has no pipelineTemplate; dropping it would
// leave a v1alpha1 write-back with neither template.
const preservedPipelineTemplateAnnotation = "kelos.dev/v1alpha2-pipeline-template"

var slackFilterChannelIDPattern = regexp.MustCompile(v1alpha2.SlackFilterChannelIDPattern)

var slackReactionPattern = regexp.MustCompile(v1alpha2.SlackReactionPattern)

type preservedGitHubCommentsReporting struct {
	GitHubIssues       *preservedGitHubCommentsSource `json:"githubIssues,omitempty"`
	GitHubPullRequests *preservedGitHubCommentsSource `json:"githubPullRequests,omitempty"`
	GitHubWebhook      *preservedGitHubCommentsSource `json:"githubWebhook,omitempty"`
}

type preservedGitHubCommentsSource struct {
	Enabled  bool                             `json:"enabled,omitempty"`
	Comments v1alpha2.GitHubCommentsReporting `json:"comments"`
}

func taskSpawnerToHub(_ context.Context, src *v1alpha1.TaskSpawner, dst *v1alpha2.TaskSpawner) error {
	src.ObjectMeta.DeepCopyInto(&dst.ObjectMeta)
	if err := convertViaJSON(&src.Spec, &dst.Spec); err != nil {
		return err
	}
	if err := convertViaJSON(&src.Status, &dst.Status); err != nil {
		return err
	}
	foldTaskSpawnerForward(&src.Spec, &dst.Spec)
	restorePreservedNameTemplate(src.Annotations, &dst.Spec.TaskTemplate)
	deleteAnnotation(dst.Annotations, preservedNameTemplateAnnotation)
	if dst.Spec.TaskTemplate.Concurrency == nil {
		dst.Spec.TaskTemplate.Concurrency = preservedConcurrency(src.Annotations)
	}
	deleteAnnotation(dst.Annotations, preservedConcurrencyGroupAnnotation)
	if err := restorePreservedContextGitHubAppAuth(src.Annotations, &dst.Spec.TaskTemplate); err != nil {
		return err
	}
	deleteAnnotation(dst.Annotations, preservedContextGitHubAppAuthAnnotation)
	if err := restorePreservedTaskSpawnerCredentials(src.Annotations, &dst.Spec); err != nil {
		return err
	}
	deleteAnnotation(dst.Annotations, preservedTaskSpawnerCredentialsAnnotation)
	restorePreservedGitHubCommentsReporting(src.Annotations, &dst.Spec.When)
	deleteAnnotation(dst.Annotations, preservedGitHubCommentsReportingAnnotation)
	restorePreservedWebhookGatewayRefs(src.Annotations, &dst.Spec.When)
	deleteAnnotation(dst.Annotations, preservedWebhookGatewayRefsAnnotation)
	restorePreservedGitHubWebhookExcludeFilters(src.Annotations, dst.Spec.When.GitHubWebhook)
	deleteAnnotation(dst.Annotations, preservedGitHubWebhookExcludeFiltersAnnotation)
	restorePreservedSlackExcludeFilters(src.Annotations, dst.Spec.When.Slack)
	deleteAnnotation(dst.Annotations, preservedSlackExcludeFiltersAnnotation)
	restorePreservedRuntimeClassName(src.Annotations, &dst.Spec.TaskTemplate)
	deleteAnnotation(dst.Annotations, preservedRuntimeClassNameAnnotation)
	restorePreservedSlackReactionTriggers(src.Annotations, dst.Spec.When.Slack)
	deleteAnnotation(dst.Annotations, preservedSlackReactionTriggersAnnotation)
	restorePreservedPipelineTemplate(src.Annotations, &dst.Spec)
	deleteAnnotation(dst.Annotations, preservedPipelineTemplateAnnotation)
	return nil
}

func taskSpawnerFromHub(_ context.Context, src *v1alpha2.TaskSpawner, dst *v1alpha1.TaskSpawner) error {
	src.ObjectMeta.DeepCopyInto(&dst.ObjectMeta)
	if err := convertViaJSON(&src.Spec, &dst.Spec); err != nil {
		return err
	}
	if err := backfillTaskTemplateLegacyWorkerFields(&src.Spec.TaskTemplate, &dst.Spec.TaskTemplate); err != nil {
		return err
	}
	backfillTaskSpawnerLegacy(&dst.Spec)
	setPreservedNameTemplateAnnotation(dst, src.Spec.TaskTemplate.NameTemplate)
	setPreservedConcurrencyAnnotation(&dst.ObjectMeta, src.Spec.TaskTemplate.Concurrency)
	if err := setPreservedContextGitHubAppAuth(dst, src.Spec.TaskTemplate); err != nil {
		return err
	}
	if err := setPreservedTaskSpawnerCredentials(dst, src.Spec.Credentials); err != nil {
		return err
	}
	if err := setPreservedGitHubCommentsReporting(dst, src.Spec.When); err != nil {
		return err
	}
	if err := setPreservedWebhookGatewayRefs(dst, src.Spec.When); err != nil {
		return err
	}
	if err := setPreservedGitHubWebhookExcludeFilters(dst, src.Spec.When.GitHubWebhook); err != nil {
		return err
	}
	if err := setPreservedSlackExcludeFilters(dst, src.Spec.When.Slack); err != nil {
		return err
	}
	setPreservedRuntimeClassName(dst, src.Spec.TaskTemplate)
	if err := setPreservedSlackReactionTriggers(dst, src.Spec.When.Slack); err != nil {
		return err
	}
	if err := setPreservedPipelineTemplate(dst, src.Spec.PipelineTemplate); err != nil {
		return err
	}
	return convertViaJSON(&src.Status, &dst.Status)
}

// setPreservedRuntimeClassName records the runtimeClassName of the pod
// overrides that backfillTaskTemplateLegacyWorkerFields copies to v1alpha1:
// the legacy field when set, otherwise the worker's.
func setPreservedRuntimeClassName(dst *v1alpha1.TaskSpawner, template v1alpha2.TaskTemplate) {
	po := template.PodOverrides
	if po == nil && template.WorkerPoolRef == nil && template.Worker != nil {
		po = template.Worker.PodOverrides
	}
	if po == nil || po.RuntimeClassName == nil {
		deleteAnnotation(dst.Annotations, preservedRuntimeClassNameAnnotation)
		return
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedRuntimeClassNameAnnotation] = *po.RuntimeClassName
}

// restorePreservedRuntimeClassName puts the value back on the legacy pod
// overrides, which is where the v1alpha1 pod overrides land in the hub.
// Values the v1alpha2 schema would reject are ignored.
func restorePreservedRuntimeClassName(annotations map[string]string, dst *v1alpha2.TaskTemplate) {
	v, ok := annotations[preservedRuntimeClassNameAnnotation]
	if !ok || len(validation.IsDNS1123Subdomain(v)) > 0 {
		return
	}
	if dst.PodOverrides == nil {
		dst.PodOverrides = &v1alpha2.PodOverrides{}
	}
	if dst.PodOverrides.RuntimeClassName == nil {
		dst.PodOverrides.RuntimeClassName = &v
	}
}

// setPreservedPipelineTemplate records spec.pipelineTemplate in an annotation
// on the v1alpha1 object so it survives a v1alpha1 round-trip. The annotation
// is cleared when there is nothing to preserve.
func setPreservedPipelineTemplate(dst *v1alpha1.TaskSpawner, pipelineTemplate *v1alpha2.TaskSpawnerPipelineTemplate) error {
	if pipelineTemplate == nil {
		deleteAnnotation(dst.Annotations, preservedPipelineTemplateAnnotation)
		return nil
	}
	data, err := json.Marshal(pipelineTemplate)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedPipelineTemplateAnnotation] = string(data)
	return nil
}

func restorePreservedPipelineTemplate(annotations map[string]string, dst *v1alpha2.TaskSpawnerSpec) {
	if dst.PipelineTemplate != nil {
		return
	}
	raw, ok := annotations[preservedPipelineTemplateAnnotation]
	if !ok || raw == "" {
		return
	}
	var pipelineTemplate v1alpha2.TaskSpawnerPipelineTemplate
	if err := json.Unmarshal([]byte(raw), &pipelineTemplate); err != nil || len(pipelineTemplate.Stages) == 0 {
		// The annotation is best-effort preservation data and can be set by
		// users; malformed data must not block API version conversion. The
		// API server still rejects a TaskSpawner left without a template.
		return
	}
	dst.PipelineTemplate = &pipelineTemplate
	// v1alpha1 always serializes taskTemplate, including its non-pointer
	// credentials, so a pipeline spawner comes back with an empty template.
	// Drop it so the hub object sets exactly one of the two templates.
	if emptyTaskTemplate(dst.TaskTemplate) {
		dst.TaskTemplate = v1alpha2.TaskTemplate{}
	}
}

func emptyTaskTemplate(template v1alpha2.TaskTemplate) bool {
	if template.Credentials != nil && reflect.DeepEqual(*template.Credentials, v1alpha2.Credentials{}) {
		template.Credentials = nil
	}
	return reflect.DeepEqual(template, v1alpha2.TaskTemplate{})
}

// setPreservedGitHubWebhookExcludeFilters records
// spec.when.githubWebhook.excludeFilters in an annotation so a v1alpha1 client
// that writes the object back does not drop it.
func setPreservedGitHubWebhookExcludeFilters(dst *v1alpha1.TaskSpawner, webhook *v1alpha2.GitHubWebhook) error {
	if webhook == nil || len(webhook.ExcludeFilters) == 0 {
		deleteAnnotation(dst.Annotations, preservedGitHubWebhookExcludeFiltersAnnotation)
		return nil
	}
	data, err := json.Marshal(webhook.ExcludeFilters)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedGitHubWebhookExcludeFiltersAnnotation] = string(data)
	return nil
}

// restorePreservedGitHubWebhookExcludeFilters restores excludeFilters dropped by
// a v1alpha1 round-trip.
func restorePreservedGitHubWebhookExcludeFilters(annotations map[string]string, webhook *v1alpha2.GitHubWebhook) {
	if webhook == nil || len(webhook.ExcludeFilters) > 0 {
		return
	}
	raw, ok := annotations[preservedGitHubWebhookExcludeFiltersAnnotation]
	if !ok || raw == "" {
		return
	}
	var excludeFilters []v1alpha2.GitHubWebhookFilter
	if err := json.Unmarshal([]byte(raw), &excludeFilters); err != nil || len(excludeFilters) == 0 {
		// The annotation is best-effort preservation data and can be set by
		// users; malformed data must not block API version conversion.
		return
	}
	if !validGitHubWebhookExcludeFilters(excludeFilters) {
		// Restoring an out-of-schema rule would either emit an invalid v1alpha2
		// object or make an otherwise valid v1alpha1 write fail. Ignore the
		// annotation wholesale rather than applying part of it.
		return
	}
	webhook.ExcludeFilters = excludeFilters
}

// validGitHubWebhookExcludeFilters reports whether restored exclusion rules can
// be applied safely. It re-checks the constraints whose violation would make a
// rule match more than it should: the list bound, the username and team slug lengths,
// the rejected criteria, the at-least-one-criterion requirement, the event scope
// on criteria that only apply to certain event types, and the enum values.
//
// All of them matter here because the preservation annotation is user-writable
// and the API server does not re-validate the output of a conversion webhook.
// An unchecked restore of, say, [{"draft":true}] would produce a rule that
// matches every delivery — draft is skipped, and so satisfied, outside the
// pull-request arm of the matcher — silently stopping the spawner from firing.
// An out-of-enum value inverts the same way: the matcher switches on it and
// treats an unrecognized value as satisfied.
//
// It deliberately does not re-check bounds whose violation only makes a rule
// *less* likely to match — an over-long bodyPattern, an over-full labels list.
// Those are rejected the next time the object is written through v1alpha2 and
// cannot silently disable a spawner in the meantime, so mirroring them here
// would be upkeep without a failure mode to prevent.
//
// The criteria buckets, enum values, and bounds come from the API package
// rather than being re-listed here, so this check and the markers cannot drift
// apart. Lengths are counted in runes, matching how the API server evaluates
// OpenAPI maxLength.
func validGitHubWebhookExcludeFilters(filters []v1alpha2.GitHubWebhookFilter) bool {
	if len(filters) > v1alpha2.GitHubWebhookExcludeFiltersMaxItems {
		return false
	}
	for i := range filters {
		if !validGitHubWebhookExcludeFilter(filters[i]) {
			return false
		}
	}
	return true
}

func validGitHubWebhookExcludeFilter(filter v1alpha2.GitHubWebhookFilter) bool {
	if utf8.RuneCountInString(filter.PullRequestAuthor) > v1alpha2.GitHubWebhookFilterPullRequestAuthorMaxLength {
		return false
	}
	if utf8.RuneCountInString(filter.RequestedReviewer) > v1alpha2.GitHubWebhookFilterRequestedReviewerMaxLength {
		return false
	}
	if utf8.RuneCountInString(filter.RequestedTeam) > v1alpha2.GitHubWebhookFilterRequestedTeamMaxLength {
		return false
	}

	set := criteriaWithValues(filter)
	for _, criterion := range v1alpha2.GitHubWebhookExcludeFilterRejectedCriteria() {
		if set[criterion] {
			return false
		}
	}

	// A rule whose only criterion is the event scope, or which sets nothing at
	// all, would reject every event.
	criteria := 0
	for criterion := range set {
		if criterion != "event" {
			criteria++
		}
	}
	if criteria == 0 {
		return false
	}

	if filter.Event == "" {
		for _, criterion := range v1alpha2.GitHubWebhookExcludeFilterEventScopedCriteria() {
			if set[criterion] {
				return false
			}
		}
	}

	return validGitHubWebhookFilterEnums(filter)
}

// validGitHubWebhookFilterEnums reports whether every criterion that constrains
// its values holds one of them. An unrecognized value is worse than invalid:
// the matcher switches on it, no arm matches, and the criterion is left
// satisfied, so a rule carrying it rejects every event of that type.
func validGitHubWebhookFilterEnums(filter v1alpha2.GitHubWebhookFilter) bool {
	values := map[string]string{
		"commentOn":  filter.CommentOn,
		"conclusion": filter.Conclusion,
	}
	for _, criterion := range v1alpha2.GitHubWebhookFilterEnumCriteria() {
		value, known := values[criterion]
		if !known {
			// A criterion gained an enum without this switch learning about it.
			// The API package's tests fail on that, but refuse the annotation
			// rather than restore a value nothing checked.
			return false
		}
		if value == "" {
			// Unset. The criterion is optional, and the matcher skips it, so
			// there is nothing to constrain — an enum that spells out "" as a
			// member accepts it either way.
			continue
		}
		allowed, _ := v1alpha2.GitHubWebhookFilterCriterionEnum(criterion)
		if !slices.Contains(allowed, value) {
			return false
		}
	}
	return true
}

// criteriaWithValues returns the JSON tags of a filter's criteria that carry a
// value, so the exclusion checks can be driven by the API package's criteria
// lists instead of a parallel set of field accesses. It serves every source's
// filter type: the shape of the walk is the same, only the struct differs.
func criteriaWithValues(filter any) map[string]bool {
	set := map[string]bool{}
	value := reflect.ValueOf(filter)
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		if criterionCarriesValue(value.Field(i)) {
			set[tag] = true
		}
	}
	return set
}

// criterionCarriesValue reports whether a criterion field holds a value the
// matcher would actually act on. An empty but non-nil list or string does not
// count: reflect.Value.IsZero is false for []string{}, while the matcher skips a
// criterion whose list is empty, so counting it would let a rule that matches
// everything pass the at-least-one-criterion check. The CEL rules draw the same
// line with size(...) > 0.
func criterionCarriesValue(field reflect.Value) bool {
	switch field.Kind() {
	case reflect.Slice, reflect.Map, reflect.String:
		return field.Len() > 0
	case reflect.Ptr, reflect.Interface:
		return !field.IsNil()
	default:
		return !field.IsZero()
	}
}

func setPreservedWebhookGatewayRefs(dst *v1alpha1.TaskSpawner, when v1alpha2.When) error {
	preserved := preservedWebhookGatewayRefs{}
	if when.GitHubWebhook != nil {
		preserved.GitHub = when.GitHubWebhook.GatewayRef
	}
	if when.LinearWebhook != nil {
		preserved.Linear = when.LinearWebhook.GatewayRef
	}
	if when.GenericWebhook != nil {
		preserved.Generic = when.GenericWebhook.GatewayRef
	}
	if preserved.GitHub == nil && preserved.Linear == nil && preserved.Generic == nil {
		deleteAnnotation(dst.Annotations, preservedWebhookGatewayRefsAnnotation)
		return nil
	}
	data, err := json.Marshal(preserved)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedWebhookGatewayRefsAnnotation] = string(data)
	return nil
}

func restorePreservedWebhookGatewayRefs(annotations map[string]string, when *v1alpha2.When) {
	raw, ok := annotations[preservedWebhookGatewayRefsAnnotation]
	if !ok || raw == "" {
		return
	}
	var preserved preservedWebhookGatewayRefs
	if err := json.Unmarshal([]byte(raw), &preserved); err != nil {
		return
	}
	if when.GitHubWebhook != nil && when.GitHubWebhook.GatewayRef == nil {
		when.GitHubWebhook.GatewayRef = preserved.GitHub
	}
	if when.LinearWebhook != nil && when.LinearWebhook.GatewayRef == nil {
		when.LinearWebhook.GatewayRef = preserved.Linear
	}
	if when.GenericWebhook != nil && when.GenericWebhook.GatewayRef == nil {
		when.GenericWebhook.GatewayRef = preserved.Generic
	}
}

func setPreservedNameTemplateAnnotation(dst *v1alpha1.TaskSpawner, nameTemplate string) {
	if nameTemplate == "" {
		deleteAnnotation(dst.Annotations, preservedNameTemplateAnnotation)
		return
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedNameTemplateAnnotation] = nameTemplate
}

func restorePreservedNameTemplate(annotations map[string]string, dst *v1alpha2.TaskTemplate) {
	if dst.NameTemplate != "" {
		return
	}
	if v, ok := annotations[preservedNameTemplateAnnotation]; ok {
		dst.NameTemplate = v
	}
}

// setPreservedConcurrencyAnnotation records the concurrency group on a
// v1alpha1 object, clearing the annotation when there is nothing to preserve.
func setPreservedConcurrencyAnnotation(dst *metav1.ObjectMeta, concurrency *v1alpha2.TaskConcurrency) {
	if concurrency == nil || concurrency.Group == "" {
		deleteAnnotation(dst.Annotations, preservedConcurrencyGroupAnnotation)
		return
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedConcurrencyGroupAnnotation] = concurrency.Group
}

// preservedConcurrency returns the concurrency recorded in the preservation
// annotation, or nil when absent. Values the v1alpha2 schema would reject are
// ignored, because the annotation can be edited through v1alpha1 where that
// validation is not enforced.
func preservedConcurrency(annotations map[string]string) *v1alpha2.TaskConcurrency {
	group := annotations[preservedConcurrencyGroupAnnotation]
	if group == "" || utf8.RuneCountInString(group) > v1alpha2.TaskConcurrencyGroupMaxLength {
		return nil
	}
	return &v1alpha2.TaskConcurrency{Group: group}
}

// setPreservedSlackExcludeFilters records spec.when.slack.excludeFilters in an
// annotation on the v1alpha1 object so the rules survive a v1alpha1 round-trip.
// The annotation is cleared when there is nothing to preserve.
func setPreservedSlackExcludeFilters(dst *v1alpha1.TaskSpawner, slack *v1alpha2.Slack) error {
	if slack == nil || len(slack.ExcludeFilters) == 0 {
		deleteAnnotation(dst.Annotations, preservedSlackExcludeFiltersAnnotation)
		return nil
	}
	data, err := json.Marshal(slack.ExcludeFilters)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedSlackExcludeFiltersAnnotation] = string(data)
	return nil
}

// restorePreservedSlackExcludeFilters restores excludeFilters dropped by a
// v1alpha1 round-trip, unless the v1alpha2 object already carries the field.
func restorePreservedSlackExcludeFilters(annotations map[string]string, slack *v1alpha2.Slack) {
	if slack == nil || len(slack.ExcludeFilters) > 0 {
		return
	}
	raw, ok := annotations[preservedSlackExcludeFiltersAnnotation]
	if !ok || raw == "" {
		return
	}
	var excludeFilters []v1alpha2.SlackFilter
	if err := json.Unmarshal([]byte(raw), &excludeFilters); err != nil || len(excludeFilters) == 0 {
		// The annotation is best-effort preservation data and can be set by
		// users; malformed data must not block API version conversion.
		return
	}
	if !validSlackExcludeFilters(excludeFilters) {
		return
	}
	slack.ExcludeFilters = excludeFilters
}

// validSlackExcludeFilters reports whether restored annotation data satisfies
// every constraint declared on v1alpha2 Slack.ExcludeFilters: a bounded list of
// rules, each rule setting at least one non-empty criterion, and each channel
// list bounded, well-formed, and duplicate-free (the field is a set). Data that
// fails any of these is treated the same as malformed JSON — ignored entirely
// rather than partially applied — so conversion can never produce a hub object
// that a v1alpha2 write would have rejected.
//
// The at-least-one-criterion check matters most: a rule with no criteria set
// matches every message, so restoring one would silently stop the spawner from
// firing anywhere. That is the inversion the CEL rule exists to prevent, so the
// restore path has to prevent it too.
func validSlackExcludeFilters(excludeFilters []v1alpha2.SlackFilter) bool {
	if len(excludeFilters) > v1alpha2.SlackExcludeFiltersMaxItems {
		return false
	}
	for _, filter := range excludeFilters {
		if !validSlackExcludeFilter(filter) {
			return false
		}
	}
	return true
}

func validSlackExcludeFilter(filter v1alpha2.SlackFilter) bool {
	if !validSlackFilterChannels(filter.Channels) {
		return false
	}
	// Driven by the API package's criteria list so this check and the CEL rule
	// cannot drift apart as criteria are added.
	set := criteriaWithValues(filter)
	for _, criterion := range v1alpha2.SlackFilterMatchCriteria() {
		if set[criterion] {
			return true
		}
	}
	return false
}

func validSlackFilterChannels(channels []string) bool {
	if len(channels) > v1alpha2.SlackFilterChannelsMaxItems {
		return false
	}
	seen := make(map[string]struct{}, len(channels))
	for _, id := range channels {
		if !slackFilterChannelIDPattern.MatchString(id) {
			return false
		}
		if _, dup := seen[id]; dup {
			return false
		}
		seen[id] = struct{}{}
	}
	return true
}

// setPreservedSlackReactionTriggers removes the reaction triggers from the
// v1alpha1 triggers list and records their reaction blocks in an annotation so
// they survive a v1alpha1 round-trip. The annotation is cleared when there is
// nothing to preserve.
func setPreservedSlackReactionTriggers(dst *v1alpha1.TaskSpawner, slack *v1alpha2.Slack) error {
	var reactions []v1alpha2.SlackReactionTrigger
	if slack != nil {
		for _, trigger := range slack.Triggers {
			if trigger.Reaction != nil {
				reactions = append(reactions, *trigger.Reaction)
			}
		}
	}
	if len(reactions) == 0 {
		deleteAnnotation(dst.Annotations, preservedSlackReactionTriggersAnnotation)
		return nil
	}
	// convertViaJSON keeps the list aligned with the hub's, with each reaction
	// trigger reduced to an empty trigger, so drop them by index.
	var triggers []v1alpha1.SlackTrigger
	for i, trigger := range dst.Spec.When.Slack.Triggers {
		if slack.Triggers[i].Reaction == nil {
			triggers = append(triggers, trigger)
		}
	}
	dst.Spec.When.Slack.Triggers = triggers
	data, err := json.Marshal(reactions)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedSlackReactionTriggersAnnotation] = string(data)
	return nil
}

// restorePreservedSlackReactionTriggers appends the reaction triggers dropped
// by a v1alpha1 round-trip, unless the v1alpha2 object already carries one.
// Triggers use OR semantics, so appending rather than restoring the original
// positions does not change what fires the spawner.
//
// Like the other preserved fields, the annotation wins over what the v1alpha1
// client wrote: a v1alpha1 client that sets triggers to [] to mean "every bot
// mention" gets the preserved reaction triggers back, making the spawner
// reaction-only, unless it also drops the annotation.
func restorePreservedSlackReactionTriggers(annotations map[string]string, slack *v1alpha2.Slack) {
	if slack == nil {
		return
	}
	for _, trigger := range slack.Triggers {
		if trigger.Reaction != nil {
			return
		}
	}
	raw, ok := annotations[preservedSlackReactionTriggersAnnotation]
	if !ok || raw == "" {
		return
	}
	var reactions []v1alpha2.SlackReactionTrigger
	if err := json.Unmarshal([]byte(raw), &reactions); err != nil || len(reactions) == 0 {
		// The annotation is best-effort preservation data and can be set by
		// users; malformed data must not block API version conversion.
		return
	}
	if !validSlackReactionTriggers(reactions, len(slack.Triggers)) {
		return
	}
	for _, reaction := range reactions {
		slack.Triggers = append(slack.Triggers, v1alpha2.SlackTrigger{Reaction: &reaction})
	}
}

// validSlackReactionTriggers reports whether restored annotation data satisfies
// every constraint declared on v1alpha2 Slack.Triggers[].Reaction: each name
// set, bounded, and matching the name pattern, each message pattern bounded, and the
// triggers list, with the existing triggers, within its maxItems. Data that
// fails any of these is ignored entirely rather than partially applied, so
// conversion can never produce a hub object that a v1alpha2 write would have
// rejected.
func validSlackReactionTriggers(reactions []v1alpha2.SlackReactionTrigger, existing int) bool {
	if existing+len(reactions) > v1alpha2.SlackTriggersMaxItems {
		return false
	}
	for _, reaction := range reactions {
		if reaction.Name == "" || utf8.RuneCountInString(reaction.Name) > v1alpha2.SlackReactionMaxLength {
			return false
		}
		if !slackReactionPattern.MatchString(reaction.Name) {
			return false
		}
		if utf8.RuneCountInString(reaction.MessagePattern) > v1alpha2.SlackReactionMessagePatternMaxLength {
			return false
		}
	}
	return true
}

// setPreservedContextGitHubAppAuth records the githubAppAuth block of each
// context source (keyed by source name) into an annotation on the v1alpha1
// object so it survives a v1alpha1 round-trip. The annotation is cleared when
// no context source uses GitHub App auth.
func setPreservedContextGitHubAppAuth(dst *v1alpha1.TaskSpawner, template v1alpha2.TaskTemplate) error {
	preserved := map[string]v1alpha2.GitHubAppContextAuth{}
	for _, cs := range template.ContextSources {
		if cs.HTTP != nil && cs.HTTP.GitHubAppAuth != nil {
			preserved[cs.Name] = *cs.HTTP.GitHubAppAuth
		}
	}
	if len(preserved) == 0 {
		deleteAnnotation(dst.Annotations, preservedContextGitHubAppAuthAnnotation)
		return nil
	}
	data, err := json.Marshal(preserved)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedContextGitHubAppAuthAnnotation] = string(data)
	return nil
}

// restorePreservedContextGitHubAppAuth restores githubAppAuth blocks dropped by
// a v1alpha1 round-trip onto the matching context sources (by name), unless the
// source already carries the field.
func restorePreservedContextGitHubAppAuth(annotations map[string]string, dst *v1alpha2.TaskTemplate) error {
	raw, ok := annotations[preservedContextGitHubAppAuthAnnotation]
	if !ok || raw == "" {
		return nil
	}
	preserved := map[string]v1alpha2.GitHubAppContextAuth{}
	if err := json.Unmarshal([]byte(raw), &preserved); err != nil {
		// The annotation is best-effort preservation data and can be set by
		// users; malformed data must not block API version conversion.
		return nil
	}
	for i := range dst.ContextSources {
		cs := &dst.ContextSources[i]
		if cs.HTTP == nil || cs.HTTP.GitHubAppAuth != nil {
			continue
		}
		if auth, ok := preserved[cs.Name]; ok {
			restored := auth
			cs.HTTP.GitHubAppAuth = &restored
		}
	}
	return nil
}

func setPreservedTaskSpawnerCredentials(dst *v1alpha1.TaskSpawner, credentials []v1alpha2.SpawnerCredential) error {
	if len(credentials) == 0 {
		deleteAnnotation(dst.Annotations, preservedTaskSpawnerCredentialsAnnotation)
		return nil
	}
	data, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedTaskSpawnerCredentialsAnnotation] = string(data)

	fallback := taskSpawnerCredentialFallback(credentials)
	dst.Spec.TaskTemplate.Credentials = v1alpha1.Credentials{
		Type: v1alpha1.CredentialType(fallback.Type),
		SecretRef: &v1alpha1.SecretReference{
			Name: fallback.SecretRef.Name,
		},
	}
	return nil
}

func restorePreservedTaskSpawnerCredentials(annotations map[string]string, dst *v1alpha2.TaskSpawnerSpec) error {
	raw, ok := annotations[preservedTaskSpawnerCredentialsAnnotation]
	if !ok || raw == "" {
		return nil
	}
	var credentials []v1alpha2.SpawnerCredential
	if err := json.Unmarshal([]byte(raw), &credentials); err != nil || len(credentials) == 0 {
		return nil
	}
	if !matchesProjectedSpawnerCredential(dst.TaskTemplate.Credentials, taskSpawnerCredentialFallback(credentials)) {
		return nil
	}
	dst.Credentials = credentials
	dst.TaskTemplate.Credentials = nil
	if dst.TaskTemplate.Worker != nil {
		dst.TaskTemplate.Worker.Credentials = nil
	}
	return nil
}

func setPreservedGitHubCommentsReporting(dst *v1alpha1.TaskSpawner, when v1alpha2.When) error {
	preserved := preservedGitHubCommentsReporting{
		GitHubIssues:       preservedCommentsSource(gitHubIssuesReporting(when)),
		GitHubPullRequests: preservedCommentsSource(gitHubPullRequestsReporting(when)),
		GitHubWebhook:      preservedCommentsSource(gitHubWebhookReporting(when)),
	}
	if preserved.GitHubIssues == nil && preserved.GitHubPullRequests == nil && preserved.GitHubWebhook == nil {
		deleteAnnotation(dst.Annotations, preservedGitHubCommentsReportingAnnotation)
		return nil
	}

	data, err := json.Marshal(preserved)
	if err != nil {
		return err
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	dst.Annotations[preservedGitHubCommentsReportingAnnotation] = string(data)

	if preserved.GitHubIssues != nil {
		dst.Spec.When.GitHubIssues.Reporting.Enabled = true
	}
	if preserved.GitHubPullRequests != nil {
		dst.Spec.When.GitHubPullRequests.Reporting.Enabled = true
	}
	if preserved.GitHubWebhook != nil {
		dst.Spec.When.GitHubWebhook.Reporting.Enabled = true
	}
	return nil
}

func restorePreservedGitHubCommentsReporting(annotations map[string]string, when *v1alpha2.When) {
	raw, ok := annotations[preservedGitHubCommentsReportingAnnotation]
	if !ok || raw == "" {
		return
	}
	var preserved preservedGitHubCommentsReporting
	if err := json.Unmarshal([]byte(raw), &preserved); err != nil {
		return
	}
	restoreCommentsSource(preserved.GitHubIssues, gitHubIssuesReporting(*when))
	restoreCommentsSource(preserved.GitHubPullRequests, gitHubPullRequestsReporting(*when))
	restoreCommentsSource(preserved.GitHubWebhook, gitHubWebhookReporting(*when))
}

func preservedCommentsSource(reporting *v1alpha2.GitHubReporting) *preservedGitHubCommentsSource {
	if reporting == nil || reporting.Comments == nil {
		return nil
	}
	return &preservedGitHubCommentsSource{
		Enabled:  reporting.Enabled,
		Comments: *reporting.Comments,
	}
}

func restoreCommentsSource(preserved *preservedGitHubCommentsSource, reporting *v1alpha2.GitHubReporting) {
	if preserved == nil || reporting == nil || !reporting.Enabled {
		return
	}
	comments := preserved.Comments
	reporting.Comments = &comments
	reporting.Enabled = preserved.Enabled
}

func gitHubIssuesReporting(when v1alpha2.When) *v1alpha2.GitHubReporting {
	if when.GitHubIssues == nil {
		return nil
	}
	return when.GitHubIssues.Reporting
}

func gitHubPullRequestsReporting(when v1alpha2.When) *v1alpha2.GitHubReporting {
	if when.GitHubPullRequests == nil {
		return nil
	}
	return when.GitHubPullRequests.Reporting
}

func gitHubWebhookReporting(when v1alpha2.When) *v1alpha2.GitHubReporting {
	if when.GitHubWebhook == nil {
		return nil
	}
	return when.GitHubWebhook.Reporting
}

func taskSpawnerCredentialFallback(credentials []v1alpha2.SpawnerCredential) v1alpha2.SpawnerCredential {
	fallback := credentials[0]
	for _, credential := range credentials[1:] {
		if credential.Name < fallback.Name {
			fallback = credential
		}
	}
	return fallback
}

func matchesProjectedSpawnerCredential(credentials *v1alpha2.Credentials, projected v1alpha2.SpawnerCredential) bool {
	return credentials != nil &&
		credentials.Type == projected.Type &&
		credentials.SecretRef != nil &&
		credentials.SecretRef.Name == projected.SecretRef.Name
}

func foldTaskSpawnerForward(src *v1alpha1.TaskSpawnerSpec, dst *v1alpha2.TaskSpawnerSpec) {
	foldTaskTemplateAgentConfigRefForward(&src.TaskTemplate, &dst.TaskTemplate)

	if src.PollInterval != "" {
		if gi := dst.When.GitHubIssues; gi != nil && gi.PollInterval == "" {
			gi.PollInterval = src.PollInterval
		}
		if pr := dst.When.GitHubPullRequests; pr != nil && pr.PollInterval == "" {
			pr.PollInterval = src.PollInterval
		}
		if j := dst.When.Jira; j != nil && j.PollInterval == "" {
			j.PollInterval = src.PollInterval
		}
	}

	if gi := src.When.GitHubIssues; gi != nil && dst.When.GitHubIssues != nil {
		foldLegacyCommentPolicy(&dst.When.GitHubIssues.CommentPolicy, gi.TriggerComment, gi.ExcludeComments)
	}
	if pr := src.When.GitHubPullRequests; pr != nil && dst.When.GitHubPullRequests != nil {
		foldLegacyCommentPolicy(&dst.When.GitHubPullRequests.CommentPolicy, pr.TriggerComment, pr.ExcludeComments)
	}
}

func foldTaskTemplateAgentConfigRefForward(src *v1alpha1.TaskTemplate, dst *v1alpha2.TaskTemplate) {
	if len(dst.AgentConfigRefs) == 0 && src.AgentConfigRef != nil {
		dst.AgentConfigRefs = []v1alpha2.AgentConfigReference{{Name: src.AgentConfigRef.Name}}
	}
}

func backfillTaskTemplateLegacyWorkerFields(src *v1alpha2.TaskTemplate, dst *v1alpha1.TaskTemplate) error {
	if src.WorkerPoolRef != nil || src.Worker == nil {
		return nil
	}
	worker := src.Worker

	if dst.Type == "" {
		dst.Type = worker.Type
	}
	if dst.Credentials.Type == "" && worker.Credentials != nil {
		if err := convertViaJSON(worker.Credentials, &dst.Credentials); err != nil {
			return err
		}
	}
	if dst.Model == "" {
		dst.Model = worker.Model
	}
	if dst.Effort == "" {
		dst.Effort = worker.Effort
	}
	if dst.Image == "" {
		dst.Image = worker.Image
	}
	if dst.WorkspaceRef == nil && worker.WorkspaceRef != nil {
		if err := convertViaJSON(worker.WorkspaceRef, &dst.WorkspaceRef); err != nil {
			return err
		}
	}
	if len(dst.AgentConfigRefs) == 0 && len(worker.AgentConfigRefs) > 0 {
		if err := convertViaJSON(&worker.AgentConfigRefs, &dst.AgentConfigRefs); err != nil {
			return err
		}
	}
	if dst.PodOverrides == nil && worker.PodOverrides != nil {
		if err := convertViaJSON(worker.PodOverrides, &dst.PodOverrides); err != nil {
			return err
		}
	}
	return nil
}

func foldLegacyCommentPolicy(policy **v1alpha2.GitHubCommentPolicy, trigger string, exclude []string) {
	if trigger == "" && len(exclude) == 0 {
		return
	}
	if *policy == nil {
		*policy = &v1alpha2.GitHubCommentPolicy{}
	}
	if trigger != "" && (*policy).TriggerComment == "" {
		(*policy).TriggerComment = trigger
	}
	if len(exclude) > 0 && len((*policy).ExcludeComments) == 0 {
		(*policy).ExcludeComments = copyStrings(exclude)
	}
}

func backfillTaskSpawnerLegacy(spec *v1alpha1.TaskSpawnerSpec) {
	if spec.PollInterval == "" {
		spec.PollInterval = commonPollingInterval(spec.When)
	}
	if gi := spec.When.GitHubIssues; gi != nil {
		backfillGitHubIssuesLegacy(gi)
	}
	if pr := spec.When.GitHubPullRequests; pr != nil {
		backfillGitHubPullRequestsLegacy(pr)
	}
}

func commonPollingInterval(when v1alpha1.When) string {
	var common string
	for _, interval := range []string{
		pollIntervalFromGitHubIssues(when.GitHubIssues),
		pollIntervalFromGitHubPullRequests(when.GitHubPullRequests),
		pollIntervalFromJira(when.Jira),
	} {
		if interval == "" {
			continue
		}
		if common == "" {
			common = interval
			continue
		}
		if common != interval {
			return ""
		}
	}
	return common
}

func pollIntervalFromGitHubIssues(source *v1alpha1.GitHubIssues) string {
	if source == nil {
		return ""
	}
	return source.PollInterval
}

func pollIntervalFromGitHubPullRequests(source *v1alpha1.GitHubPullRequests) string {
	if source == nil {
		return ""
	}
	return source.PollInterval
}

func pollIntervalFromJira(source *v1alpha1.Jira) string {
	if source == nil {
		return ""
	}
	return source.PollInterval
}

func backfillGitHubIssuesLegacy(source *v1alpha1.GitHubIssues) {
	if source.CommentPolicy == nil || !commentPolicyFitsLegacyFields(source.CommentPolicy) {
		return
	}
	source.TriggerComment = source.CommentPolicy.TriggerComment
	source.ExcludeComments = copyStrings(source.CommentPolicy.ExcludeComments)
	source.CommentPolicy = nil
}

func backfillGitHubPullRequestsLegacy(source *v1alpha1.GitHubPullRequests) {
	if source.CommentPolicy == nil || !commentPolicyFitsLegacyFields(source.CommentPolicy) {
		return
	}
	source.TriggerComment = source.CommentPolicy.TriggerComment
	source.ExcludeComments = copyStrings(source.CommentPolicy.ExcludeComments)
	source.CommentPolicy = nil
}

func commentPolicyFitsLegacyFields(policy *v1alpha1.GitHubCommentPolicy) bool {
	return len(policy.AllowedUsers) == 0 &&
		len(policy.AllowedTeams) == 0 &&
		policy.MinimumPermission == ""
}
