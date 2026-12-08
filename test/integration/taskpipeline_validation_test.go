package integration

import (
	"fmt"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

var _ = Describe("TaskPipeline API validation", func() {
	const ns = "test-taskpipeline-validation"

	BeforeEach(func() {
		namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}
		_ = k8sClient.Create(ctx, namespace)
	})

	validPipeline := func(name string) *kelos.TaskPipeline {
		return &kelos.TaskPipeline{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: kelos.TaskPipelineSpec{Stages: []kelos.PipelineStage{
				{
					Name: "plan",
					Matrix: &kelos.PipelineMatrix{Items: []map[string]string{
						{"component": "api"},
						{"component": "controller"},
					}},
					TaskTemplate: kelos.PipelineTaskTemplate{
						Worker: &kelos.WorkerSpec{
							Type:        "codex",
							Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
						},
						Prompt: "Plan the work",
					},
				},
				{
					Name: "implement",
					TaskTemplate: kelos.PipelineTaskTemplate{
						WorkerPoolRef: &kelos.WorkerPoolReference{Name: "workers"},
						Prompt:        `Implement {{index .Stages "plan" 0 "Results" "plan"}}`,
					},
				},
			}},
		}
	}

	It("accepts ordered stages with matrix fan-out", func() {
		Expect(k8sClient.Create(ctx, validPipeline("valid"), client.DryRunAll)).To(Succeed())
	})

	It("rejects missing stages", func() {
		pipeline := &kelos.TaskPipeline{ObjectMeta: metav1.ObjectMeta{Name: "missing-stages", Namespace: ns}}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("rejects duplicate stage names", func() {
		pipeline := validPipeline("duplicate-stages")
		pipeline.Spec.Stages[1].Name = pipeline.Spec.Stages[0].Name
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("rejects an invalid stage name", func() {
		pipeline := validPipeline("invalid-stage-name")
		pipeline.Spec.Stages[0].Name = "Not DNS"
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("rejects an empty matrix item", func() {
		pipeline := validPipeline("empty-matrix")
		pipeline.Spec.Stages[0].Matrix = &kelos.PipelineMatrix{
			Items: []map[string]string{{}},
		}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("rejects matrix items with different keys", func() {
		pipeline := validPipeline("different-matrix-keys")
		pipeline.Spec.Stages[0].Matrix = &kelos.PipelineMatrix{Items: []map[string]string{
			{"component": "api"},
			{"focus": "tests"},
		}}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("accepts a matrix with itemsFrom", func() {
		pipeline := validPipeline("matrix-items-from")
		pipeline.Spec.Stages[1].Matrix = &kelos.PipelineMatrix{
			ItemsFrom: `{{index .Stages "plan" 0 "Results" "response" | b64dec}}`,
		}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).To(Succeed())
	})

	It("rejects a matrix with both items and itemsFrom", func() {
		pipeline := validPipeline("matrix-items-and-items-from")
		pipeline.Spec.Stages[0].Matrix.ItemsFrom = `[{"component": "api"}]`
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("exactly one of items or itemsFrom is required"))
	})

	It("rejects a matrix with neither items nor itemsFrom", func() {
		pipeline := validPipeline("matrix-without-items")
		pipeline.Spec.Stages[0].Matrix = &kelos.PipelineMatrix{}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("exactly one of items or itemsFrom is required"))
	})

	It("accepts the dynamic matrix pipeline example", func() {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "07-task-pipeline", "dynamic-matrix-pipeline.yaml"))
		Expect(err).NotTo(HaveOccurred())
		pipeline := &kelos.TaskPipeline{}
		Expect(yaml.UnmarshalStrict(data, pipeline)).To(Succeed())
		pipeline.Namespace = ns
		Expect(pipeline.Spec.Stages[1].Matrix.ItemsFrom).NotTo(BeEmpty())
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).To(Succeed())
	})

	It("accepts ttlSecondsAfterFinished", func() {
		pipeline := validPipeline("ttl")
		ttl := int32(3600)
		pipeline.Spec.TTLSecondsAfterFinished = &ttl
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).To(Succeed())
	})

	It("rejects a negative ttlSecondsAfterFinished", func() {
		pipeline := validPipeline("negative-ttl")
		ttl := int32(-1)
		pipeline.Spec.TTLSecondsAfterFinished = &ttl
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("accepts stage when expressions", func() {
		pipeline := validPipeline("when-expressions")
		pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{
			{
				Input:    `{{index .Stages "plan" 0 "Results" "route"}}`,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"implement"},
			},
			{
				Input:    `{{index .Stages "plan" 0 "Results" "risk"}}`,
				Operator: kelos.PipelineWhenOperatorNotIn,
				Values:   []string{"high", "needs review", "a"},
			},
		}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).To(Succeed())
	})

	It("rejects an unknown when expression operator", func() {
		pipeline := validPipeline("unknown-when-operator")
		pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
			Input:    "value",
			Operator: "Equals",
			Values:   []string{"value"},
		}}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("spec.stages[1].when[0].operator"))
	})

	It("rejects a when expression without values", func() {
		pipeline := validPipeline("when-without-values")
		pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
			Input:    "value",
			Operator: kelos.PipelineWhenOperatorIn,
		}}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("spec.stages[1].when[0].values"))
	})

	It("rejects a when expression with an empty input", func() {
		pipeline := validPipeline("when-empty-input")
		pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
			Operator: kelos.PipelineWhenOperatorIn,
			Values:   []string{"value"},
		}}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("spec.stages[1].when[0].input"))
	})

	It("rejects more than eight when expressions on a stage", func() {
		pipeline := validPipeline("too-many-when-expressions")
		for i := 0; i < 9; i++ {
			pipeline.Spec.Stages[1].When = append(pipeline.Spec.Stages[1].When, kelos.PipelineWhenExpression{
				Input:    "value",
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"value"},
			})
		}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("spec.stages[1].when: Too many"))
	})

	It("rejects more than 32 when expression values", func() {
		pipeline := validPipeline("too-many-when-values")
		values := make([]string, 33)
		for i := range values {
			values[i] = fmt.Sprintf("value-%d", i)
		}
		pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
			Input:    "value",
			Operator: kelos.PipelineWhenOperatorIn,
			Values:   values,
		}}
		err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("spec.stages[1].when[0].values: Too many"))
	})

	DescribeTable("rejects when expression values with surrounding whitespace",
		func(name, value string) {
			pipeline := validPipeline("when-padded-" + name)
			pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
				Input:    "value",
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"docs", value},
			}}
			err := k8sClient.Create(ctx, pipeline, client.DryRunAll)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("spec.stages[1].when[0].values[1]"))
			Expect(err.Error()).To(ContainSubstring("should match"))
		},
		Entry("trailing newline", "newline", "incident\n"),
		Entry("leading space", "space", " incident"),
		Entry("trailing vertical tab", "vtab", "incident\v"),
		Entry("trailing next line", "nel", "incident\u0085"),
		Entry("trailing no-break space", "nbsp", "incident\u00a0"),
		Entry("leading line separator", "lsep", "\u2028incident"),
		Entry("whitespace only", "blank", " "),
	)

	It("accepts the conditional pipeline example", func() {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "07-task-pipeline", "conditional-pipeline.yaml"))
		Expect(err).NotTo(HaveOccurred())
		pipeline := &kelos.TaskPipeline{}
		Expect(yaml.UnmarshalStrict(data, pipeline)).To(Succeed())
		pipeline.Namespace = ns
		Expect(pipeline.Spec.Stages[1].When).NotTo(BeEmpty())
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).To(Succeed())
	})

	It("rejects multiple execution sources", func() {
		pipeline := validPipeline("multiple-execution-sources")
		pipeline.Spec.Stages[0].TaskTemplate.WorkerPoolRef = &kelos.WorkerPoolReference{Name: "workers"}
		Expect(k8sClient.Create(ctx, pipeline, client.DryRunAll)).NotTo(Succeed())
	})

	It("rejects stage updates", func() {
		pipeline := validPipeline("immutable-stages")
		Expect(k8sClient.Create(ctx, pipeline)).To(Succeed())
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, pipeline))).To(Succeed())
			Expect(k8sClient.DeleteAllOf(ctx, &kelos.Task{},
				client.InNamespace(ns),
				client.MatchingLabels{"kelos.dev/taskpipeline": pipeline.Name},
			)).To(Succeed())
		})

		Eventually(func() string {
			var current kelos.TaskPipeline
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(pipeline), &current); err != nil {
				return err.Error()
			}
			current.Spec.Stages[0].TaskTemplate.Prompt = "Replace the plan"
			err := k8sClient.Update(ctx, &current, client.DryRunAll)
			if err == nil {
				return ""
			}
			return err.Error()
		}, controllerSettleTimeout).Should(ContainSubstring("TaskPipeline stages are immutable after creation"))
	})
})
