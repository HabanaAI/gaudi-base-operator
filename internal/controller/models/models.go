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

// Package models provides kubernetes components' metadata with defaults.
// It's the user responsibility to add the dynamic parts for his needs.
package models

import (
	"fmt"

	"maps"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func ConfigMap(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-cm", cp.Name, component),
			Namespace: namespace,
			Labels:    DefaultLabels(cp.Name, component),
		},
	}
}

type DaemonSetOpts func(*appsv1.DaemonSet)

func WithDeviceExistsNodeAffinity() DaemonSetOpts {
	return func(ds *appsv1.DaemonSet) {
		if ds.Spec.Template.Spec.Affinity == nil {
			initializeNodeAffinity(ds)
		}

		ds.Spec.Template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions =
			append(ds.Spec.Template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions,
				DefaultDeviceExistsNodeAffinity()...)
	}
}

func WithDriverLoadedNodeAffinity() DaemonSetOpts {
	return func(ds *appsv1.DaemonSet) {
		if ds.Spec.Template.Spec.Affinity == nil {
			initializeNodeAffinity(ds)
		}

		ds.Spec.Template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions =
			append(ds.Spec.Template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions,
				DefaultDriverLoadedNodeAffinity()...)

	}
}

func initializeNodeAffinity(ds *appsv1.DaemonSet) {
	ds.Spec.Template.Spec.Affinity = &corev1.Affinity{
		NodeAffinity: &corev1.NodeAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
				NodeSelectorTerms: []corev1.NodeSelectorTerm{
					{
						MatchExpressions: []corev1.NodeSelectorRequirement{},
					},
				},
			},
		},
	}
}

func DaemonSet(cp *habanalabsv1.ClusterPolicy, component string, namespace string, opts ...DaemonSetOpts) *appsv1.DaemonSet {
	nodeSelector := make(map[string]string)

	// Set NodeSelector as-is if it's defined in the CR.
	// Otherwise, set the default NFD node selector if NFD is enabled.
	if len(cp.Spec.NodeSelector) > 0 {
		maps.Copy(nodeSelector, cp.Spec.NodeSelector)
	} else if cp.Spec.FeatureDiscovery.NFDEnabled {
		nodeSelector = DefaultNFDNodeSelector()
	}

	daemonSet := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-ds", cp.Name, component),
			Namespace: namespace,
			Labels:    DefaultLabels(cp.Name, component),
		},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{
				MatchLabels: DefaultLabels(cp.Name, component),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: DefaultLabels(cp.Name, component),
				},
				Spec: corev1.PodSpec{
					NodeSelector: nodeSelector,
				},
			},
		},
	}

	for _, opt := range opts {
		opt(daemonSet)
	}

	return daemonSet
}

func ServiceAccount(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-sa", cp.Name, component),
			Namespace: namespace,
			Labels:    DefaultLabels(cp.Name, component),
		},
	}
}

// Service returns the model of ObjectMeta and the spec selector set to defaults.
// User need to handle the spec.
func Service(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-svc", cp.Name, component),
			Namespace: namespace,
			Labels:    DefaultLabels(cp.Name, component),
		},
		Spec: corev1.ServiceSpec{
			Selector: DefaultLabels(cp.Name, component),
		},
	}
}

func Role(cp *habanalabsv1.ClusterPolicy, component string) *rbacv1.ClusterRole {
	return &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{
			Name:   fmt.Sprintf("%s-%s-cr", cp.Name, component),
			Labels: DefaultLabels(cp.Name, component),
		},
	}
}

func RoleBinding(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *rbacv1.ClusterRoleBinding {
	return &rbacv1.ClusterRoleBinding{
		// Keep as reference
		ObjectMeta: metav1.ObjectMeta{
			Name:   fmt.Sprintf("%s-%s-crb", cp.Name, component),
			Labels: DefaultLabels(cp.Name, component),
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     fmt.Sprintf("%s-%s-cr", cp.Name, component),
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      fmt.Sprintf("%s-%s-sa", cp.Name, component),
				Namespace: namespace,
			},
		},
	}
}

func ClusterRole(cp *habanalabsv1.ClusterPolicy, component string) *rbacv1.ClusterRole {
	return &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{
			Name:   fmt.Sprintf("%s-%s-cr", cp.Name, component),
			Labels: DefaultLabels(cp.Name, component),
		},
	}
}

// ClusterRoleBinding returns the complete component based on the defaults name and labels configuration
// as defined in the package.
func ClusterRoleBinding(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *rbacv1.ClusterRoleBinding {
	return &rbacv1.ClusterRoleBinding{
		// Keep as reference
		ObjectMeta: metav1.ObjectMeta{
			Name:   fmt.Sprintf("%s-%s-crb", cp.Name, component),
			Labels: DefaultLabels(cp.Name, component),
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     fmt.Sprintf("%s-%s-cr", cp.Name, component),
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      fmt.Sprintf("%s-%s-sa", cp.Name, component),
				Namespace: namespace,
			},
		},
	}
}

// SCC is a security format for Openshift which enables a service account to create pods with hostPath/privileged/... access
// SCCRoleBinding returns the complete component based on the defaults name and labels configuration
// as defined in the package.
func PrivilegedSCCRoleBinding(cp *habanalabsv1.ClusterPolicy, component string, namespace string) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		// Keep as reference
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-privileged-rb", cp.Name, component),
			Namespace: namespace,
			Labels:    DefaultLabels(cp.Name, component),
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     "system:openshift:scc:privileged",
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      fmt.Sprintf("%s-%s-sa", cp.Name, component),
				Namespace: namespace,
			},
		},
	}
}

func DefaultLabels(clusterPolicyName string, component string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/component": component,
		"app.kubernetes.io/name":      clusterPolicyName,
	}
}

func DefaultNFDNodeSelector() map[string]string {
	return map[string]string{
		"intel.feature.node.kubernetes.io/gaudi-pci": "true",
	}
}

func DefaultDeviceExistsNodeAffinity() []corev1.NodeSelectorRequirement {
	return []corev1.NodeSelectorRequirement{
		{
			Key:      "habana.ai/device.count",
			Operator: corev1.NodeSelectorOpExists,
		},
		{
			Key:      "habana.ai/device.count",
			Operator: corev1.NodeSelectorOpGt,
			Values:   []string{"0"},
		},
	}
}

func DefaultDriverLoadedNodeAffinity() []corev1.NodeSelectorRequirement {
	return []corev1.NodeSelectorRequirement{
		{
			Key:      "habana.ai/driver.version",
			Operator: corev1.NodeSelectorOpExists,
		},
	}
}
