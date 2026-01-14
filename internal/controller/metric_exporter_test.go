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
	"time"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestMetricExporterReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/metric-exporter",
						Tag:        "1.0.0",
					},
				},

				Port:     1234,
				Interval: 30 * time.Second,
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	r := NewMetricExporterReconciler(c, scheme, namespace, IsNotOpenshift)
	ds := r.generateDaemonSet(cp)
	// serviceMonitor := r.generateServiceMonitor(cp)
	service := r.generateService(cp)

	objs := []client.Object{
		ds,
		// serviceMonitor,
		service,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	ds = r.generateDaemonSet(cp)
	objs = []client.Object{
		ds,
	}

	cp.Spec.MetricExporter.Runner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)

	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)

	// check that the daemon set labels and the service monitor labels are matching

	// for label, value := range serviceMonitor.Spec.Selector.MatchLabels {

	// 	if _, ok := ds.Labels[label]; !ok {
	// 		require.Fail(t, "not all the labels in the selector of the service monitor are in the labels of the daemon set: %s", label)
	// 	}

	// 	require.Equal(t, value, ds.Labels[label])
	// }

}

func TestMetricExporterReconcileOpenShift(t *testing.T) {
	ctx := context.Background()

	namespace := "habana-ai-operator"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/metric-exporter",
						Tag:        "1.0.0",
					},
				},

				Port:     1234,
				Interval: 30 * time.Second,
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	r := NewMetricExporterReconciler(c, scheme, namespace, IsOpenshift)
	ds := r.generateDaemonSet(cp)
	role := models.ServiceAccount(cp, r.component, namespace)
	roleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, namespace)
	service := r.generateService(cp)

	objs := []client.Object{
		ds,
		role,
		roleBinding,
		service,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	ds = r.generateDaemonSet(cp)
	objs = []client.Object{
		ds,
	}

	cp.Spec.MetricExporter.Runner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)

	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)
}

func TestMetricExporterReconcileErrorsOnCreate(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/metric-exporter",
						Tag:        "1.0.0",
					},
				},

				Port:     1234,
				Interval: 30 * time.Second,
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewMetricExporterReconciler(c, scheme, namespace, IsNotOpenshift)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"service", &corev1.Service{}},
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

func TestMetricExporterReconcileErrorsOnDelete(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
				Runner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/metric-exporter",
						Tag:        "1.0.0",
					},
				},

				Port:     1234,
				Interval: 30 * time.Second,
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewMetricExporterReconciler(c, scheme, namespace, IsNotOpenshift)
	ds := r.generateDaemonSet(cp)
	service := r.generateService(cp)

	objs := []client.Object{
		ds,
		service,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"daemonset", &v1.DaemonSet{}},
		{"service", &corev1.Service{}},
		{"serviceaccount", &corev1.ServiceAccount{}},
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

			err := r.Delete(ctx, cp)
			require.Error(t, err, "reconcile succeeded when it shouldn't have")
		})
	}
}

func TestMetricExporterReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			MetricExporter: habanalabsv1.ClusterPolicySpecMetricExporter{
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

	r := NewMetricExporterReconciler(c, scheme, namespace, IsNotOpenshift)
	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
