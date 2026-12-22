package integration

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

var _ = Describe("WorkerPool Controller", func() {
	const (
		timeout  = time.Second * 10
		interval = time.Millisecond * 250
	)

	Context("When creating a WorkerPool", func() {
		It("Should create a StatefulSet, Service, and update status", func() {
			By("Creating a namespace")
			ns := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-workerpool",
				},
			}
			Expect(k8sClient.Create(ctx, ns)).Should(Succeed())

			By("Creating a Workspace resource")
			ws := &kelos.Workspace{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "pool-workspace",
					Namespace: ns.Name,
				},
				Spec: kelos.WorkspaceSpec{
					Repo: "https://github.com/example/repo.git",
					Ref:  "main",
				},
			}
			Expect(k8sClient.Create(ctx, ws)).Should(Succeed())

			By("Creating a WorkerPool")
			pool := &kelos.WorkerPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-pool",
					Namespace: ns.Name,
				},
				Spec: kelos.WorkerPoolSpec{
					Worker: kelos.WorkerSpec{
						Type: "claude-code",
						Credentials: &kelos.Credentials{
							Type: kelos.CredentialTypeNone,
						},
						WorkspaceRef: &kelos.WorkspaceReference{
							Name: "pool-workspace",
						},
					},
					Replicas: ptr.To(int32(2)),
					VolumeClaimTemplate: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse("5Gi"),
							},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, pool)).Should(Succeed())

			By("Verifying a StatefulSet is created")
			stsKey := types.NamespacedName{Name: "wp-test-pool", Namespace: ns.Name}
			createdSTS := &appsv1.StatefulSet{}
			Eventually(func() bool {
				err := k8sClient.Get(ctx, stsKey, createdSTS)
				return err == nil
			}, timeout, interval).Should(BeTrue())

			Expect(createdSTS.Spec.Replicas).NotTo(BeNil())
			Expect(*createdSTS.Spec.Replicas).To(Equal(int32(2)))
			Expect(createdSTS.Spec.Template.Spec.Containers).NotTo(BeEmpty())
			Expect(createdSTS.Spec.Template.Spec.Containers[0].Command).To(
				Equal(expectedAgentProcessCommand("/kelos/bin/kelos-worker-runner", true)),
			)
			Expect(createdSTS.Spec.VolumeClaimTemplates).To(HaveLen(1))
			expectedSize := resource.MustParse("5Gi")
			gotSize := createdSTS.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]
			Expect(gotSize.Equal(expectedSize)).To(BeTrue())

			By("Verifying a headless Service is created")
			svcKey := types.NamespacedName{Name: "wp-test-pool", Namespace: ns.Name}
			createdSvc := &corev1.Service{}
			Eventually(func() bool {
				err := k8sClient.Get(ctx, svcKey, createdSvc)
				return err == nil
			}, timeout, interval).Should(BeTrue())

			Expect(createdSvc.Spec.ClusterIP).To(Equal(corev1.ClusterIPNone))

			By("Verifying WorkerPool status is updated")
			poolKey := types.NamespacedName{Name: "test-pool", Namespace: ns.Name}
			updatedPool := &kelos.WorkerPool{}
			Eventually(func() string {
				if err := k8sClient.Get(ctx, poolKey, updatedPool); err != nil {
					return ""
				}
				return updatedPool.Status.StatefulSetName
			}, timeout, interval).Should(Equal("wp-test-pool"))

			Expect(updatedPool.Status.ServiceName).To(Equal("wp-test-pool"))
			Expect(updatedPool.Status.Phase).To(Equal(kelos.WorkerPoolPhasePending))
			Expect(updatedPool.Spec.EnableExternalResults).To(BeFalse())

			By("Opting the pool into external results")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, poolKey, updatedPool)).To(Succeed())
				updatedPool.Spec.EnableExternalResults = true
				g.Expect(k8sClient.Update(ctx, updatedPool)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			By("Reporting the missing results backend on the pool")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, poolKey, updatedPool)).To(Succeed())
				g.Expect(updatedPool.Spec.EnableExternalResults).To(BeTrue())
				g.Expect(updatedPool.Status.Phase).To(Equal(kelos.WorkerPoolPhaseFailed))
				g.Expect(updatedPool.Status.Message).To(ContainSubstring("configured results backend"))
			}, timeout, interval).Should(Succeed())
		})
	})

	Context("When setting a PVC retention policy", func() {
		newPool := func(name, namespace string, policy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy) *kelos.WorkerPool {
			return &kelos.WorkerPool{
				ObjectMeta: metav1.ObjectMeta{
					Name:      name,
					Namespace: namespace,
				},
				Spec: kelos.WorkerPoolSpec{
					Worker: kelos.WorkerSpec{
						Type: "claude-code",
						Credentials: &kelos.Credentials{
							Type: kelos.CredentialTypeNone,
						},
						WorkspaceRef: &kelos.WorkspaceReference{
							Name: "pool-workspace",
						},
					},
					Replicas: ptr.To(int32(1)),
					VolumeClaimTemplate: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse("1Gi"),
							},
						},
					},
					PersistentVolumeClaimRetentionPolicy: policy,
				},
			}
		}

		It("Should propagate the policy to the StatefulSet and update it when changed", func() {
			ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "test-workerpool-pvc-retention"}}
			Expect(k8sClient.Create(ctx, ns)).Should(Succeed())

			ws := &kelos.Workspace{
				ObjectMeta: metav1.ObjectMeta{Name: "pool-workspace", Namespace: ns.Name},
				Spec:       kelos.WorkspaceSpec{Repo: "https://github.com/example/repo.git", Ref: "main"},
			}
			Expect(k8sClient.Create(ctx, ws)).Should(Succeed())

			By("Creating a WorkerPool that deletes PVCs on scale down")
			pool := newPool("retention-pool", ns.Name, &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
				WhenScaled: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
			})
			Expect(k8sClient.Create(ctx, pool)).Should(Succeed())

			stsKey := types.NamespacedName{Name: "wp-retention-pool", Namespace: ns.Name}
			Eventually(func(g Gomega) {
				sts := &appsv1.StatefulSet{}
				g.Expect(k8sClient.Get(ctx, stsKey, sts)).To(Succeed())
				g.Expect(sts.Spec.PersistentVolumeClaimRetentionPolicy).NotTo(BeNil())
				g.Expect(sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenScaled).To(Equal(appsv1.DeletePersistentVolumeClaimRetentionPolicyType))
			}, timeout, interval).Should(Succeed())

			By("Changing the WorkerPool to also delete PVCs on deletion")
			poolKey := types.NamespacedName{Name: "retention-pool", Namespace: ns.Name}
			Eventually(func(g Gomega) {
				latest := &kelos.WorkerPool{}
				g.Expect(k8sClient.Get(ctx, poolKey, latest)).To(Succeed())
				latest.Spec.PersistentVolumeClaimRetentionPolicy = &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
					WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
					WhenScaled:  appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
				}
				g.Expect(k8sClient.Update(ctx, latest)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				sts := &appsv1.StatefulSet{}
				g.Expect(k8sClient.Get(ctx, stsKey, sts)).To(Succeed())
				g.Expect(sts.Spec.PersistentVolumeClaimRetentionPolicy).NotTo(BeNil())
				g.Expect(sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenDeleted).To(Equal(appsv1.DeletePersistentVolumeClaimRetentionPolicyType))
				g.Expect(sts.Spec.PersistentVolumeClaimRetentionPolicy.WhenScaled).To(Equal(appsv1.DeletePersistentVolumeClaimRetentionPolicyType))
			}, timeout, interval).Should(Succeed())
		})

		It("Should reject an unknown policy value", func() {
			pool := newPool("invalid-retention-pool", "default", &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
				WhenScaled: "Archive",
			})
			err := k8sClient.Create(ctx, pool)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("whenScaled must be Retain or Delete"))
		})
	})
})
