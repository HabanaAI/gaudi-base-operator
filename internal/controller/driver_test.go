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
	"strings"
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	ocpapiconfigv1 "github.com/openshift/api/config/v1"
	ocpimagev1 "github.com/openshift/api/image/v1"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestDriverReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Driver: habanalabsv1.ClusterPolicySpecDriver{
				DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
					OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
						"ubuntu_22.04": {
							Repository: "vault.habana.ai/gaudi-docker",
							Tag:        "1.0.0",
						},
					},
				},
				DriverRunner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/driver-runner",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp)
	err := utils.AddNodeForKubernetesClient(c, "node1", 8, "ubuntu_22.04")
	require.NoError(t, err)
	r := NewDriverReconciler(c, scheme, namespace, IsNotOpenshift)
	ds, err := r.generateDaemonSet(ctx, cp, "ubuntu_22.04", "")
	require.NoError(t, err)
	serviceAccount := models.ServiceAccount(cp, r.component, namespace)

	objs := []client.Object{
		ds,
		serviceAccount,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	ds, err = r.generateDaemonSet(ctx, cp, "ubuntu_22.04", "")
	require.NoError(t, err)
	serviceAccount = models.ServiceAccount(cp, r.component, namespace)
	objs = []client.Object{
		ds,
		serviceAccount,
	}

	cp.Spec.Driver.DriverRunner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*appsv1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)
	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)
}

func TestOpenshiftDriverReconcile(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cluster-policy",
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Driver: habanalabsv1.ClusterPolicySpecDriver{
				DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
					OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
						"rhel_9.2": {
							Repository: "vault.habana.ai/gaudi-docker",
							Tag:        "1.0.0",
						},
					},
					RepoServer:       "repo-server.test.domain",
					RepoPath:         "path/to/repo",
					MlnxOfedRepoPath: "path/to/ofed",
					MlnxOfedVersion:  "ofed.version",
					Hugepages:        7777,
					ExternalPorts:    true,
				},
				DriverRunner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "vault.habana.ai/driver-runner",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	imageStream := &ocpimagev1.ImageStream{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "driver-toolkit",
			Namespace: "openshift",
		},
		Spec: ocpimagev1.ImageStreamSpec{
			Tags: []ocpimagev1.TagReference{
				{
					Name: "1-2",
					From: &corev1.ObjectReference{
						Name: "driver-loader-dtk:1-2",
					},
				},
			},
		},
	}
	proxy := &ocpapiconfigv1.Proxy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster",
			Namespace: "openshift",
		},
		Spec: ocpapiconfigv1.ProxySpec{
			HTTPProxy:  "http://proxy.example.com:80",
			HTTPSProxy: "https://proxy.example.com:443",
			NoProxy:    "xyz.com",
		},
	}

	c, scheme := utils.CreateClientAndScheme(cp, imageStream, proxy)
	err := utils.AddNodeForKubernetesClient(c, "node1", 8, "rhel_9.2", "1-2")
	require.NoError(t, err)
	r := NewDriverReconciler(c, scheme, namespace, IsOpenshift)
	ds, err := r.generateDaemonSet(ctx, cp, "rhel_9.2", "1-2")
	require.NoError(t, err)
	serviceAccount := models.ServiceAccount(cp, r.component, namespace)

	objs := []client.Object{
		ds,
		serviceAccount,
	}

	reconcileCreate(ctx, t, r, cp, c, objs)

	// Test delete
	testDelete(ctx, t, r, cp, c, objs)

	ds, err = r.generateDaemonSet(ctx, cp, "rhel_9.2", "1-2")
	require.NoError(t, err)
	serviceAccount = models.ServiceAccount(cp, r.component, namespace)
	objs = []client.Object{
		ds,
		serviceAccount,
	}

	cp.Spec.Driver.DriverRunner.Image.Tag = "1.0.1"

	checkUpdateFunc := func(t *testing.T, objs []client.Object) {
		ds := objs[0].(*appsv1.DaemonSet)

		dsImage := ds.Spec.Template.Spec.Containers[0].Image
		dsTag := strings.Split(dsImage, ":")[1]
		require.Equal(t, "1.0.1", dsTag)
	}

	reconcileExistingAndUpdate(ctx, t, r, cp, c, objs, checkUpdateFunc)
}

func TestDriverReconcileErrorsInputVal(t *testing.T) {
	ctx := context.Background()

	namespace := "ns"
	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: namespace,
		},
		Spec: habanalabsv1.ClusterPolicySpec{
			Driver: habanalabsv1.ClusterPolicySpecDriver{
				DriverRunner: habanalabsv1.ClusterPolicyContainer{
					Image: habanalabsv1.ClusterPolicyContainerImage{
						Repository: "--aaa---",
						Tag:        "1.0.0",
					},
				},
			},
		},
	}

	c, scheme := utils.CreateErrorClientAndScheme(cp)

	r := NewDriverReconciler(c, scheme, namespace, IsNotOpenshift)
	err := r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")

	cp.Spec.Driver.DriverRunner.Image.Repository = "repository/driver"
	cp.Spec.Driver.DriverLoader.OSDistroTypes = map[string]habanalabsv1.ClusterPolicyOSDistroType{
		"ubuntu_22.04": {
			Repository: "--aaa---",
			Tag:        "1.0.0",
		},
	}

	err = r.Reconcile(ctx, cp)
	require.Error(t, err, "reconcile succeeded with an invalid repository")
}
