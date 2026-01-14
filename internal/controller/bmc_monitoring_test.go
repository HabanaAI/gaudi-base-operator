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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestBmcMonitoringReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			BmcMonitoring: habanalabsv1.ClusterPolicyContainer{
				Image: habanalabsv1.ClusterPolicyContainerImage{
					Repository: "vault.habana.ai/bmc-monitoring",
					Tag:        "1.0.0",
				},
			},
		},
	}

	// configurationConfigMap := &corev1.ConfigMap{
	// 	ObjectMeta: metav1.ObjectMeta{
	// 		Name:      bmcMonitoringConfigurationConfigMapName,
	// 		Namespace: namespace,
	// 	},
	// }

	c, scheme := utils.CreateClientAndScheme(cp)

	bm := NewBmcMonitoringReconciler(c, scheme, namespace)
	cm := models.ConfigMap(cp, bm.component, bm.namespace)
	err := c.Create(context.TODO(), cm)
	if err != nil {
		t.Fatal(err)
	}

	ds := bm.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, bm.component, namespace)
	service := bm.generateService(cp)
	clusterRole := bm.generateClusterRole(cp)
	clusterRoleBinding := models.ClusterRoleBinding(cp, bm.component, bm.namespace)
	objs := []client.Object{
		ds,
		serviceAccount,
		service,
		clusterRole,
		clusterRoleBinding,
	}

	reconcileCreate(ctx, t, bm, cp, c, objs)

	// Test delete
	testDelete(ctx, t, bm, cp, c, objs)

	ds = bm.generateDaemonSet(cp)
	serviceAccount = models.ServiceAccount(cp, bm.component, namespace)
	service = bm.generateService(cp)
	clusterRole = bm.generateClusterRole(cp)
	clusterRoleBinding = models.ClusterRoleBinding(cp, bm.component, bm.namespace)
	objs = []client.Object{
		ds,
		serviceAccount,
		service,
		clusterRole,
		clusterRoleBinding,
	}

	// Change cp
	cp.Spec.BmcMonitoring.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)
	}

	reconcileExistingAndUpdate(ctx, t, bm, cp, c, objs, checkUpdateFunc)
}

func TestBmcMonitoringReconcileErrorsOnCreate(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			BmcMonitoring: habanalabsv1.ClusterPolicyContainer{
				Image: habanalabsv1.ClusterPolicyContainerImage{
					Repository: "vault.habana.ai/bmc-monitoring",
					Tag:        "1.0.0",
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	bm := NewBmcMonitoringReconciler(c, scheme, namespace)
	cm := models.ConfigMap(cp, bm.component, bm.namespace)
	err := c.Create(ctx, cm)
	if err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"clusterrole", &rbacv1.ClusterRole{}},
		{"clusterrolebinding", &rbacv1.ClusterRoleBinding{}},
		{"daemonset", &v1.DaemonSet{}},
		{"service", &corev1.Service{}},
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

			err := bm.Reconcile(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestBmcMonitoringReconcileErrorsOnDelete(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			BmcMonitoring: habanalabsv1.ClusterPolicyContainer{
				Image: habanalabsv1.ClusterPolicyContainerImage{
					Repository: "vault.habana.ai/bmc-monitoring",
					Tag:        "1.0.0",
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	bm := NewBmcMonitoringReconciler(c, scheme, namespace)
	cm := models.ConfigMap(cp, bm.component, bm.namespace)
	err := c.Create(context.TODO(), cm)
	if err != nil {
		t.Fatal(err)
	}

	ds := bm.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, bm.component, namespace)
	service := bm.generateService(cp)
	clusterRole := bm.generateClusterRole(cp)
	clusterRoleBinding := models.ClusterRoleBinding(cp, bm.component, bm.namespace)
	objs := []client.Object{
		ds,
		serviceAccount,
		service,
		clusterRole,
		clusterRoleBinding,
	}

	reconcileCreate(ctx, t, bm, cp, c, objs)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"daemonset", &v1.DaemonSet{}},
		{"service", &corev1.Service{}},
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

			err := bm.Delete(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestBMCMonitorReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			BmcMonitoring: habanalabsv1.ClusterPolicyContainer{
				Image: habanalabsv1.ClusterPolicyContainerImage{
					Repository: "--aaa---",
					Tag:        "1.0.0",
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewBmcMonitoringReconciler(c, scheme, namespace)
	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
