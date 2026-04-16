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
	"strings"
	"testing"

	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
)

func TestRuntimeReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Runtime: habanalabsv1.ClusterPolicySpecRuntime{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habana-runtime",
						Tag:        "1.0.0",
					},
				},
				Configuration: habanalabsv1.ClusterPolicySpecRuntimeConfiguration{
					ContainerEngine: "containerd",
				},
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	r := NewRuntimeReconciler(c, scheme, namespace, IsNotOpenshift)

	ds, err := r.generateDaemonSet(cp)
	require.NoError(t, err)

	cm, err := r.generateConfigMap(cp)
	require.NoError(t, err)

	serviceAccount := models.ServiceAccount(cp, r.component, namespace)

	objs := []client.Object{
		ds,
		cm,
		serviceAccount,
	}

	// Test create
	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	require.False(t, getStatusConditionStatus(cp, runtimeReadyConditionName), "checking status condition")

	// create the ds and cm using the c
	ds, err = r.generateDaemonSet(cp)
	require.NoError(t, err)

	cm, err = r.generateConfigMap(cp)
	require.NoError(t, err)

	serviceAccount = models.ServiceAccount(cp, r.component, r.namespace)

	objs = []client.Object{
		ds,
		cm,
		serviceAccount,
	}

	// update the cluster policy
	cp.Spec.Runtime.Configuration.HabanaContainerRuntimeConfiguration = "some conf"
	cp.Spec.Runtime.Runner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)
		cm := objs[1].(*corev1.ConfigMap)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag, "image tag different")

		// check that restart annotation exist
		_, ok := ds.Annotations[runtimeRestartAnnotation]
		require.True(t, ok, "restart annotation is missing")

		// check cm
		data := cm.Data
		require.Equal(t, "some conf", data["habana_container_runtime"], "config missing runtime field")
	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)
}

// Test if ContainerRuntimeConfigurationPath was put correctly to deamonset
func TestRuntimeReconcileWithCustomConfigPath(t *testing.T) {
	namespace := "ns"
	customPath := "/etc/custom/containerd/config.toml"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Runtime: habanalabsv1.ClusterPolicySpecRuntime{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habana-runtime",
						Tag:        "1.0.0",
					},
				},
				Configuration: habanalabsv1.ClusterPolicySpecRuntimeConfiguration{
					ContainerEngine:                   "containerd",
					ContainerRuntimeConfigurationPath: customPath,
				},
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	r := NewRuntimeReconciler(c, scheme, namespace, IsNotOpenshift)

	config, err := r.getEngineConfiguration(cp)
	require.NoError(t, err)

	require.Equal(t, customPath, config.Path, "custom config path not set correctly in engine configuration")

	// Check first line if is equal to CFG="/host{{ .path }}"
	require.True(
		t,
		strings.HasPrefix(config.InstallationScript,
			fmt.Sprintf(`CFG="/host%s"`, customPath)),
		"custom config path not set correctly in installation script",
	)
}

func TestRuntimeReconcileErrorsOnCreate(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Runtime: habanalabsv1.ClusterPolicySpecRuntime{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habana-runtime",
						Tag:        "1.0.0",
					},
				},
				Configuration: habanalabsv1.ClusterPolicySpecRuntimeConfiguration{
					ContainerEngine: "containerd",
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewRuntimeReconciler(c, scheme, namespace, IsNotOpenshift)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"configmap", &corev1.ConfigMap{}},
		{"daemonset", &v1.DaemonSet{}},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("creating the objects in the cluster fails - %s", tc.name), func(t *testing.T) {
			t.Helper()

			c.CreateError = func(obj client.Object) error {
				if fmt.Sprintf("%T", obj) == fmt.Sprintf("%T", tc.objType) {
					return fmt.Errorf("error error")
				}
				return nil
			}

			defer func() {
				c.CreateError = nil
			}()

			err := r.Reconcile(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestRuntimeReconcileErrorsOnDelete(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Runtime: habanalabsv1.ClusterPolicySpecRuntime{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habana-runtime",
						Tag:        "1.0.0",
					},
				},
				Configuration: habanalabsv1.ClusterPolicySpecRuntimeConfiguration{
					ContainerEngine: "containerd",
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewRuntimeReconciler(c, scheme, namespace, IsNotOpenshift)

	ds, err := r.generateDaemonSet(cp)
	require.NoError(t, err)

	cm, err := r.generateConfigMap(cp)
	require.NoError(t, err)

	serviceAccount := models.ServiceAccount(cp, r.component, namespace)

	objs := []client.Object{
		ds,
		cm,
		serviceAccount,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"daemonset", &v1.DaemonSet{}},
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"configmap", &corev1.ConfigMap{}},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("creating the objects in the cluster fails - %s", tc.name), func(t *testing.T) {
			t.Helper()

			c.DeleteError = func(obj client.Object) error {
				if fmt.Sprintf("%T", obj) == fmt.Sprintf("%T", tc.objType) {
					return fmt.Errorf("error error")
				}
				return nil
			}

			defer func() {
				c.DeleteError = nil
			}()

			err := r.Delete(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestRuntimeReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Runtime: habanalabsv1.ClusterPolicySpecRuntime{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "----",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewRuntimeReconciler(c, scheme, namespace, IsNotOpenshift)

	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
