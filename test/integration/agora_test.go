package integration

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

var _ = Describe("Agora TaskSpawner", func() {
	It("requires trusted senders and mounts only the mailbox Secret keys in the spawner", func() {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "test-agora-spawner"}}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		ts := &kelos.TaskSpawner{
			ObjectMeta: metav1.ObjectMeta{Name: "reviewer", Namespace: ns.Name},
			Spec: kelos.TaskSpawnerSpec{
				When: kelos.When{Agora: &kelos.Agora{
					SecretRef:    kelos.SecretReference{Name: "reviewer-mailbox"},
					PollInterval: "10s",
				}},
				TaskTemplate: kelos.TaskTemplate{Worker: &kelos.WorkerSpec{
					Type:        "codex",
					Credentials: &kelos.Credentials{Type: kelos.CredentialTypeOAuth, SecretRef: &kelos.SecretReference{Name: "codex"}},
				}},
			},
		}
		Expect(k8sClient.Create(ctx, ts)).To(MatchError(ContainSubstring("allowedSenders")))
		ts.Spec.When.Agora.AllowedSenders = []string{"aloop"}
		ts.Spec.When.Cron = &kelos.Cron{Schedule: "0 * * * *"}
		Expect(k8sClient.Create(ctx, ts)).To(MatchError(ContainSubstring("agora cannot be combined")))
		ts.Spec.When.Cron = nil
		Expect(k8sClient.Create(ctx, ts)).To(Succeed())

		Eventually(func(g Gomega) {
			var deployment appsv1.Deployment
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(ts), &deployment)).To(Succeed())
			container := deployment.Spec.Template.Spec.Containers[0]
			g.Expect(container.Args).To(ContainElement("--agora-secret-name=reviewer-mailbox"))
			for _, key := range []string{"AGORA_URL", "AGORA_TOKEN"} {
				g.Expect(container.Env).To(ContainElement(corev1.EnvVar{
					Name: key,
					ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{Name: "reviewer-mailbox"},
						Key:                  key,
					}},
				}))
			}
		}, "30s", "250ms").Should(Succeed())
	})
})
