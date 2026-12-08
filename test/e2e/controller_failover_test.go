package e2e

import (
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/test/e2e/framework"
)

var _ = Describe("Controller failover", Serial, func() {
	f := framework.NewFramework("controller-failover")

	It("continues reconciling after the elected controller pod is lost", func(ctx SpecContext) {
		const ns = "kelos-system"
		deployments := f.Clientset.AppsV1().Deployments(ns)
		deploy, err := deployments.Get(ctx, "kelos-controller-manager", metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		if deploy.Spec.Replicas == nil || *deploy.Spec.Replicas < 2 {
			Skip("Controller failover requires controller.replicas >= 2")
		}
		Eventually(func(g Gomega) {
			deploy, err := deployments.Get(ctx, "kelos-controller-manager", metav1.GetOptions{})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(deploy.Status.ReadyReplicas).To(BeNumerically(">=", 2))
		}, time.Minute, time.Second).Should(Succeed())

		lease := f.Clientset.CoordinationV1().Leases(ns)
		holder := func() string {
			current, err := lease.Get(ctx, "kelos-controller-leader-election", metav1.GetOptions{})
			if err != nil || current.Spec.HolderIdentity == nil {
				return ""
			}
			return *current.Spec.HolderIdentity
		}
		var elected string
		Eventually(func() string { elected = holder(); return elected }, time.Minute, time.Second).ShouldNot(BeEmpty())
		pod, _, _ := strings.Cut(elected, "_")
		Expect(f.Clientset.CoreV1().Pods(ns).Delete(ctx, pod, metav1.DeleteOptions{})).To(Succeed())
		Eventually(holder, time.Minute, time.Second).Should(And(Not(BeEmpty()), Not(Equal(elected))))

		f.CreateWorkspace(&kelos.Workspace{
			ObjectMeta: metav1.ObjectMeta{Name: "failover"},
			Spec:       kelos.WorkspaceSpec{Repo: "https://github.com/kelos-dev/kelos", GHProxy: &kelos.WorkspaceGHProxy{}},
		})
		f.WaitForDeploymentAvailable("ghproxy-failover")
	})
})
