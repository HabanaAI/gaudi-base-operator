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
package utils

import (
	"context"
	"maps"
	"slices"
	"strings"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	ocpapiconfigv1 "github.com/openshift/api/config/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	CABundleConfigMapKey        = "ca-bundle.crt"
	CABundleMountPath           = "/etc/pki/ca-trust/extracted/pem"
	CABundlePEMFile             = "tls-ca-bundle.pem"
	CABundleVolumeName          = "ca-bundle"
	HttpProxyKey                = "http_proxy"
	HttpsProxyKey               = "https_proxy"
	NoProxyKey                  = "no_proxy"
	OCPProxyConfigMapLabelKey   = "config.openshift.io/inject-trusted-cabundle"
	OCPProxyConfigMapLabelValue = "true"
	ProxyConfigMapName          = "proxy-config"
)

type ProxyManager struct {
	client        client.Client
	namespace     string
	proxyConfig   *proxyConfig
	clusterPolicy *habanalabsv1.ClusterPolicy
}

func NewProxyManager(ctx context.Context, client client.Client, isOpenShift bool, namespace string, cp *habanalabsv1.ClusterPolicy) (*ProxyManager, error) {
	manager := ProxyManager{
		client:        client,
		namespace:     namespace,
		clusterPolicy: cp,
	}

	var err error
	if cp.Spec.Proxy.ConfigMapName != "" {
		err = manager.initializeKubernetesProxy(ctx)
	} else if isOpenShift {
		err = manager.initializeOCPProxy(ctx)
	}

	if err != nil {
		return nil, err
	}

	return &manager, nil
}

func (p *ProxyManager) InjectProxyToPod(pod *corev1.PodTemplateSpec) error {
	if p.proxyConfig == nil {
		return nil
	}

	p.injectProxyToContainers(pod.Spec.Containers)
	p.injectProxyToContainers(pod.Spec.InitContainers)

	if p.proxyConfig.mountCaBundle {
		pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{
			Name: CABundleVolumeName,
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ProxyConfigMapName,
					},
					Items: []corev1.KeyToPath{
						{
							Key:  CABundleConfigMapKey,
							Path: CABundlePEMFile,
						},
					},
				},
			},
		})
	}

	return nil
}

func (p *ProxyManager) injectProxyToContainers(containers []corev1.Container) {
	if containers == nil {
		return
	}

	for i := range containers {
		container := &containers[i]

		// Add proxy environment variables to each container
		container.Env = append(containers[i].Env, p.proxyConfig.ToEnvVar()...)

		if p.proxyConfig.mountCaBundle {
			// Add proxy CA cert as volume to each container
			container.VolumeMounts = append(containers[i].VolumeMounts, corev1.VolumeMount{
				Name:      CABundleVolumeName,
				MountPath: CABundleMountPath,
				ReadOnly:  true,
			})
		}
	}
}

func (p *ProxyManager) initializeKubernetesProxy(ctx context.Context) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      p.clusterPolicy.Spec.Proxy.ConfigMapName,
			Namespace: p.namespace,
		},
	}
	err := p.client.Get(ctx, client.ObjectKeyFromObject(cm), cm)
	if err != nil {
		return err
	}
	proxyMap := map[string]string{
		HttpProxyKey:  GetOrDefault(cm.Data, HttpProxyKey, ""),
		HttpsProxyKey: GetOrDefault(cm.Data, HttpsProxyKey, ""),
		NoProxyKey:    GetOrDefault(cm.Data, NoProxyKey, ""),
	}

	mountCaBundle := GetOrDefault(cm.Data, CABundleConfigMapKey, "") != ""

	p.proxyConfig = &proxyConfig{
		envs:          proxyMap,
		mountCaBundle: mountCaBundle,
	}
	return nil
}

func (p *ProxyManager) initializeOCPProxy(ctx context.Context) error {
	proxy, err := p.getOCPClusterWideProxy(ctx)
	if err != nil {
		return err
	}
	proxyMap := map[string]string{
		HttpProxyKey:  proxy.Status.HTTPProxy,
		HttpsProxyKey: proxy.Status.HTTPSProxy,
		NoProxyKey:    proxy.Status.NoProxy,
	}
	if proxy.Spec.TrustedCA.Name != "" {
		err := p.createOCPProxyConfigMap(ctx)
		if err != nil {
			return err
		}
	}
	p.proxyConfig = &proxyConfig{
		envs:          proxyMap,
		mountCaBundle: proxy.Spec.TrustedCA.Name != "",
	}
	return nil
}

func (p *ProxyManager) getOCPClusterWideProxy(ctx context.Context) (*ocpapiconfigv1.Proxy, error) {
	proxy := &ocpapiconfigv1.Proxy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster",
		},
	}
	err := p.client.Get(ctx, client.ObjectKeyFromObject(proxy), proxy)
	if err != nil && !errors.IsNotFound(err) {
		return nil, err
	}
	return proxy, nil
}

func (p *ProxyManager) createOCPProxyConfigMap(ctx context.Context) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ProxyConfigMapName,
			Namespace: p.namespace,
			Labels: map[string]string{
				OCPProxyConfigMapLabelKey: OCPProxyConfigMapLabelValue,
			},
		},
	}

	if err := p.client.Get(ctx, client.ObjectKeyFromObject(cm), cm); err != nil {
		if errors.IsNotFound(err) {
			return p.client.Create(ctx, cm)
		}
		return err
	}
	return nil
}

type proxyConfig struct {
	envs          map[string]string
	mountCaBundle bool
}

func (p *proxyConfig) ToEnvVar() []corev1.EnvVar {
	envVars := []corev1.EnvVar{}

	keys := slices.Sorted(maps.Keys(p.envs))
	for _, key := range keys {
		if p.envs[key] != "" {
			envVars = append(envVars, corev1.EnvVar{
				Name:  strings.ToUpper(key),
				Value: p.envs[key],
			})
			envVars = append(envVars, corev1.EnvVar{
				Name:  strings.ToLower(key),
				Value: p.envs[key],
			})
		}
	}

	if len(envVars) == 0 {
		return nil
	}

	return envVars
}
