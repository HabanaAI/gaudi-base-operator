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
	devicePluginReadyConditionName = "DevicePluginReady"
	useCDIByDefault                = true
)

type DevicePluginReconciler struct {
	daemonset        *reconcilers.Reconciler
	serviceAccount   *reconcilers.Reconciler
	sccRoleBinding   *reconcilers.Reconciler
	defaultResources resources
	namespace        string
	component        string
	isOpenshift      bool
	client           client.Client
}

func NewDevicePluginReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *DevicePluginReconciler {
	component := "device-plugin"
	dsr := reconcilers.NewReconciler(client, scheme, component)
	serviceAccountReconciler := reconcilers.NewReconciler(client, scheme, component)
	sccRoleBindingReconciler := reconcilers.NewReconciler(client, scheme, component)

	return &DevicePluginReconciler{
		daemonset:      dsr,
		serviceAccount: serviceAccountReconciler,
		sccRoleBinding: sccRoleBindingReconciler,
		isOpenshift:    isOpenshift,
		defaultResources: resources{
			limitCpu:      intstr.FromString("20m"),
			limitMemory:   "64Mi",
			requestCpu:    intstr.FromString("10m"),
			requestMemory: "32Mi",
		},
		component: component,
		client:    client,
		namespace: namespace,
	}
}

func (r *DevicePluginReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	logger.Info("Reconciling")

	if err := validateImageInput(cp.Spec.DevicePlugin.Image); err != nil {
		return fmt.Errorf("validating input: %w", err)
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err := r.serviceAccount.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
	if err != nil {
		return fmt.Errorf("reconciling service account: %w", err)
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Reconcile(ctx, cp, sccRoleBinding, &rbacv1.RoleBinding{})
		if err != nil {
			return fmt.Errorf("reconciling scc role binding: %w", err)
		}
	}

	desriedDs := r.generateDaemonSet(cp, useCDIByDefault)
	err = r.daemonset.Reconcile(ctx, cp, desriedDs, &v1.DaemonSet{})
	if err != nil {
		return fmt.Errorf("reconciling daemonset: %w", err)
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, desriedDs)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    devicePluginReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  devicePluginReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed reconcile")
	return nil
}

func (r *DevicePluginReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	logger.Info("Deleting managed resources")

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err := r.daemonset.Delete(ctx, ds)
	if err != nil {
		return err
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err = r.serviceAccount.Delete(ctx, serviceAccount)
	if err != nil {
		return err
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Delete(ctx, sccRoleBinding)
		if err != nil {
			return err
		}
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}

	status := condStatus(daemonSetStatus == reconcilers.ComponentReady)
	message := daemonSetStatus
	if cp.Spec.AcceleratorAllocationMode == habanalabsv1.AcceleratorAllocationModeDRA {
		status = metav1.ConditionTrue
		message = "Disabled by accelerator allocation mode: device-plugin was deleted"
	}

	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    devicePluginReadyConditionName,
		Status:  status,
		Reason:  devicePluginReadyConditionName,
		Message: message,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (r *DevicePluginReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy, useCDI bool) *v1.DaemonSet {
	daemonSet := models.DaemonSet(cp, r.component, r.namespace, models.WithDeviceExistsNodeAffinity(), models.WithDriverLoadedNodeAffinity())
	resources := getResources(cp.Spec.DevicePlugin.Resources, r.defaultResources)

	podSpecTemplate := daemonSet.Spec.Template

	podSpecTemplate.Spec.ServiceAccountName = models.ServiceAccount(cp, r.component, r.namespace).Name

	podSpecTemplate.Spec.Volumes = []corev1.Volume{
		{
			Name: "var-lib-kubelet-device-plugins",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/lib/kubelet/device-plugins",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "var-run-cdi",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/run/cdi",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "etc-habanalabs",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/habanalabs",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
	}
	podSpecTemplate.Spec.Containers = []corev1.Container{
		{
			Name:  fmt.Sprintf("%s-%s", cp.Name, r.component),
			Image: fmt.Sprintf("%s:%s", cp.Spec.DevicePlugin.Image.Repository, cp.Spec.DevicePlugin.Image.Tag),
			Command: []string{
				"habanalabs-device-plugin",
			},
			Args: []string{
				fmt.Sprintf("--cdi=%t", useCDI),
				fmt.Sprintf("--habana-hook-path=%s/habana-container-hook", r.getBinariesPath()),
			},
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
				Privileged:             ptr.To(true),
				ReadOnlyRootFilesystem: ptr.To(true),
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "var-lib-kubelet-device-plugins",
					MountPath: "/var/lib/kubelet/device-plugins",
					ReadOnly:  false,
				},
				{
					Name:      "var-run-cdi",
					MountPath: "/var/run/cdi",
					ReadOnly:  false,
				},
				{
					Name:      "etc-habanalabs",
					MountPath: "/etc/habanalabs",
					ReadOnly:  true,
				},
			},
		},
	}

	daemonSet.Spec.Template = podSpecTemplate
	return daemonSet
}

func (r *DevicePluginReconciler) getBinariesPath() string {
	if r.isOpenshift {
		return "/usr/local/habana/bin"
	}
	return "/usr/bin"
}
