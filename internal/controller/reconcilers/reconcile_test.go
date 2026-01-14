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

package reconcilers

import (
	"context"
	"fmt"
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	crclient "sigs.k8s.io/controller-runtime/pkg/client"
)

func TestReconcile(t *testing.T) {
	client, scheme := utils.CreateClientAndScheme()

	r := NewReconciler(client, scheme, "test")
	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ds",
			Namespace: "namespace",
		},
	}

	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: "namespace",
		},
	}

	_ = client.Create(context.Background(), ds)

	ds.Labels = map[string]string{
		"ezra": "T",
	}

	err := r.Reconcile(context.Background(), cp, ds, &appsv1.DaemonSet{})
	require.NoError(t, err)

	// get from the cluster
	var clusterDs appsv1.DaemonSet

	err = client.Get(context.Background(), types.NamespacedName{Name: "ds", Namespace: "namespace"}, &clusterDs)
	require.NoError(t, err)

	require.Equal(t, ds.Labels, clusterDs.Labels)

	err = r.Delete(context.Background(), cp)
	require.NoError(t, err)
}

func TestReconcileErrors(t *testing.T) {
	client, scheme := utils.CreateErrorClientAndScheme()

	r := NewReconciler(client, scheme, "test")
	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ds",
			Namespace: "namespace",
		},
	}

	cp := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-policy",
			Namespace: "namespace",
		},
	}

	_ = client.Create(context.Background(), ds)

	ds.Labels = map[string]string{
		"ezra": "T",
	}

	// Simulate error for Get
	client.GetError = func(key crclient.ObjectKey, obj crclient.Object) error {
		return fmt.Errorf("error error")
	}

	err := r.Reconcile(context.Background(), cp, ds, &appsv1.DaemonSet{})
	require.Error(t, err)

	// Simulate notfound error for Get
	client.GetError = func(key crclient.ObjectKey, obj crclient.Object) error {
		return errors.NewNotFound(appsv1.Resource("daemonset"), "ds")
	}

	err = r.Reconcile(context.Background(), cp, ds, &appsv1.DaemonSet{})
	require.Error(t, err)

	client.GetError = nil

	_ = r.Reconcile(context.Background(), cp, ds, &appsv1.DaemonSet{})

	// Simulate error for Delete
	client.DeleteError = func(obj crclient.Object) error {
		return fmt.Errorf("error error")
	}

	err = r.Delete(context.Background(), cp)
	require.Error(t, err)

	client.DeleteError = nil

	// Not supported
	ss := &appsv1.StatefulSet{}

	err = r.Reconcile(context.Background(), cp, ss, &appsv1.StatefulSet{})
	require.Error(t, err)
}
