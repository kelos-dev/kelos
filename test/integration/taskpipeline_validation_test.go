package integration

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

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

	It("keeps results references and resolved locations immutable", func() {
		for _, external := range []bool{false, true} {
			name := "storage-inline"
			if external {
				name = "storage-external"
			}
			p := validPipeline(name)
			ref := &kelos.ResultsStorageReference{Name: "managed"}
			if external {
				p.Spec.ResultsStorageRef = ref
			}
			Expect(k8sClient.Create(ctx, p)).To(Succeed())
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, p))).To(Succeed()) })
			key := client.ObjectKeyFromObject(p)
			Eventually(func(g Gomega) {
				current := &kelos.TaskPipeline{}
				g.Expect(k8sClient.Get(ctx, key, current)).To(Succeed())
				if external {
					current.Spec.ResultsStorageRef = nil
				} else {
					current.Spec.ResultsStorageRef = ref
				}
				g.Expect(k8sClient.Update(ctx, current, client.DryRunAll)).To(MatchError(ContainSubstring("resultsStorageRef is immutable")))
			}).Should(Succeed())
			if external {
				Eventually(func(g Gomega) {
					current := &kelos.TaskPipeline{}
					g.Expect(k8sClient.Get(ctx, key, current)).To(Succeed())
					current.Status.ResultsStorage = &kelos.ResultsStorage{Type: "gcs", GCS: kelos.GCSResultsStorage{Bucket: "example-results"}}
					g.Expect(k8sClient.Status().Update(ctx, current)).To(Succeed())
					current.Status.ResultsStorage.GCS.Bucket = "changed"
					g.Expect(k8sClient.Status().Update(ctx, current, client.DryRunAll)).To(MatchError(ContainSubstring("Resolved results storage is immutable")))
				}).Should(Succeed())
			}
		}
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
