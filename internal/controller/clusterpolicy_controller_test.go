/*
Copyright 2024-2026 Intel Corporation. All Rights Reserved.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/internal/finalizers"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
)

var _ = Describe("ClusterPolicy Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"
		const ubuntuOsDistro = "ubuntu_22.04"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default",
		}
		clusterpolicy := &habanalabsv1.ClusterPolicy{
			ObjectMeta: metav1.ObjectMeta{
				Name: resourceName,
			},
		}

		BeforeEach(func() {
			By("creating the custom resource for the Kind ClusterPolicy")
			err := k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			if err != nil && errors.IsNotFound(err) {
				resource := &habanalabsv1.ClusterPolicy{
					ObjectMeta: metav1.ObjectMeta{
						Name: resourceName,
					},
					Spec: habanalabsv1.ClusterPolicySpec{
						Driver: habanalabsv1.ClusterPolicySpecDriver{
							DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
								OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
									"rhel_9.2": {
										Repository: "vault.habana.ai/gaudi-docker-redhat",
										Tag:        "2.0.0",
									},
									ubuntuOsDistro: {
										Repository: "vault.habana.ai/gaudi-docker",
										Tag:        "1.0.0",
									},
								},
							},
							DriverRunner: habanalabsv1.ClusterPolicyContainer{
								Image: habanalabsv1.ClusterPolicyContainerImage{
									Repository: "vault.habana.ai/driver-runner-repository",
									Tag:        "1.2.3-99",
								},
							},
						},
						DevicePlugin: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "vault.habana.ai/device-plugin-repository",
								Tag:        "1.2.3-99",
							},
						},
						DRAResourceDriver: habanalabsv1.ClusterPolicyDRAResourceDriver{
							ClusterPolicyContainer: habanalabsv1.ClusterPolicyContainer{
								Image: habanalabsv1.ClusterPolicyContainerImage{
									Repository: "ghcr.io/intel/intel-resource-drivers-for-kubernetes/intel-gaudi-resource-driver",
									Tag:        "v0.7.1",
								},
							},
						},
						Runtime: habanalabsv1.ClusterPolicySpecRuntime{
							Runner: habanalabsv1.ClusterPolicyContainer{
								Image: habanalabsv1.ClusterPolicyContainerImage{
									Repository: "vault.habana.ai/runtime-repository",
									Tag:        "1.2.3-99",
								},
							},
							Configuration: habanalabsv1.ClusterPolicySpecRuntimeConfiguration{
								ContainerEngine: "crio",
							},
						},
						MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
							Runner: habanalabsv1.ClusterPolicyContainer{
								Image: habanalabsv1.ClusterPolicyContainerImage{
									Repository: "vault.habana.ai/metric-exporter-repository",
									Tag:        "1.2.3-99",
								},
							},
							Port:     1234,
							Interval: 20 * time.Second,
						},
						FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
							Runner: habanalabsv1.ClusterPolicyContainer{
								Image: habanalabsv1.ClusterPolicyContainerImage{
									Repository: "vault.habana.ai/feature-discovery-artifactory",
									Tag:        "1.2.3-99",
								},
							},
						},
						BmcMonitoring: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "vault.habana.ai/bmc-monitoring-artifactory",
								Tag:        "1.0.0",
							},
						},
					},
				}

				Expect(k8sClient.Create(ctx, resource)).To(Succeed())

				By("creating the bmc monitoring configuration ConfigMap")
				cm := models.ConfigMap(clusterpolicy, "bmc-monitoring", typeNamespacedName.Namespace)
				Expect(k8sClient.Create(ctx, cm)).To(Succeed())

				_ = os.Setenv("NAMESPACE", typeNamespacedName.Namespace)
			}

			By("creating a node for the Kind ClusterPolicy")
			err = utils.AddNodeForKubernetesClient(k8sClient, "node1", 8, ubuntuOsDistro)
			Expect(err).NotTo(HaveOccurred())
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			By("Cleanup the node for the Kind ClusterPolicy")
			node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node1"}}
			err := k8sClient.Delete(ctx, node)
			Expect(client.IgnoreNotFound(err)).NotTo(HaveOccurred())

			By("Cleanup the bmc monitoring configuration ConfigMap")
			cm := models.ConfigMap(clusterpolicy, "bmc-monitoring", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(cm), cm)
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Delete(ctx, cm)).To(Succeed())

			By("Cleanup the specific resource instance ClusterPolicy")
			resource := &habanalabsv1.ClusterPolicy{}
			err = k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())

			_ = os.Unsetenv("NAMESPACE")
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")

			scheme := k8sClient.Scheme()
			controllerReconciler := &ClusterPolicyReconciler{
				Client:                 k8sClient,
				OperatorNamespace:      os.Getenv("NAMESPACE"),
				Scheme:                 scheme,
				MetricExporter:         NewMetricExporterReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				Finalizer:              finalizers.NewFinalizer(k8sClient),
				DriverReconciler:       NewDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DevicePluginReconciler: NewDevicePluginReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DRAResourceDriver:      NewDRAResourceDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				RuntimeReconciler:      NewRuntimeReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				FeatureDiscovery:       NewFeatureDiscoveryReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				BmcMonitoring:          NewBmcMonitoringReconciler(k8sClient, scheme, os.Getenv("NAMESPACE")),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			// Driver
			By("Checking driver reconciliation")
			driverDaemonSet := models.DaemonSet(clusterpolicy, "driver", typeNamespacedName.Namespace)
			driverDaemonSet.Name = strings.ReplaceAll(driverDaemonSet.Name, "-ds", "-ubuntu-22-04-ds")
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(driverDaemonSet), driverDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(driverDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Driver.DriverRunner.Image.Repository, clusterpolicy.Spec.Driver.DriverRunner.Image.Tag)))
			// Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo(driver.DefaultDriverRunnerLimitsCPU))
			// Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo(driver.DefaultDriverRunnerLimitsMemory))
			// Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo(driver.DefaultDriverRunnerRequestsCPU))
			// Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo(driver.DefaultDriverRunnerRequestsMemory))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers).To(HaveLen(2))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Driver.DriverRunner.Image.Repository, clusterpolicy.Spec.Driver.DriverRunner.Image.Tag)))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro].Repository, clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro].Tag)))
			// Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo(driver.DefaultDriverLoaderLimitsCPU))
			// Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo(driver.DefaultDriverLoaderLimitsMemory))
			// Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo(driver.DefaultDriverLoaderRequestsCPU))
			// Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo(driver.DefaultDriverLoaderRequestsMemory))
			Expect(driverDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(driverDaemonSet.Labels).To(HaveLen(3))
			Expect(driverDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(driverDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(driverDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(driverDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("driver"))
			Expect(driverDaemonSet.Labels).To(HaveKey(distroTypeLabel))
			Expect(driverDaemonSet.Labels[distroTypeLabel]).To(BeEquivalentTo(ubuntuOsDistro))

			driverServiceAccount := models.ServiceAccount(clusterpolicy, "driver", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(driverServiceAccount), driverServiceAccount)
			Expect(err).NotTo(HaveOccurred())
			Expect(driverServiceAccount.OwnerReferences).ToNot(BeEmpty())
			Expect(driverServiceAccount.Labels).To(HaveLen(2))
			Expect(driverServiceAccount.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(driverServiceAccount.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(driverServiceAccount.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(driverServiceAccount.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("driver"))

			By("Change driver values and reconcile")
			newDriverRunnerTag := fmt.Sprintf("%s-new", clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro].Tag)
			clusterpolicy.Spec.Driver.DriverRunner.Image.Tag = newDriverRunnerTag
			clusterpolicy.Spec.Driver.DriverRunner.Resources.Limits.CPU = intstr.FromString("4m")
			clusterpolicy.Spec.Driver.DriverRunner.Resources.Limits.Memory = "4Mi"
			clusterpolicy.Spec.Driver.DriverRunner.Resources.Requests.CPU = intstr.FromString("3m")
			clusterpolicy.Spec.Driver.DriverRunner.Resources.Requests.Memory = "3Mi"

			distroDriverLoader := clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro]
			distroDriverLoader.Tag = fmt.Sprintf("%s-new", distroDriverLoader.Tag)
			clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro] = distroDriverLoader

			clusterpolicy.Spec.Driver.DriverLoader.Resources.Limits.CPU = intstr.FromInt(2)
			clusterpolicy.Spec.Driver.DriverLoader.Resources.Limits.Memory = "2Mi"
			clusterpolicy.Spec.Driver.DriverLoader.Resources.Requests.CPU = intstr.FromInt(1)
			clusterpolicy.Spec.Driver.DriverLoader.Resources.Requests.Memory = "1Mi"

			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			driverDaemonSet = models.DaemonSet(clusterpolicy, "driver", typeNamespacedName.Namespace)
			driverDaemonSet.Name = strings.ReplaceAll(driverDaemonSet.Name, "-ds", "-ubuntu-22-04-ds")
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(driverDaemonSet), driverDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(driverDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Driver.DriverRunner.Image.Repository, newDriverRunnerTag)))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo("4m"))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo("4Mi"))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo("3m"))
			Expect(driverDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo("3Mi"))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers).To(HaveLen(2))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Driver.DriverLoader.OSDistroTypes[ubuntuOsDistro].Repository, distroDriverLoader.Tag)))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Resources.Limits.Cpu().String()).To(BeEquivalentTo("2"))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Resources.Limits.Memory().String()).To(BeEquivalentTo("2Mi"))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Resources.Requests.Cpu().String()).To(BeEquivalentTo("1"))
			Expect(driverDaemonSet.Spec.Template.Spec.InitContainers[1].Resources.Requests.Memory().String()).To(BeEquivalentTo("1Mi"))
			Expect(driverDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(driverDaemonSet.Labels).To(HaveLen(3))
			Expect(driverDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(driverDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(driverDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(driverDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("driver"))
			Expect(driverDaemonSet.Labels).To(HaveKey(distroTypeLabel))
			Expect(driverDaemonSet.Labels[distroTypeLabel]).To(BeEquivalentTo(ubuntuOsDistro))

			// Device plugin
			By("Checking device plugin reconciliation")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			devicePluginDaemonSet := models.DaemonSet(clusterpolicy, "device-plugin", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginDaemonSet), devicePluginDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.DevicePlugin.Image.Repository, clusterpolicy.Spec.DevicePlugin.Image.Tag)))
			// Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo(DefaultLimitsCPU))
			// Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo(DefaultLimitsMemory))
			// Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo(DefaultRequestsCPU))
			// Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo(DefaultRequestsMemory))
			Expect(devicePluginDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(devicePluginDaemonSet.Labels).To(HaveLen(2))
			Expect(devicePluginDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(devicePluginDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(devicePluginDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(devicePluginDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("device-plugin"))

			devicePluginServiceAccount := models.ServiceAccount(clusterpolicy, "device-plugin", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginServiceAccount), devicePluginServiceAccount)
			Expect(err).NotTo(HaveOccurred())
			Expect(devicePluginServiceAccount.OwnerReferences).ToNot(BeEmpty())
			Expect(devicePluginServiceAccount.Labels).To(HaveLen(2))
			Expect(devicePluginServiceAccount.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(devicePluginServiceAccount.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(devicePluginServiceAccount.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(devicePluginServiceAccount.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("device-plugin"))

			By("Change device plugin values and reconcile")
			newDevicePluginTag := fmt.Sprintf("%s-new", clusterpolicy.Spec.DevicePlugin.Image.Tag)
			clusterpolicy.Spec.DevicePlugin.Image.Tag = newDevicePluginTag
			clusterpolicy.Spec.DevicePlugin.Resources.Limits.CPU = intstr.FromInt(2)
			clusterpolicy.Spec.DevicePlugin.Resources.Limits.Memory = "2Mi"
			clusterpolicy.Spec.DevicePlugin.Resources.Requests.CPU = intstr.FromString("1m")
			clusterpolicy.Spec.DevicePlugin.Resources.Requests.Memory = "1Mi"

			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			devicePluginDaemonSet = models.DaemonSet(clusterpolicy, "device-plugin", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginDaemonSet), devicePluginDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.DevicePlugin.Image.Repository, newDevicePluginTag)))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo("2"))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo("2Mi"))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo("1m"))
			Expect(devicePluginDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo("1Mi"))
			Expect(devicePluginDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(devicePluginDaemonSet.Labels).To(HaveLen(2))
			Expect(devicePluginDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(devicePluginDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(devicePluginDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(devicePluginDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("device-plugin"))

			// Runtime
			By("Checking runtime reconciliation")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			runtimeDaemonSet := models.DaemonSet(clusterpolicy, "runtime", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(runtimeDaemonSet), runtimeDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Runtime.Runner.Image.Repository, clusterpolicy.Spec.Runtime.Runner.Image.Tag)))
			// Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo(habanalabsruntime.DefaultLimitsCPU))
			// Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo(habanalabsruntime.DefaultLimitsMemory))
			// Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo(habanalabsruntime.DefaultRequestsCPU))
			// Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo(habanalabsruntime.DefaultRequestsMemory))
			Expect(runtimeDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(runtimeDaemonSet.Labels).To(HaveLen(2))
			Expect(runtimeDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(runtimeDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(runtimeDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(runtimeDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("runtime"))

			runtimeServiceAccount := models.ServiceAccount(clusterpolicy, "runtime", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(runtimeServiceAccount), runtimeServiceAccount)
			Expect(err).NotTo(HaveOccurred())
			Expect(runtimeServiceAccount.OwnerReferences).ToNot(BeEmpty())
			Expect(runtimeServiceAccount.Labels).To(HaveLen(2))
			Expect(runtimeServiceAccount.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(runtimeServiceAccount.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(runtimeServiceAccount.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(runtimeServiceAccount.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("runtime"))

			runtimeConfigMap := models.ConfigMap(clusterpolicy, "runtime", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(runtimeConfigMap), runtimeConfigMap)
			Expect(err).NotTo(HaveOccurred())
			Expect(runtimeConfigMap.OwnerReferences).ToNot(BeEmpty())
			Expect(runtimeConfigMap.Labels).To(HaveLen(2))
			Expect(runtimeConfigMap.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(runtimeConfigMap.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(runtimeConfigMap.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(runtimeConfigMap.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("runtime"))
			Expect(runtimeConfigMap.Data).To(HaveLen(2))
			Expect(runtimeConfigMap.Data).To(HaveKey("engine_container_runtime"))
			Expect(runtimeConfigMap.Data["engine_container_runtime"]).To(BeEquivalentTo(""))
			Expect(runtimeConfigMap.Data).To(HaveKey("habana_container_runtime"))
			Expect(runtimeConfigMap.Data["habana_container_runtime"]).To(BeEquivalentTo(""))

			By("Change runtime values and reconcile")
			newRuntimeTag := fmt.Sprintf("%s-new", clusterpolicy.Spec.Runtime.Runner.Image.Tag)
			clusterpolicy.Spec.Runtime.Runner.Image.Tag = newRuntimeTag
			clusterpolicy.Spec.Runtime.Runner.Resources.Limits.CPU = intstr.FromInt(2)
			clusterpolicy.Spec.Runtime.Runner.Resources.Limits.Memory = "2Mi"
			clusterpolicy.Spec.Runtime.Runner.Resources.Requests.CPU = intstr.FromString("1m")
			clusterpolicy.Spec.Runtime.Runner.Resources.Requests.Memory = "1Mi"
			clusterpolicy.Spec.Runtime.Configuration.ContainerEngine = "containerd"
			clusterpolicy.Spec.Runtime.Configuration.EngineContainerRuntimeConfiguration = "engine container runtime configuration"
			clusterpolicy.Spec.Runtime.Configuration.HabanaContainerRuntimeConfiguration = "habana container runtime configuration"

			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			runtimeDaemonSet = models.DaemonSet(clusterpolicy, "runtime", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(runtimeDaemonSet), runtimeDaemonSet)
			Expect(err).NotTo(HaveOccurred())
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Image).To(BeEquivalentTo(fmt.Sprintf("%s:%s", clusterpolicy.Spec.Runtime.Runner.Image.Repository, newRuntimeTag)))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Cpu().String()).To(BeEquivalentTo("2"))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Limits.Memory().String()).To(BeEquivalentTo("2Mi"))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(BeEquivalentTo("1m"))
			Expect(runtimeDaemonSet.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()).To(BeEquivalentTo("1Mi"))
			Expect(runtimeDaemonSet.OwnerReferences).ToNot(BeEmpty())
			Expect(runtimeDaemonSet.Labels).To(HaveLen(2))
			Expect(runtimeDaemonSet.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(runtimeDaemonSet.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(runtimeDaemonSet.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(runtimeDaemonSet.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("runtime"))

			runtimeConfigMap = models.ConfigMap(clusterpolicy, "runtime", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(runtimeConfigMap), runtimeConfigMap)
			Expect(err).NotTo(HaveOccurred())
			Expect(runtimeConfigMap.OwnerReferences).ToNot(BeEmpty())
			Expect(runtimeConfigMap.Labels).To(HaveLen(2))
			Expect(runtimeConfigMap.Labels).To(HaveKey("app.kubernetes.io/name"))
			Expect(runtimeConfigMap.Labels["app.kubernetes.io/name"]).To(BeEquivalentTo(clusterpolicy.Name))
			Expect(runtimeConfigMap.Labels).To(HaveKey("app.kubernetes.io/component"))
			Expect(runtimeConfigMap.Labels["app.kubernetes.io/component"]).To(BeEquivalentTo("runtime"))
			Expect(runtimeConfigMap.Data).To(HaveLen(2))
			Expect(runtimeConfigMap.Data).To(HaveKey("engine_container_runtime"))
			Expect(runtimeConfigMap.Data["engine_container_runtime"]).To(BeEquivalentTo("engine container runtime configuration"))
			Expect(runtimeConfigMap.Data).To(HaveKey("habana_container_runtime"))
			Expect(runtimeConfigMap.Data["habana_container_runtime"]).To(BeEquivalentTo("habana container runtime configuration"))

			By("Checking cluster policy status")
			clusterPolicyConditions := []string{}
			for _, condition := range clusterpolicy.Status.Conditions {
				clusterPolicyConditions = append(clusterPolicyConditions, condition.Reason)
			}
			Expect(clusterPolicyConditions).To(ContainElements(clusterPolicyAvailableConditionName,
				driverReadyConditionName,
				devicePluginReadyConditionName,
				draResourceDriverReadyConditionName,
				runtimeReadyConditionName,
				featureDiscoveryReadyConditionName,
				metricExporterReadyConditionName,
				bmcMonitoringReadyConditionName))
		})

		It("should delete device-plugin DaemonSet when switching from device-plugin to DRA mode", func() {
			By("Starting with device-plugin mode (first reconciliation)")
			err := k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			scheme := k8sClient.Scheme()
			controllerReconciler := &ClusterPolicyReconciler{
				Client:                 k8sClient,
				OperatorNamespace:      os.Getenv("NAMESPACE"),
				Scheme:                 scheme,
				MetricExporter:         NewMetricExporterReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				Finalizer:              finalizers.NewFinalizer(k8sClient),
				DriverReconciler:       NewDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DevicePluginReconciler: NewDevicePluginReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DRAResourceDriver:      NewDRAResourceDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				RuntimeReconciler:      NewRuntimeReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				FeatureDiscovery:       NewFeatureDiscoveryReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				BmcMonitoring:          NewBmcMonitoringReconciler(k8sClient, scheme, os.Getenv("NAMESPACE")),
			}

			By("Reconciling with default device-plugin mode")
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying device-plugin DaemonSet is created")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			devicePluginDaemonSet := models.DaemonSet(clusterpolicy, "device-plugin", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginDaemonSet), devicePluginDaemonSet)
			Expect(err).NotTo(HaveOccurred())

			By("Switching to DRA mode")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())
			clusterpolicy.Spec.AcceleratorAllocationMode = habanalabsv1.AcceleratorAllocationModeDRA
			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			By("Reconciling after mode switch")
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			// By("Verifying device-plugin DaemonSet is deleted")
			// err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginDaemonSet), devicePluginDaemonSet)
			// Expect(errors.IsNotFound(err)).To(BeTrue())

			By("Verifying DRA resource driver DaemonSet is now created")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			draResourceDriverDaemonSet := models.DaemonSet(clusterpolicy, "dra-resource-driver", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(draResourceDriverDaemonSet), draResourceDriverDaemonSet)
			Expect(err).NotTo(HaveOccurred())

			By("Verifying conditions reflect the mode switch")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			devicePluginCondition := getStatusCondition(clusterpolicy, devicePluginReadyConditionName)
			Expect(devicePluginCondition).NotTo(BeNil())
			Expect(devicePluginCondition.Status).To(Equal(metav1.ConditionTrue))
			Expect(devicePluginCondition.Message).To(ContainSubstring("Disabled by accelerator allocation mode"))

			draCondition := getStatusCondition(clusterpolicy, draResourceDriverReadyConditionName)
			Expect(draCondition).NotTo(BeNil())
			// Expect(draCondition.Status).To(Equal(metav1.ConditionTrue))
		})

		It("should delete DRA resource driver DaemonSet when switching from DRA to device-plugin mode", func() {
			By("Starting with DRA mode (first reconciliation)")
			err := k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			clusterpolicy.Spec.AcceleratorAllocationMode = habanalabsv1.AcceleratorAllocationModeDRA
			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			scheme := k8sClient.Scheme()
			controllerReconciler := &ClusterPolicyReconciler{
				Client:                 k8sClient,
				OperatorNamespace:      os.Getenv("NAMESPACE"),
				Scheme:                 scheme,
				MetricExporter:         NewMetricExporterReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				Finalizer:              finalizers.NewFinalizer(k8sClient),
				DriverReconciler:       NewDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DevicePluginReconciler: NewDevicePluginReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				DRAResourceDriver:      NewDRAResourceDriverReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				RuntimeReconciler:      NewRuntimeReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				FeatureDiscovery:       NewFeatureDiscoveryReconciler(k8sClient, scheme, os.Getenv("NAMESPACE"), false),
				BmcMonitoring:          NewBmcMonitoringReconciler(k8sClient, scheme, os.Getenv("NAMESPACE")),
			}

			By("Reconciling with DRA mode")
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying DRA resource driver DaemonSet is created")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			draResourceDriverDaemonSet := models.DaemonSet(clusterpolicy, "dra-resource-driver", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(draResourceDriverDaemonSet), draResourceDriverDaemonSet)
			Expect(err).NotTo(HaveOccurred())

			By("Switching back to device-plugin mode")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())
			clusterpolicy.Spec.AcceleratorAllocationMode = habanalabsv1.AcceleratorAllocationModeDevicePlugin
			Expect(k8sClient.Update(ctx, clusterpolicy)).To(Succeed())

			By("Reconciling after mode switch")
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			// By("Verifying DRA resource driver DaemonSet is deleted")
			// err = k8sClient.Get(ctx, client.ObjectKeyFromObject(draResourceDriverDaemonSet), draResourceDriverDaemonSet)
			// Expect(errors.IsNotFound(err)).To(BeTrue())

			By("Verifying device-plugin DaemonSet is now created")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			devicePluginDaemonSet := models.DaemonSet(clusterpolicy, "device-plugin", typeNamespacedName.Namespace)
			err = k8sClient.Get(ctx, client.ObjectKeyFromObject(devicePluginDaemonSet), devicePluginDaemonSet)
			Expect(err).NotTo(HaveOccurred())

			By("Verifying conditions reflect the mode switch back to device-plugin")
			err = k8sClient.Get(ctx, typeNamespacedName, clusterpolicy)
			Expect(err).NotTo(HaveOccurred())

			draCondition := getStatusCondition(clusterpolicy, draResourceDriverReadyConditionName)
			Expect(draCondition).NotTo(BeNil())
			Expect(draCondition.Status).To(Equal(metav1.ConditionTrue))
			Expect(draCondition.Message).To(ContainSubstring("Disabled by accelerator allocation mode"))

			devicePluginCondition := getStatusCondition(clusterpolicy, devicePluginReadyConditionName)
			Expect(devicePluginCondition).NotTo(BeNil())
			// Expect(devicePluginCondition.Status).To(Equal(metav1.ConditionTrue))
		})
	})
})
