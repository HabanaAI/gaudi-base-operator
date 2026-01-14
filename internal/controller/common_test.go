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
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/stretchr/testify/require"
	kuberr "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Reconciler interface {
	Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error
	Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error
}

// reconcileCreate tests what happens when the cluster is empty and we need to create new objects
func reconcileCreate(ctx context.Context, t *testing.T, r Reconciler, cp *habanalabsv1.ClusterPolicy, client client.WithWatch, objs []client.Object) {
	t.Run("creating the objects in the cluster succeeds", func(t *testing.T) {
		t.Helper()
		// Check that the cluster is empty first
		for _, obj := range objs {
			err := client.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
			require.True(t, kuberr.IsNotFound(err), "non-existent check")
		}

		err := r.Reconcile(ctx, cp)
		require.NoError(t, err, "reconcile failed")

		// Verify that the cluster is not empty
		for _, obj := range objs {
			err := client.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
			require.NoError(t, err, "existence check")
		}
	})
}

// 1. create
// 2. existing and no update required -  do we need it?
// 3. existing and update required
//  1. cluster policy update
//  2. object manual change
//
// reconcileExistingAndUpdate tests what happens when an existing object in the cluster needs an update.
func reconcileExistingAndUpdate(ctx context.Context, t *testing.T, r Reconciler, cp *habanalabsv1.ClusterPolicy, client client.WithWatch, objs []client.Object, checkUpdateFunc func(t *testing.T, objs []client.Object)) {
	t.Run("objects exist in the cluster, but update needed due to a change in the cluster policy", func(t *testing.T) {
		t.Helper()
		// Verify that the cluster is not empty
		for _, obj := range objs {
			err := client.Create(ctx, obj)
			require.NoError(t, err)
		}

		// reconcile with changed cluster policy
		err := r.Reconcile(ctx, cp)
		require.NoError(t, err)

		// Validate object exists
		for _, obj := range objs {
			err := client.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
			require.NoError(t, err)
		}

		// custom check of the objects once to check if they were updated
		checkUpdateFunc(t, objs)
	})
}

// testDelete tests the deletion of all the resources that the reconciler manages.
func testDelete(ctx context.Context, t *testing.T, r Reconciler, cp *habanalabsv1.ClusterPolicy, client client.WithWatch, objs []client.Object) {
	t.Run("test delete objects", func(t *testing.T) {
		t.Helper()

		err := r.Delete(ctx, cp)
		require.NoError(t, err)

		for _, obj := range objs {
			err := client.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
			require.True(t, kuberr.IsNotFound(err), "obj still exist")
		}
	})

	for _, obj := range objs {
		err := client.Get(ctx, types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}, obj)
		require.True(t, kuberr.IsNotFound(err), fmt.Sprintf("obj still exist: %s", obj.GetName()))
	}
}
