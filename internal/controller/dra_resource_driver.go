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

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/reconcilers"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	resourcev1 "k8s.io/api/resource/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	draResourceDriverReadyConditionName = "DRAResourceDriverReady"
	draDriverName                       = "gaudi.intel.com"
)

type DRAResourceDriverReconciler struct {
	daemonset          *reconcilers.Reconciler
	serviceAccount     *reconcilers.Reconciler
	sccRoleBinding     *reconcilers.Reconciler
	clusterRole        *reconcilers.Reconciler
	clusterRoleBinding *reconcilers.Reconciler
	validatingPolicy   *reconcilers.Reconciler
	validatingBinding  *reconcilers.Reconciler
	deviceClass        *reconcilers.Reconciler
	defaultResources   resources
	namespace          string
	component          string
	isOpenshift        bool
	client             client.Client
}

func NewDRAResourceDriverReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *DRAResourceDriverReconciler {
	component := "dra-resource-driver"

	return &DRAResourceDriverReconciler{
		daemonset:          reconcilers.NewReconciler(client, scheme, component),
		serviceAccount:     reconcilers.NewReconciler(client, scheme, component),
		sccRoleBinding:     reconcilers.NewReconciler(client, scheme, component),
		clusterRole:        reconcilers.NewReconciler(client, scheme, component),
		clusterRoleBinding: reconcilers.NewReconciler(client, scheme, component),
		validatingPolicy:   reconcilers.NewReconciler(client, scheme, component),
		validatingBinding:  reconcilers.NewReconciler(client, scheme, component),
		deviceClass:        reconcilers.NewReconciler(client, scheme, component),
		isOpenshift:        isOpenshift,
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

func (r *DRAResourceDriverReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	logger.Info("Reconciling")

	if err := validateImageInput(cp.Spec.DRAResourceDriver.Image); err != nil {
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

	clusterRole := r.generateClusterRole(cp)
	err = r.clusterRole.Reconcile(ctx, cp, clusterRole, &rbacv1.ClusterRole{})
	if err != nil {
		return fmt.Errorf("reconciling cluster role: %w", err)
	}

	clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, r.namespace)
	err = r.clusterRoleBinding.Reconcile(ctx, cp, clusterRoleBinding, &rbacv1.ClusterRoleBinding{})
	if err != nil {
		return fmt.Errorf("reconciling cluster role binding: %w", err)
	}

	deviceClass := r.generateDeviceClass(cp)
	err = r.deviceClass.Reconcile(ctx, cp, deviceClass, &resourcev1.DeviceClass{})
	if err != nil && !meta.IsNoMatchError(err) {
		return fmt.Errorf("reconciling device class: %w", err)
	}

	validatingPolicy := r.generateValidatingAdmissionPolicy(cp)
	err = r.validatingPolicy.Reconcile(ctx, cp, validatingPolicy, &admissionregistrationv1.ValidatingAdmissionPolicy{})
	if err != nil && !meta.IsNoMatchError(err) {
		return fmt.Errorf("reconciling validating admission policy: %w", err)
	}

	validatingBinding := r.generateValidatingAdmissionPolicyBinding(cp)
	err = r.validatingBinding.Reconcile(ctx, cp, validatingBinding, &admissionregistrationv1.ValidatingAdmissionPolicyBinding{})
	if err != nil && !meta.IsNoMatchError(err) {
		return fmt.Errorf("reconciling validating admission policy binding: %w", err)
	}

	ds := r.generateDaemonSet(cp)
	err = r.daemonset.Reconcile(ctx, cp, ds, &v1.DaemonSet{})
	if err != nil {
		return fmt.Errorf("reconciling daemonset: %w", err)
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    draResourceDriverReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  draResourceDriverReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed reconcile")
	return nil
}

func (r *DRAResourceDriverReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	logger.Info("Deleting managed resources")

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err := r.daemonset.Delete(ctx, ds)
	if err != nil {
		return err
	}

	crb := models.ClusterRoleBinding(cp, r.component, r.namespace)
	err = r.clusterRoleBinding.Delete(ctx, crb)
	if err != nil {
		return err
	}

	cr := models.ClusterRole(cp, r.component)
	err = r.clusterRole.Delete(ctx, cr)
	if err != nil {
		return err
	}

	dc := r.generateDeviceClass(cp)
	err = r.deviceClass.Delete(ctx, dc)
	if err != nil && !meta.IsNoMatchError(err) {
		return err
	}

	validatingBinding := r.generateValidatingAdmissionPolicyBinding(cp)
	err = r.validatingBinding.Delete(ctx, validatingBinding)
	if err != nil && !meta.IsNoMatchError(err) {
		return err
	}

	validatingPolicy := r.generateValidatingAdmissionPolicy(cp)
	err = r.validatingPolicy.Delete(ctx, validatingPolicy)
	if err != nil && !meta.IsNoMatchError(err) {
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
	if cp.Spec.AcceleratorAllocationMode == habanalabsv1.AcceleratorAllocationModeDevicePlugin {
		status = metav1.ConditionTrue
		message = "Disabled by accelerator allocation mode: dra-resource-driver was deleted"
	}

	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    draResourceDriverReadyConditionName,
		Status:  status,
		Reason:  draResourceDriverReadyConditionName,
		Message: message,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (r *DRAResourceDriverReconciler) generateClusterRole(cp *habanalabsv1.ClusterPolicy) *rbacv1.ClusterRole {
	clusterRole := models.ClusterRole(cp, r.component)
	clusterRole.Rules = []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			Resources: []string{"nodes"},
			Verbs:     []string{"get"},
		},
		{
			APIGroups: []string{"resource.k8s.io"},
			Resources: []string{"resourceslices"},
			Verbs:     []string{"get", "list", "watch", "create", "update", "patch", "delete"},
		},
		{
			APIGroups: []string{"resource.k8s.io"},
			Resources: []string{"resourceclaims"},
			Verbs:     []string{"get"},
		},
	}
	return clusterRole
}

func (r *DRAResourceDriverReconciler) generateDeviceClass(cp *habanalabsv1.ClusterPolicy) *resourcev1.DeviceClass {
	return &resourcev1.DeviceClass{
		ObjectMeta: metav1.ObjectMeta{
			Name:   draDriverName,
			Labels: models.DefaultLabels(cp.Name, r.component),
		},
		Spec: resourcev1.DeviceClassSpec{
			Selectors: []resourcev1.DeviceSelector{
				{
					CEL: &resourcev1.CELDeviceSelector{
						Expression: fmt.Sprintf(`device.driver == "%s"`, draDriverName),
					},
				},
			},
		},
	}
}

func (r *DRAResourceDriverReconciler) generateValidatingAdmissionPolicy(cp *habanalabsv1.ClusterPolicy) *admissionregistrationv1.ValidatingAdmissionPolicy {
	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	failurePolicy := admissionregistrationv1.Fail

	return &admissionregistrationv1.ValidatingAdmissionPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "resourceslices-policy-dra-kubelet-plugin-gaudi",
			Labels: models.DefaultLabels(cp.Name, r.component),
		},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicySpec{
			FailurePolicy: &failurePolicy,
			MatchConstraints: &admissionregistrationv1.MatchResources{
				ResourceRules: []admissionregistrationv1.NamedRuleWithOperations{
					{
						RuleWithOperations: admissionregistrationv1.RuleWithOperations{
							Operations: []admissionregistrationv1.OperationType{"CREATE", "UPDATE", "DELETE"},
							Rule: admissionregistrationv1.Rule{
								APIGroups:   []string{"resource.k8s.io"},
								APIVersions: []string{"v1"},
								Resources:   []string{"resourceslices"},
							},
						},
					},
				},
			},
			MatchConditions: []admissionregistrationv1.MatchCondition{
				{
					Name:       "isRestrictedUser",
					Expression: fmt.Sprintf(`request.userInfo.username == "system:serviceaccount:%s:%s"`, r.namespace, serviceAccount.Name),
				},
			},
			Variables: []admissionregistrationv1.Variable{
				{
					Name:       "userNodeName",
					Expression: `request.userInfo.extra[?'authentication.kubernetes.io/node-name'][0].orValue('')`,
				},
				{
					Name:       "objectNodeName",
					Expression: `(request.operation == "DELETE" ? oldObject : object).spec.?nodeName.orValue("")`,
				},
			},
			Validations: []admissionregistrationv1.Validation{
				{
					Expression: `variables.userNodeName != ""`,
					Message:    "no node association found for user, this user must run in a pod on a node and ServiceAccountTokenPodNodeInfo must be enabled",
				},
				{
					Expression:        `variables.userNodeName == variables.objectNodeName`,
					MessageExpression: `"this user running on node '"+variables.userNodeName+"' may not modify " + (variables.objectNodeName == "" ?"cluster resourceslices" : "resourceslices on node '"+variables.objectNodeName+"'")`,
				},
			},
		},
	}
}

func (r *DRAResourceDriverReconciler) generateValidatingAdmissionPolicyBinding(cp *habanalabsv1.ClusterPolicy) *admissionregistrationv1.ValidatingAdmissionPolicyBinding {
	return &admissionregistrationv1.ValidatingAdmissionPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "resourceslices-policy-dra-kubelet-plugin-gaudi",
			Labels: models.DefaultLabels(cp.Name, r.component),
		},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicyBindingSpec{
			PolicyName:        "resourceslices-policy-dra-kubelet-plugin-gaudi",
			ValidationActions: []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny},
		},
	}
}

