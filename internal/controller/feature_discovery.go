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
	featureDiscoveryReadyConditionName = "FeatureDiscoveryReady"
	featureDiscoveryRequiredScc        = "privileged"
)

type FeatureDiscoveryReconciler struct {
	component          string
	namespace          string
	client             client.Client
	daemonset          *reconcilers.Reconciler
	serviceAccount     *reconcilers.Reconciler
	clusterRole        *reconcilers.Reconciler
	clusterRoleBinding *reconcilers.Reconciler
	sccRoleBinding     *reconcilers.Reconciler
	defaultResources   resources
	isOpenshift        bool
}

func NewFeatureDiscoveryReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *FeatureDiscoveryReconciler {
	component := "feature-discovery"

	return &FeatureDiscoveryReconciler{
		component:          component,
		namespace:          namespace,
		client:             client,
		daemonset:          reconcilers.NewReconciler(client, scheme, component),
		serviceAccount:     reconcilers.NewReconciler(client, scheme, component),
		clusterRole:        reconcilers.NewReconciler(client, scheme, component),
		clusterRoleBinding: reconcilers.NewReconciler(client, scheme, component),
		sccRoleBinding:     reconcilers.NewReconciler(client, scheme, component),
		isOpenshift:        isOpenshift,
		defaultResources: resources{
			limitCpu:      intstr.FromString("20m"),
			limitMemory:   "64Mi",
			requestCpu:    intstr.FromString("10m"),
			requestMemory: "32Mi",
		},
	}
}

func (r *FeatureDiscoveryReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	if err := validateImageInput(cp.Spec.FeatureDiscovery.Runner.Image); err != nil {
		return fmt.Errorf("validating input: %w", err)
	}

	if !cp.Spec.FeatureDiscovery.NFDEnabled {
		serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
		err := r.serviceAccount.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
		if err != nil {
			return fmt.Errorf("reconciling service account: %w", err)
		}
		logger.Info("Created service account")

		if r.isOpenshift {
			sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
			err = r.sccRoleBinding.Reconcile(ctx, cp, sccRoleBinding, &rbacv1.RoleBinding{})
			if err != nil {
				return fmt.Errorf("reconciling scc role binding: %w", err)
			}
		}

		clusterRole := r.generateClusterRole(cp)
		err = r.clusterRole.Reconcile(ctx, cp, clusterRole, &rbacv1.ClusterRole{})
		if err != nil {
			return fmt.Errorf("reconciling cluster role: %w", err)
		}
		logger.Info("Created cluster role")

		clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, r.namespace)
		err = r.clusterRole.Reconcile(ctx, cp, clusterRoleBinding, &rbacv1.ClusterRoleBinding{})
		if err != nil {
			return fmt.Errorf("reconciling cluster role binding: %w", err)
		}
		logger.Info("Created cluster role binding")
	}

	desriedDS := r.generateDaemonSet(cp)
	err := r.daemonset.Reconcile(ctx, cp, desriedDS, &v1.DaemonSet{})
	if err != nil {
		return fmt.Errorf("reconciling daemon set: %w", err)
	}
	logger.Info("Created daemon set")

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, desriedDS)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    featureDiscoveryReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  featureDiscoveryReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Compeleted reconcile")

	return nil
}

func (r *FeatureDiscoveryReconciler) generateClusterRole(cp *habanalabsv1.ClusterPolicy) *rbacv1.ClusterRole {
	clusterRole := models.ClusterRole(cp, r.component)
	clusterRole.Rules = []rbacv1.PolicyRule{
		{
			Verbs:     []string{"get", "patch"},
			Resources: []string{"nodes"},
			APIGroups: []string{""},
		},
	}
	return clusterRole
}

func (r *FeatureDiscoveryReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err := r.client.Delete(ctx, ds)
	if client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("deleting daemon set: %w", err)
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err = r.client.Delete(ctx, serviceAccount)
	if client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("deleting service account: %w", err)
	}

	cr := models.ClusterRole(cp, r.component)
	err = r.client.Delete(ctx, cr)
	if client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("deleting cluster role: %w", err)
	}

	crb := models.ClusterRoleBinding(cp, r.component, r.namespace)
	err = r.client.Delete(ctx, crb)
	if client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("deleting cluster role binding: %w", err)
	}

	err = r.serviceAccount.Delete(ctx, &corev1.ServiceAccount{})
	if client.IgnoreNotFound(err) != nil {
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
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    featureDiscoveryReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  featureDiscoveryReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (r *FeatureDiscoveryReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy) *v1.DaemonSet {
	daemonSet := models.DaemonSet(cp, r.component, r.namespace)

	podTemplateSpec := daemonSet.Spec.Template

	volumes := []corev1.Volume{
		{
			Name: "os-release",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/usr/lib/os-release",
					Type: ptr.To(corev1.HostPathFileOrCreate),
				},
			},
		},
		{
			Name: "host-os-release",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/os-release",
					Type: ptr.To(corev1.HostPathFileOrCreate),
				},
			},
		},
	}

	mounts := []corev1.VolumeMount{
		{
			Name:      "os-release",
			ReadOnly:  true,
			MountPath: "/host/usr/lib/os-release",
		},
		{
			Name:      "host-os-release",
			ReadOnly:  true,
			MountPath: "/host/etc/os-release",
		},
	}

	args := []string{}

	// Add required volumes and app flags if user requested the HFS to run as NFD plugin
	if cp.Spec.FeatureDiscovery.NFDEnabled {
		args = append(args, "--nfd")

		volumes = append(volumes, corev1.Volume{
			Name: "nfd-output-dir",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/kubernetes/node-feature-discovery/features.d/",
				},
			},
		})
		mounts = append(mounts, corev1.VolumeMount{
			Name:      "nfd-output-dir",
			ReadOnly:  false,
			MountPath: "/etc/kubernetes/node-feature-discovery/features.d/",
		})
	} else {
		podTemplateSpec.Spec.ServiceAccountName = models.ServiceAccount(cp, r.component, r.namespace).Name
	}

	podTemplateSpec.Spec.Volumes = volumes

	resources := getResources(cp.Spec.FeatureDiscovery.Runner.Resources, r.defaultResources)
	podTemplateSpec.Spec.Containers = []corev1.Container{
		{
			Name:  "hfd",
			Image: fmt.Sprintf("%s:%s", cp.Spec.FeatureDiscovery.Runner.Image.Repository, cp.Spec.FeatureDiscovery.Runner.Image.Tag),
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
				RunAsUser:              ptr.To(int64(0)),
				ReadOnlyRootFilesystem: ptr.To(true),
			},
			VolumeMounts: mounts,
			Args:         args,
			Env: []corev1.EnvVar{
				{
					Name: "KUBERNETES_NODENAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "spec.nodeName",
						},
					},
				},
				{
					Name:  "HFD_ROOT_PREFIX",
					Value: "/host",
				},
			},
		},
	}

	daemonSet.Spec.Template = podTemplateSpec

	return daemonSet
}
