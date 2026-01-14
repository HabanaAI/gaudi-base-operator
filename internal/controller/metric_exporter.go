/*
Copyright 2024 Intel Corporation. All Rights Reserved.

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

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/reconcilers"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	metricExporterReadyConditionName = "MetricExporterReady"
	metricComponent                  = "metric-exporter"
)

type MetricExporterReconciler struct {
	daemonSet        *reconcilers.Reconciler
	serviceAccount   *reconcilers.Reconciler
	sccRoleBinding   *reconcilers.Reconciler
	service          *reconcilers.Reconciler
	client           client.Client
	isOpenshift      bool
	namespace        string
	component        string
	defaultResources resources
}

func NewMetricExporterReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *MetricExporterReconciler {
	// TODO: do i need default for the port ?

	daemonSetReconciler := reconcilers.NewReconciler(client, scheme, metricComponent)
	serviceAccountReconciler := reconcilers.NewReconciler(client, scheme, metricComponent)
	serviceReconciler := reconcilers.NewReconciler(client, scheme, metricComponent)
	sccRoleBindingReconciler := reconcilers.NewReconciler(client, scheme, metricComponent)

	return &MetricExporterReconciler{
		daemonSet:      daemonSetReconciler,
		serviceAccount: serviceAccountReconciler,
		// serviceMonitor: serviceMonitorReconciler,
		service:        serviceReconciler,
		client:         client,
		sccRoleBinding: sccRoleBindingReconciler,
		isOpenshift:    isOpenshift,
		namespace:      namespace,
		component:      metricComponent,
		defaultResources: resources{
			limitCpu:      intstr.FromString("150m"),
			limitMemory:   "120Mi",
			requestCpu:    intstr.FromString("100m"),
			requestMemory: "100Mi",
		},
	}
}

func (r *MetricExporterReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	if err := validateImageInput(cp.Spec.MetricExporter.Runner.Image); err != nil {
		return fmt.Errorf("validating input: %w", err)
	}

	resources := LoadResources(r.component, r.isOpenshift)

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err := r.serviceAccount.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
	if err != nil {
		return fmt.Errorf("reconcililing service account: %w", err)
	}

	service := r.generateService(cp)
	err = r.service.Reconcile(ctx, cp, service, &corev1.Service{})
	if err != nil {
		return fmt.Errorf("reconciling service: %w", err)
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Reconcile(ctx, cp, sccRoleBinding, &rbacv1.RoleBinding{})
		if err != nil {
			return err
		}
		reconciler := reconcilers.NewReconciler(r.client, r.client.Scheme(), r.component)
		err = reconciler.Reconcile(ctx, cp, &resources.Role, &rbacv1.Role{})
		if err != nil {
			return fmt.Errorf("reconciling role: %w", err)
		}

		err = reconciler.Reconcile(ctx, cp, &resources.RoleBinding, &rbacv1.RoleBinding{})
		if err != nil {
			return fmt.Errorf("reconciling role binding: %w", err)
		}
	}

	ds := r.generateDaemonSet(cp)
	err = r.daemonSet.Reconcile(ctx, cp, ds, &v1.DaemonSet{})
	if err != nil {
		return fmt.Errorf("reconcililing daemonset: %w", err)
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    metricExporterReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  metricExporterReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed reconcile")

	return nil
}

func (m *MetricExporterReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy) *v1.DaemonSet {
	resources := getResources(cp.Spec.MetricExporter.Runner.Resources, m.defaultResources)

	daemonSet := models.DaemonSet(cp, m.component, m.namespace, models.WithDeviceExistsNodeAffinity(), models.WithDriverLoadedNodeAffinity())

	podTemplateSpec := daemonSet.Spec.Template

	podTemplateSpec.Spec.ServiceAccountName = models.ServiceAccount(cp, m.component, m.namespace).Name
	podTemplateSpec.Spec.Volumes = []corev1.Volume{
		{
			Name: "pod-resources",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/lib/kubelet/pod-resources",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
	}

	podTemplateSpec.Spec.Containers = []corev1.Container{
		{
			Name:  m.component,
			Image: fmt.Sprintf("%s:%s", cp.Spec.MetricExporter.Runner.Image.Repository, cp.Spec.MetricExporter.Runner.Image.Tag),
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(resources.limitCpu.String()),
					corev1.ResourceMemory: resource.MustParse(resources.limitMemory),
				},
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(resources.requestCpu.String()),
					corev1.ResourceMemory: resource.MustParse(resources.requestMemory),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Privileged: ptr.To(true),
			},

			// Ports
			Ports: []corev1.ContainerPort{
				{
					Name:          "habana-metrics",
					ContainerPort: int32(cp.Spec.MetricExporter.Port),
					Protocol:      "TCP",
				},
			},
			// Env
			Env: []corev1.EnvVar{
				{
					Name:  "LD_LIBRARY_PATH",
					Value: "/usr/lib/habanalabs",
				},
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "pod-resources",
					MountPath: "/var/lib/kubelet/pod-resources",
					ReadOnly:  false,
				},
			},
		},
	}

	daemonSet.Spec.Template = podTemplateSpec

	return daemonSet
}

func (m *MetricExporterReconciler) generateService(cp *habanalabsv1.ClusterPolicy) *corev1.Service {
	service := models.Service(cp, m.component, m.namespace)
	service.Spec.Ports = []corev1.ServicePort{
		{
			Name: "habana-metrics",
			Port: int32(cp.Spec.MetricExporter.Port),
		},
	}

	return service
}

func (r *MetricExporterReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	resources := LoadResources(r.component, r.isOpenshift)

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err := r.daemonSet.Delete(ctx, ds)
	if err != nil {
		return err
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Delete(ctx, sccRoleBinding)
		if err != nil {
			return err
		}
		reconciler := reconcilers.NewReconciler(r.client, r.client.Scheme(), r.component)
		err = reconciler.Delete(ctx, &resources.Role)
		if err != nil {
			return fmt.Errorf("deleting role: %w", err)
		}

		err = reconciler.Delete(ctx, &resources.RoleBinding)
		if err != nil {
			return fmt.Errorf("deleting role binding: %w", err)
		}
	}

	service := models.Service(cp, r.component, r.namespace)
	err = r.service.Delete(ctx, service)
	if err != nil {
		return err
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err = r.serviceAccount.Delete(ctx, serviceAccount)
	if err != nil {
		return err
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    metricExporterReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  metricExporterReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")

	return nil
}