func (r *DRAResourceDriverReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy) *v1.DaemonSet {
	daemonSet := models.DaemonSet(cp, r.component, r.namespace, models.WithDeviceExistsNodeAffinity(), models.WithDriverLoadedNodeAffinity())
	res := getResources(cp.Spec.DRAResourceDriver.Resources, r.defaultResources)

	podSpecTemplate := daemonSet.Spec.Template

	podSpecTemplate.Spec.ServiceAccountName = models.ServiceAccount(cp, r.component, r.namespace).Name

	podSpecTemplate.Spec.Volumes = []corev1.Volume{
		{
			Name: "plugins-registry",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/lib/kubelet/plugins_registry",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "plugins",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/lib/kubelet/plugins",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "cdi",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/cdi",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "varruncdi",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/var/run/cdi",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "sysfs",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/sys",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
	}

	podSpecTemplate.Spec.Containers = []corev1.Container{
		{
			Name:  fmt.Sprintf("%s-%s", cp.Name, r.component),
			Image: fmt.Sprintf("%s:%s", cp.Spec.DRAResourceDriver.Image.Repository, cp.Spec.DRAResourceDriver.Image.Tag),
			Command: []string{
				"/kubelet-gaudi-plugin",
			},
			Env: []corev1.EnvVar{
				{
					Name: "NODE_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "spec.nodeName",
						},
					},
				},
				{
					Name: "POD_NAMESPACE",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.namespace",
						},
					},
				},
				{
					Name:  "SYSFS_ROOT",
					Value: "/sys",
				},
			},
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(res.limitCpu.String()),
					corev1.ResourceMemory: resource.MustParse(res.limitMemory),
				},
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(res.requestCpu.String()),
					corev1.ResourceMemory: resource.MustParse(res.requestMemory),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Privileged:             ptr.To(true),
				ReadOnlyRootFilesystem: ptr.To(true),
				RunAsUser:              ptr.To(int64(0)),
				Capabilities: &corev1.Capabilities{
					Drop: []corev1.Capability{"ALL"},
				},
				SeccompProfile: &corev1.SeccompProfile{
					Type: corev1.SeccompProfileTypeRuntimeDefault,
				},
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "plugins-registry",
					MountPath: "/var/lib/kubelet/plugins_registry",
				},
				{
					Name:      "plugins",
					MountPath: "/var/lib/kubelet/plugins",
				},
				{
					Name:      "cdi",
					MountPath: "/etc/cdi",
				},
				{
					Name:      "varruncdi",
					MountPath: "/var/run/cdi",
				},
				{
					Name:      "sysfs",
					MountPath: "/sys",
				},
			},
		},
	}

	daemonSet.Spec.Template = podSpecTemplate
	return daemonSet
}
