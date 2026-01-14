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

package utils

import (
	"context"
	"reflect"
	"sort"
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	ocpapiconfigv1 "github.com/openshift/api/config/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestProxyConfigToEnvMap(t *testing.T) {
	config := proxyConfig{
		envs: map[string]string{
			"test": "test-value",
		},
	}

	expected := []corev1.EnvVar{
		{
			Name:  "TEST",
			Value: "test-value",
		},
		{
			Name:  "test",
			Value: "test-value",
		},
	}

	t.Run("proxyConfig to EnvMap", func(t *testing.T) {
		if got := config.ToEnvVar(); !reflect.DeepEqual(got, expected) {
			t.Errorf("ToEnvVar() = %v, want %v", got, expected)
		}
	})
}

func TestKubernetesProxyConfigured(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := false
	httpProxy := "http://proxy.example.com:8080"
	httpsProxy := "https://proxy.example.com:8080"
	noProxy := "test.com"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Proxy: habanalabsv1.ClusterPolicyProxy{
				ConfigMapName: "proxy-config",
			},
		},
	}
	objs := []client.Object{
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "proxy-config",
				Namespace: namespace,
			},
			Data: map[string]string{
				"http_proxy":  httpProxy,
				"https_proxy": httpsProxy,
				"no_proxy":    noProxy,
			},
		},
		cp,
	}
	expectedEnv := []corev1.EnvVar{
		{
			Name:  "HTTP_PROXY",
			Value: httpProxy,
		},
		{
			Name:  "http_proxy",
			Value: httpProxy,
		},
		{
			Name:  "HTTPS_PROXY",
			Value: httpsProxy,
		},
		{
			Name:  "https_proxy",
			Value: httpsProxy,
		},
		{
			Name:  "NO_PROXY",
			Value: noProxy,
		},
		{
			Name:  "no_proxy",
			Value: noProxy,
		},
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	err = proxyManager.InjectProxyToPod(&pod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}

	sort.Slice(expectedEnv, func(i, j int) bool {
		return expectedEnv[i].Name < expectedEnv[j].Name
	})

	for _, container := range pod.Spec.Containers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if container.VolumeMounts != nil {
			t.Errorf("Expected no volume mounts, got: %v", container.VolumeMounts)
		}
	}
	for _, container := range pod.Spec.InitContainers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if container.VolumeMounts != nil {
			t.Errorf("Expected no volume mounts, got: %v", container.VolumeMounts)
		}
	}
	if pod.Spec.Volumes != nil {
		t.Errorf("Expected no volumes, got: %v", pod.Spec.Volumes)
	}
}

func TestKubernetesProxyConfiguredWithCA(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := false
	httpProxy := "http://proxy.example.com:8080"
	httpsProxy := "https://proxy.example.com:8080"
	noProxy := "test.com"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Proxy: habanalabsv1.ClusterPolicyProxy{
				ConfigMapName: "proxy-config",
			},
		},
	}
	objs := []client.Object{
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "proxy-config",
				Namespace: namespace,
			},
			Data: map[string]string{
				"http_proxy":    httpProxy,
				"https_proxy":   httpsProxy,
				"no_proxy":      noProxy,
				"ca-bundle.crt": "test-ca-bundle",
			},
		},
		cp,
	}
	expectedEnv := []corev1.EnvVar{
		{
			Name:  "HTTP_PROXY",
			Value: httpProxy,
		},
		{
			Name:  "http_proxy",
			Value: httpProxy,
		},
		{
			Name:  "HTTPS_PROXY",
			Value: httpsProxy,
		},
		{
			Name:  "https_proxy",
			Value: httpsProxy,
		},
		{
			Name:  "NO_PROXY",
			Value: noProxy,
		},
		{
			Name:  "no_proxy",
			Value: noProxy,
		},
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	err = proxyManager.InjectProxyToPod(&pod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}

	sort.Slice(expectedEnv, func(i, j int) bool {
		return expectedEnv[i].Name < expectedEnv[j].Name
	})

	for _, container := range pod.Spec.Containers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if len(container.VolumeMounts) != 1 {
			t.Errorf("Expected 1 volume mount, got: %v", container.VolumeMounts)
		}
		if container.VolumeMounts[0].Name != CABundleVolumeName {
			t.Errorf("Expected volume mount name '%s', got: %v", CABundleVolumeName, container.VolumeMounts[0].Name)
		}
		if container.VolumeMounts[0].MountPath != CABundleMountPath {
			t.Errorf("Expected volume mount path '%s', got: %v", CABundleMountPath, container.VolumeMounts[0].MountPath)
		}
	}
	for _, container := range pod.Spec.InitContainers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if len(container.VolumeMounts) != 1 {
			t.Errorf("Expected 1 volume mount, got: %v", container.VolumeMounts)
		}
		if container.VolumeMounts[0].Name != CABundleVolumeName {
			t.Errorf("Expected volume mount name '%s', got: %v", CABundleVolumeName, container.VolumeMounts[0].Name)
		}
		if container.VolumeMounts[0].MountPath != CABundleMountPath {
			t.Errorf("Expected volume mount path '%s', got: %v", CABundleMountPath, container.VolumeMounts[0].MountPath)
		}
	}
	if len(pod.Spec.Volumes) != 1 {
		t.Errorf("Expected 1 volume, got: %v", pod.Spec.Volumes)
	}
	if pod.Spec.Volumes[0].Name != CABundleVolumeName {
		t.Errorf("Expected volume name '%s', got: %v", CABundleVolumeName, pod.Spec.Volumes[0].Name)
	}
	if pod.Spec.Volumes[0].VolumeSource.ConfigMap.LocalObjectReference.Name != ProxyConfigMapName {
		t.Errorf("Expected volume source config map name '%s', got: %v", ProxyConfigMapName, pod.Spec.Volumes[0].VolumeSource.ConfigMap.LocalObjectReference.Name)
	}
}

