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
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	bmcMonitoringReadyConditionName = "BMCMonitoringReady"
)

type BmcMonitoringReconciler struct {
	reconciler       *reconcilers.Reconciler
	defaultResources resources
	namespace        string
	component        string
	client           client.Client
}

func NewBmcMonitoringReconciler(client client.Client, scheme *runtime.Scheme, namespace string) *BmcMonitoringReconciler {
	component := "bmc-monitoring"

	reconciler := reconcilers.NewReconciler(client, scheme, component)

	return &BmcMonitoringReconciler{
		reconciler: reconciler,
		client:     client,
		namespace:  namespace,
		component:  component,
		defaultResources: resources{
			limitCpu:      intstr.FromString("250m"),
			limitMemory:   "250Mi",
			requestCpu:    intstr.FromString("150m"),
			requestMemory: "100Mi",
		},
	}
}

func (r *BmcMonitoringReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	logger.Info("Reconciling")

	if err := validateImageInput(cp.Spec.BmcMonitoring.Image); err != nil {
		return fmt.Errorf("validating input: %w", err)
	}

	configMap := models.ConfigMap(cp, r.component, r.namespace)
	err := r.client.Get(ctx, client.ObjectKeyFromObject(configMap), configMap)
	if err != nil {
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("reading config map: %w", err)
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err = r.reconciler.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
	if err != nil {
		return fmt.Errorf("reconciling service account: %w", err)
	}

	clusterRole := r.generateClusterRole(cp)
	err = r.reconciler.Reconcile(ctx, cp, clusterRole, &rbacv1.ClusterRole{})
	if err != nil {
		return fmt.Errorf("reconciling cluster role: %w", err)
	}

	clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, r.namespace)
	err = r.reconciler.Reconcile(ctx, cp, clusterRoleBinding, &rbacv1.ClusterRoleBinding{})
	if err != nil {
		return fmt.Errorf("reconciling cluster role binding: %w", err)
	}

	ds := r.generateDaemonSet(cp)
	err = r.reconciler.Reconcile(ctx, cp, ds, &v1.DaemonSet{})
	if err != nil {
		return fmt.Errorf("reconcilling daemon set: %w", err)
	}

	service := r.generateService(cp)
	err = r.reconciler.Reconcile(ctx, cp, service, &corev1.Service{})
	if err != nil {
		return fmt.Errorf("reconciling service: %w", err)
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:               bmcMonitoringReadyConditionName,
		Status:             condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:             bmcMonitoringReadyConditionName,
		Message:            daemonSetStatus,
		LastTransitionTime: metav1.Now(),
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed reconcile")
	return nil
}

func (r *BmcMonitoringReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component, "state", "deletion")

	logger.Info("Deleting managed resources")

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err := r.reconciler.Delete(ctx, serviceAccount)
	if err != nil {
		return err
	}

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err = r.reconciler.Delete(ctx, ds)
	if err != nil {
		return err
	}

	service := models.Service(cp, r.component, r.namespace)
	err = r.reconciler.Delete(ctx, service)
	if err != nil {
		return err
	}

	clusterRole := models.ClusterRole(cp, r.component)
	err = r.reconciler.Delete(ctx, clusterRole)
	if err != nil {
		return err
	}

	clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, r.namespace)
	err = r.reconciler.Delete(ctx, clusterRoleBinding)
	if err != nil {
		return err
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:               bmcMonitoringReadyConditionName,
		Status:             condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:             bmcMonitoringReadyConditionName,
		Message:            daemonSetStatus,
		LastTransitionTime: metav1.Now(),
	})
	if err != nil {
		return fmt.Errorf("updating daemonset status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (r *BmcMonitoringReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy) *v1.DaemonSet {
	daemonSet := models.DaemonSet(cp, r.component, r.namespace, models.WithDeviceExistsNodeAffinity(), models.WithDriverLoadedNodeAffinity())

	resources := getResources(cp.Spec.BmcMonitoring.Resources, r.defaultResources)

	podTemplate := daemonSet.Spec.Template

	podTemplate.SetLabels(daemonSet.Labels)

	podTemplate.Spec.ServiceAccountName = models.ServiceAccount(cp, r.component, r.namespace).Name

	podTemplate.Spec.Volumes = []corev1.Volume{
		{
			Name: "config-volume",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: models.ConfigMap(cp, r.component, r.namespace).Name,
					},
				},
			},
		},
	}
	podTemplate.Spec.Containers = []corev1.Container{
		{
			Name:  fmt.Sprintf("%s-%s", cp.Name, r.component),
			Image: fmt.Sprintf("%s:%s", cp.Spec.BmcMonitoring.Image.Repository, cp.Spec.BmcMonitoring.Image.Tag),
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
			ReadinessProbe: &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{
						Port: intstr.FromInt(5000),
						Path: "/debug/readiness",
					},
				},
				InitialDelaySeconds: 5,
				PeriodSeconds:       15,
				TimeoutSeconds:      5,
				SuccessThreshold:    1,
				FailureThreshold:    2,
			},
			LivenessProbe: &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{
						Port: intstr.FromInt(5000),
						Path: "/debug/liveness",
					},
				},
				InitialDelaySeconds: 5,
				PeriodSeconds:       30,
				TimeoutSeconds:      5,
				SuccessThreshold:    1,
				FailureThreshold:    2,
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "config-volume",
					MountPath: " /tmp",
				},
			},
			Args: []string{
				"--config",
				"/tmp/config.json",
			},
			Env: []corev1.EnvVar{
				{
					Name: "KUBERNETES_NODENAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "spec.nodeName",
						},
					},
				},
			},
		},
	}
	daemonSet.Spec.Template = podTemplate

	return daemonSet
}

func (r *BmcMonitoringReconciler) generateService(cp *habanalabsv1.ClusterPolicy) *corev1.Service {
	service := models.Service(cp, r.component, r.namespace)
	service.Spec.Ports = []corev1.ServicePort{
		{
			Name:       "bmc-monitoring-endpoint",
			Port:       int32(5000),
			TargetPort: intstr.FromInt(5000),
			Protocol:   corev1.ProtocolTCP,
		},
	}

	return service
}

func (r *BmcMonitoringReconciler) generateClusterRole(cp *habanalabsv1.ClusterPolicy) *rbacv1.ClusterRole {
	cr := models.ClusterRole(cp, r.component)
	cr.Rules = []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			// TODO: work with secrets instead since it has sensitive data
			Resources: []string{"configmaps"},
			Verbs:     []string{"get", "list", "watch"},
		},
	}
	return cr
}
