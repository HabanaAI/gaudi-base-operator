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

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	kuberr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestFeatureDiscoveryReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habanalabs-feature-discovery",
						Tag:        "1.0.0",
					},
				},
			},
			NodeSelector: map[string]string{
				"key": "value",
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	fdReconciler := NewFeatureDiscoveryReconciler(c, scheme, namespace, IsNotOpenshift)

	ds := fdReconciler.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, fdReconciler.component, namespace)
	clusterRole := models.ClusterRole(cp, fdReconciler.component)
	clusterRoleBinding := models.ClusterRoleBinding(cp, fdReconciler.component, fdReconciler.namespace)

	objs := []client.Object{
		ds,
		serviceAccount,
		clusterRole,
		clusterRoleBinding,
	}

	reconcileCreate(ctx, t, fdReconciler, cp, c, objs)

	// Test delete
	testDelete(ctx, t, fdReconciler, cp, c, objs)

	ds = fdReconciler.generateDaemonSet(cp)
	serviceAccount = models.ServiceAccount(cp, fdReconciler.component, namespace)
	clusterRole = models.ClusterRole(cp, fdReconciler.component)
	clusterRoleBinding = models.ClusterRoleBinding(cp, fdReconciler.component, fdReconciler.namespace)

	objs = []client.Object{
		ds,
		serviceAccount,
		clusterRole,
		clusterRoleBinding,
	}
	cp.Spec.FeatureDiscovery.Runner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)
	}

	reconcileExistingAndUpdate(ctx, t, fdReconciler, cp, c, objs, checkUpdateFunc)
}

func TestFeatureDiscoveryReconcileWithNFD(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habanalabs-feature-discovery",
						Tag:        "1.0.0",
					},
				},
				NFDEnabled: true,
			},
			NodeSelector: map[string]string{
				"key": "value",
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	fdReconciler := NewFeatureDiscoveryReconciler(c, scheme, namespace, IsNotOpenshift)

	ds := fdReconciler.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, fdReconciler.component, namespace)
	clusterRole := models.ClusterRole(cp, fdReconciler.component)
	clusterRoleBinding := models.ClusterRoleBinding(cp, fdReconciler.component, fdReconciler.namespace)

	objs := []client.Object{ds}
	notObjs := []client.Object{serviceAccount, clusterRole, clusterRoleBinding}

	all := []client.Object{ds, serviceAccount, clusterRole, clusterRoleBinding}

	// Check that the cluster is empty first
	for _, obj := range all {
		err := c.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
		require.True(t, kuberr.IsNotFound(err), "non-existent check")
	}

	err := fdReconciler.Reconcile(ctx, cp)
	require.NoError(t, err, "reconcile failed")

	// Verify that the cluster is not empty
	for _, obj := range objs {
		err := c.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
		require.NoError(t, err, "existence check")
	}

	// Verify that the cluster doesn't have non-nfd objects
	for _, obj := range notObjs {
		err := c.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
		require.Error(t, err, "existence check")
	}

	// Test delete
	testDelete(ctx, t, fdReconciler, cp, c, objs)
}

func TestFeatureDiscoveryReconcileErrorsOnCreate(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habanalabs-feature-discovery",
						Tag:        "1.0.0",
					},
				},
			},
			NodeSelector: map[string]string{
				"key": "value",
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	fdReconciler := NewFeatureDiscoveryReconciler(c, scheme, namespace, IsNotOpenshift)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"clusterrole", &rbacv1.ClusterRole{}},
		{"clusterrolebinding", &rbacv1.ClusterRoleBinding{}},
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

			err := fdReconciler.Reconcile(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestFeatureDiscoveryReconcileErrorsOnDelete(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/habanalabs-feature-discovery",
						Tag:        "1.0.0",
					},
				},
			},
			NodeSelector: map[string]string{
				"key": "value",
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	fdReconciler := NewFeatureDiscoveryReconciler(c, scheme, namespace, IsNotOpenshift)

	ds := fdReconciler.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, fdReconciler.component, namespace)
	clusterRole := models.ClusterRole(cp, fdReconciler.component)
	clusterRoleBinding := models.ClusterRoleBinding(cp, fdReconciler.component, fdReconciler.namespace)

	objs := []client.Object{
		ds,
		serviceAccount,
		clusterRole,
		clusterRoleBinding,
	}

	reconcileCreate(ctx, t, fdReconciler, cp, c, objs)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"daemonset", &v1.DaemonSet{}},
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"clusterrole", &rbacv1.ClusterRole{}},
		{"clusterrolebinding", &rbacv1.ClusterRoleBinding{}},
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
				c.CreateError = nil
			}()

			err := fdReconciler.Delete(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestFeatureDiscoveryReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			FeatureDiscovery: habanalabsv1.ClusterPolicyFeatureDiscoverySpec{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "--aaa---",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewFeatureDiscoveryReconciler(c, scheme, namespace, IsNotOpenshift)
	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
