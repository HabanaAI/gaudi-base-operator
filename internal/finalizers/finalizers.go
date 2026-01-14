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

package finalizers

import (
	"context"
	"fmt"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	ClusterPolicyDeletionFinalizer = "cluster-policy-deletion-finalizer"
)

type Finalizer struct {
	client client.Client
}

func NewFinalizer(client client.Client) *Finalizer {
	return &Finalizer{client: client}
}

func (f *Finalizer) Add(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	if !f.Contains(cp) {
		controllerutil.AddFinalizer(cp, ClusterPolicyDeletionFinalizer)
		if err := f.client.Update(ctx, cp); err != nil {
			return fmt.Errorf("failed to add deletion finalizer for %s: %w", cp.Name, err)
		}
	}
	return nil
}

func (f *Finalizer) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	if f.Contains(cp) {
		controllerutil.RemoveFinalizer(cp, ClusterPolicyDeletionFinalizer)
		if err := f.client.Update(ctx, cp); err != nil {
			return fmt.Errorf("failed to remove deletion finalizer for %s: %w", cp.Name, err)
		}
	}
	return nil
}

func (f *Finalizer) Contains(cp *habanalabsv1.ClusterPolicy) bool {
	return controllerutil.ContainsFinalizer(cp, ClusterPolicyDeletionFinalizer)
}
