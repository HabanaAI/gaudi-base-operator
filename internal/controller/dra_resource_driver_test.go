/*
Copyright 2026 Intel Corporation. All Rights Reserved.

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
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestDRAResourceDriverReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			DRAResourceDriver: habanalabsv1.ClusterPolicyDRAResourceDriver{
				ClusterPolicyContainer: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "intel/intel-gaudi-resource-driver",
						Tag:        "v0.6.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)

	r := NewDRAResourceDriverReconciler(c, scheme, namespace, IsOpenshift)
	ds := r.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, r.component, namespace)
	sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, namespace)
	deviceClass := r.generateDeviceClass(cp)
	clusterRole := r.generateClusterRole(cp)
	clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, namespace)
	validatingPolicy := r.generateValidatingAdmissionPolicy(cp)
	validatingBinding := r.generateValidatingAdmissionPolicyBinding(cp)

	objs := []client.Object{
		ds,
		serviceAccount,
		sccRoleBinding,
		deviceClass,
		clusterRole,
		clusterRoleBinding,
		validatingPolicy,
		validatingBinding,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	ds = r.generateDaemonSet(cp)
	serviceAccount = models.ServiceAccount(cp, r.component, r.namespace)
	sccRoleBinding = models.PrivilegedSCCRoleBinding(cp, r.component, namespace)
	deviceClass = r.generateDeviceClass(cp)
	clusterRole = r.generateClusterRole(cp)
	clusterRoleBinding = models.ClusterRoleBinding(cp, r.component, namespace)
	validatingPolicy = r.generateValidatingAdmissionPolicy(cp)
	validatingBinding = r.generateValidatingAdmissionPolicyBinding(cp)

	objs = []client.Object{
		ds,
		serviceAccount,
		sccRoleBinding,
		deviceClass,
		clusterRole,
		clusterRoleBinding,
		validatingPolicy,
		validatingBinding,
	}
	cp.Spec.DRAResourceDriver.Image.Tag = "v0.6.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*v1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "v0.6.1", dsTag)
	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)
}

func TestDRAResourceDriverReconcileErrorsOnCreate(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			DRAResourceDriver: habanalabsv1.ClusterPolicyDRAResourceDriver{
				ClusterPolicyContainer: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "intel/intel-gaudi-resource-driver",
						Tag:        "v0.6.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewDRAResourceDriverReconciler(c, scheme, namespace, IsOpenshift)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"clusterrole", &rbacv1.ClusterRole{}},
		{"clusterrolebinding", &rbacv1.ClusterRoleBinding{}},
		{"deviceclass", &resourcev1.DeviceClass{}},
		{"validatingadmissionpolicy", &admissionregistrationv1.ValidatingAdmissionPolicy{}},
		{"validatingadmissionpolicybinding", &admissionregistrationv1.ValidatingAdmissionPolicyBinding{}},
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

func TestDRAResourceDriverReconcileErrorsOnDelete(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			DRAResourceDriver: habanalabsv1.ClusterPolicyDRAResourceDriver{
				ClusterPolicyContainer: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "intel/intel-gaudi-resource-driver",
						Tag:        "v0.6.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewDRAResourceDriverReconciler(c, scheme, namespace, IsOpenshift)
	ds := r.generateDaemonSet(cp)
	serviceAccount := models.ServiceAccount(cp, r.component, namespace)
	sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, namespace)
	deviceClass := r.generateDeviceClass(cp)
	clusterRole := r.generateClusterRole(cp)
	clusterRoleBinding := models.ClusterRoleBinding(cp, r.component, namespace)
	validatingPolicy := r.generateValidatingAdmissionPolicy(cp)
	validatingBinding := r.generateValidatingAdmissionPolicyBinding(cp)

	objs := []client.Object{
		ds,
		serviceAccount,
		sccRoleBinding,
		deviceClass,
		clusterRole,
		clusterRoleBinding,
		validatingPolicy,
		validatingBinding,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	testCases := []struct {
		name    string
		objType client.Object
	}{
		{"daemonset", &v1.DaemonSet{}},
		{"validatingadmissionpolicybinding", &admissionregistrationv1.ValidatingAdmissionPolicyBinding{}},
		{"validatingadmissionpolicy", &admissionregistrationv1.ValidatingAdmissionPolicy{}},
		{"serviceaccount", &corev1.ServiceAccount{}},
		{"clusterrole", &rbacv1.ClusterRole{}},
		{"clusterrolebinding", &rbacv1.ClusterRoleBinding{}},
		{"deviceclass", &resourcev1.DeviceClass{}},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("deleting the objects in the cluster fails - %s", tc.name), func(t *testing.T) {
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
			require.Error(t, err, "delete succeeded when it shouldn't have")
		})
	}
}

func TestDRAResourceDriverReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			DRAResourceDriver: habanalabsv1.ClusterPolicyDRAResourceDriver{
				ClusterPolicyContainer: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "--aaa---",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewDRAResourceDriverReconciler(c, scheme, namespace, IsNotOpenshift)
	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