func TestKubernetesProxyNotConfigured(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := false
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{},
	}
	objs := []client.Object{
		cp,
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	newPod := pod.DeepCopy()
	err = proxyManager.InjectProxyToPod(newPod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}
	if !reflect.DeepEqual(pod, newPod) {
		t.Errorf("Expected no changes to pod %v, got: %v", pod, newPod)
	}
}

func TestOpenshiftProxyConfigured(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := true
	httpProxy := "http://proxy.example.com:8080"
	httpsProxy := "https://proxy.example.com:8080"
	noProxy := "test.com"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{},
	}
	objs := []client.Object{
		&ocpapiconfigv1.Proxy{
			ObjectMeta: metav1.ObjectMeta{
				Name: "cluster",
			},
			Spec: ocpapiconfigv1.ProxySpec{
				HTTPProxy:  httpProxy,
				HTTPSProxy: httpsProxy,
				NoProxy:    noProxy,
			},
			Status: ocpapiconfigv1.ProxyStatus{
				HTTPProxy:  httpProxy,
				HTTPSProxy: httpsProxy,
				NoProxy:    noProxy,
			},
		},
		cp,
	}
	expectedEnv := []corev1.EnvVar{
		{
			Name:  "HTTP_PROXY",
			Value: httpProxy,
		},
		{
			Name:  "http_proxy",
			Value: httpProxy,
		},
		{
			Name:  "HTTPS_PROXY",
			Value: httpsProxy,
		},
		{
			Name:  "https_proxy",
			Value: httpsProxy,
		},
		{
			Name:  "NO_PROXY",
			Value: noProxy,
		},
		{
			Name:  "no_proxy",
			Value: noProxy,
		},
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	err = proxyManager.InjectProxyToPod(&pod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}

	sort.Slice(expectedEnv, func(i, j int) bool {
		return expectedEnv[i].Name < expectedEnv[j].Name
	})

	for _, container := range pod.Spec.Containers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if container.VolumeMounts != nil {
			t.Errorf("Expected no volume mounts, got: %v", container.VolumeMounts)
		}
	}
	for _, container := range pod.Spec.InitContainers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if container.VolumeMounts != nil {
			t.Errorf("Expected no volume mounts, got: %v", container.VolumeMounts)
		}
	}
	if pod.Spec.Volumes != nil {
		t.Errorf("Expected no volumes, got: %v", pod.Spec.Volumes)
	}
}

