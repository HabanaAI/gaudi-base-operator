/*
Copyright 2024-2026 Intel Corporation. All Rights Reserved.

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

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	resourcev1 "k8s.io/api/resource/v1"
	errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

type Reconciler struct {
	client    client.Client
	scheme    *runtime.Scheme
	component string
}

const (
	ComponentReady = "Ready"
)

func NewReconciler(client client.Client, scheme *runtime.Scheme, component string) *Reconciler {
	return &Reconciler{
		client:    client,
		scheme:    scheme,
		component: component,
	}
}

// TODO: add description
func (r *Reconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy, desiredObj client.Object, currentObjKind client.Object) error {
	logger := log.FromContext(ctx)

	// Get object from the cluster
	err := r.client.Get(ctx, types.NamespacedName{Name: desiredObj.GetName(), Namespace: desiredObj.GetNamespace()}, currentObjKind)
	if err != nil {
		if !errors.IsNotFound(err) {
			return fmt.Errorf("get: %w", err)
		}

		// set the name and namespace
		currentObjKind.SetName(desiredObj.GetName())
		currentObjKind.SetNamespace(desiredObj.GetNamespace())

	}

	// Update the object
	res, err := controllerutil.CreateOrPatch(ctx,
		r.client,
		currentObjKind,
		func() error {
			// Copy type's specific fields
			switch v := desiredObj.(type) {

			case *appsv1.DaemonSet:
				currentObjKind.(*appsv1.DaemonSet).Spec = v.Spec

			case *corev1.ConfigMap:
				currentObjKind.(*corev1.ConfigMap).Data = v.Data

			case *corev1.ServiceAccount:

			case *corev1.Service:
				currentObjKind.(*corev1.Service).Spec = v.Spec

			case *resourcev1.DeviceClass:
				currentObjKind.(*resourcev1.DeviceClass).Spec = v.Spec

			case *rbacv1.ClusterRole:
				currentObjKind.(*rbacv1.ClusterRole).Rules = v.Rules

			case *rbacv1.ClusterRoleBinding:
				currentObjKind.(*rbacv1.ClusterRoleBinding).Subjects = v.Subjects
				currentObjKind.(*rbacv1.ClusterRoleBinding).RoleRef = v.RoleRef

			case *rbacv1.Role:
				currentObjKind.(*rbacv1.Role).Rules = v.Rules

			case *rbacv1.RoleBinding:
				currentObjKind.(*rbacv1.RoleBinding).Subjects = v.Subjects
				currentObjKind.(*rbacv1.RoleBinding).RoleRef = v.RoleRef

			case *admissionregistrationv1.ValidatingAdmissionPolicy:
				currentObjKind.(*admissionregistrationv1.ValidatingAdmissionPolicy).Spec = v.Spec

			case *admissionregistrationv1.ValidatingAdmissionPolicyBinding:
				currentObjKind.(*admissionregistrationv1.ValidatingAdmissionPolicyBinding).Spec = v.Spec

			default:
				return fmt.Errorf("unknown type: %T", v)
			}

			currentObjKind.SetLabels(desiredObj.GetLabels())
			currentObjKind.SetAnnotations(desiredObj.GetAnnotations())

			// TODO: this might affect the default kubernetes behavior in the long run
			return ctrl.SetControllerReference(cp, currentObjKind, r.scheme)
		})
	if err != nil {
		return fmt.Errorf("create or patch: %w", err)
	}

	logger.Info("Reconciled Resource", "resource", desiredObj.GetName(), "result", res)
	return nil
}

func (r *Reconciler) Delete(ctx context.Context, obj client.Object) error {
	logger := log.FromContext(ctx)

	err := r.client.Delete(ctx, obj)
	if err != nil && !errors.IsNotFound(err) {
		return err
	}

	logger.Info("Deleted resource", "resource", obj.GetName())
	return nil
}