func TestOpenshiftProxyConfiguredWithCA(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := true
	httpProxy := "http://proxy.example.com:8080"
	httpsProxy := "https://proxy.example.com:8080"
	noProxy := "test.com"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{},
	}
	objs := []client.Object{
		&ocpapiconfigv1.Proxy{
			ObjectMeta: metav1.ObjectMeta{
				Name: "cluster",
			},
			Spec: ocpapiconfigv1.ProxySpec{
				HTTPProxy:  httpProxy,
				HTTPSProxy: httpsProxy,
				NoProxy:    noProxy,
				TrustedCA: ocpapiconfigv1.ConfigMapNameReference{
					Name: "ca-bundle",
				},
			},
			Status: ocpapiconfigv1.ProxyStatus{
				HTTPProxy:  httpProxy,
				HTTPSProxy: httpsProxy,
				NoProxy:    noProxy,
			},
		},
		cp,
	}
	expectedEnv := []corev1.EnvVar{
		{
			Name:  "HTTP_PROXY",
			Value: httpProxy,
		},
		{
			Name:  "http_proxy",
			Value: httpProxy,
		},
		{
			Name:  "HTTPS_PROXY",
			Value: httpsProxy,
		},
		{
			Name:  "https_proxy",
			Value: httpsProxy,
		},
		{
			Name:  "NO_PROXY",
			Value: noProxy,
		},
		{
			Name:  "no_proxy",
			Value: noProxy,
		},
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	err = proxyManager.InjectProxyToPod(&pod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}

	sort.Slice(expectedEnv, func(i, j int) bool {
		return expectedEnv[i].Name < expectedEnv[j].Name
	})

	for _, container := range pod.Spec.Containers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if len(container.VolumeMounts) != 1 {
			t.Errorf("Expected 1 volume mount, got: %v", container.VolumeMounts)
		}
		if container.VolumeMounts[0].Name != CABundleVolumeName {
			t.Errorf("Expected volume mount name '%s', got: %v", CABundleVolumeName, container.VolumeMounts[0].Name)
		}
		if container.VolumeMounts[0].MountPath != CABundleMountPath {
			t.Errorf("Expected volume mount path '%s', got: %v", CABundleMountPath, container.VolumeMounts[0].MountPath)
		}
	}
	for _, container := range pod.Spec.InitContainers {
		sort.Slice(container.Env, func(i, j int) bool {
			return container.Env[i].Name < container.Env[j].Name
		})
		if !reflect.DeepEqual(container.Env, expectedEnv) {
			t.Errorf("Expected env vars: %v, got: %v", expectedEnv, container.Env)
		}
		if len(container.VolumeMounts) != 1 {
			t.Errorf("Expected 1 volume mount, got: %v", container.VolumeMounts)
		}
		if container.VolumeMounts[0].Name != CABundleVolumeName {
			t.Errorf("Expected volume mount name '%s', got: %v", CABundleVolumeName, container.VolumeMounts[0].Name)
		}
		if container.VolumeMounts[0].MountPath != CABundleMountPath {
			t.Errorf("Expected volume mount path '%s', got: %v", CABundleMountPath, container.VolumeMounts[0].MountPath)
		}
	}
	if len(pod.Spec.Volumes) != 1 {
		t.Errorf("Expected 1 volume, got: %v", pod.Spec.Volumes)
	}
	if pod.Spec.Volumes[0].Name != CABundleVolumeName {
		t.Errorf("Expected volume name '%s', got: %v", CABundleVolumeName, pod.Spec.Volumes[0].Name)
	}
	if pod.Spec.Volumes[0].VolumeSource.ConfigMap.LocalObjectReference.Name != ProxyConfigMapName {
		t.Errorf("Expected volume source config map name '%s', got: %v", ProxyConfigMapName, pod.Spec.Volumes[0].VolumeSource.ConfigMap.LocalObjectReference.Name)
	}

	cm := &corev1.ConfigMap{}
	err = c.Get(context.Background(), client.ObjectKey{
		Name:      ProxyConfigMapName,
		Namespace: namespace,
	}, cm)
	if err != nil {
		t.Fatalf("Failed to get ConfigMap: %v", err)
	}
	if _, ok := cm.Labels["config.openshift.io/inject-trusted-cabundle"]; !ok {
		t.Errorf("Expected annotation 'config.openshift.io/inject-trusted-cabundle' not found")
	}
}

func TestOpenshiftProxyNotConfigured(t *testing.T) {
	namespace := "habana-ai-operator"
	isOpenShift := false
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{},
	}
	objs := []client.Object{
		&ocpapiconfigv1.Proxy{
			ObjectMeta: metav1.ObjectMeta{
				Name: "cluster",
			},
		},
		cp,
	}

	c, _ := utils.CreateClientAndScheme(objs...)
	proxyManager, err := NewProxyManager(context.Background(), c, isOpenShift, namespace, cp)
	if err != nil {
		t.Fatalf("Failed to create ProxyManager: %v", err)
	}
	pod := &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "test-container",
					Image: "test-image",
				},
			},
			InitContainers: []corev1.Container{
				{
					Name:  "test-init-container",
					Image: "test-init-image",
				},
			},
		},
	}
	newPod := pod.DeepCopy()
	err = proxyManager.InjectProxyToPod(newPod)
	if err != nil {
		t.Fatalf("Failed to inject proxy to pod: %v", err)
	}
	if !reflect.DeepEqual(pod, newPod) {
		t.Errorf("Expected no changes to pod %v, got: %v", pod, newPod)
	}
}
