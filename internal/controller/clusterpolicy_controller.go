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

package controller

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/finalizers"
	"github.com/go-logr/logr"
	rbacv1 "k8s.io/api/rbac/v1"
)

const (
	clusterPolicyAvailableConditionName = "ChildResourcesExists"
	clusterPolicyReadyConditionName     = "ChildResourcesReady"

	operatorDefaultNamespace         = "habana-ai-operator"
	ocpNamespaceMonitoringLabelKey   = "openshift.io/cluster-monitoring"
	ocpNamespaceMonitoringLabelValue = "true"
)

// ClusterPolicyReconciler reconciles a ClusterPolicy object
type ClusterPolicyReconciler struct {
	client.Client

	IsOpenshift       bool
	OperatorNamespace string

	Scheme                 *runtime.Scheme
	MetricExporter         *MetricExporterReconciler
	Finalizer              *finalizers.Finalizer
	DriverReconciler       *DriverReconciler
	DevicePluginReconciler *DevicePluginReconciler
	DRAResourceDriver      *DRAResourceDriverReconciler
	RuntimeReconciler      *RuntimeReconciler
	FeatureDiscovery       *FeatureDiscoveryReconciler
	BmcMonitoring          *BmcMonitoringReconciler
}

//+kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=endpoints,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;update;patch
//+kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch;update;patch
//+kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=serviceaccounts,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="admissionregistration.k8s.io",resources=validatingadmissionpolicies,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="admissionregistration.k8s.io",resources=validatingadmissionpolicybindings,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="apps",resources=daemonsets,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="image.openshift.io",resources=imagestreams,verbs=get;list;watch
//+kubebuilder:rbac:groups="rbac.authorization.k8s.io",resources=clusterrolebindings,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="rbac.authorization.k8s.io",resources=clusterroles,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="rbac.authorization.k8s.io",resources=rolebindings,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="rbac.authorization.k8s.io",resources=roles,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="resource.k8s.io",resources=deviceclasses,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="resource.k8s.io",resources=resourceclaims,verbs=get
//+kubebuilder:rbac:groups="resource.k8s.io",resources=resourceslices,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="security.openshift.io",resources=securitycontextconstraints,resourceNames=privileged,verbs=use
//+kubebuilder:rbac:groups=config.openshift.io,resources=proxies,verbs=get;list;watch
//+kubebuilder:rbac:groups=habanalabs.habana.ai,resources=clusterpolicies,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=habanalabs.habana.ai,resources=clusterpolicies/finalizers,verbs=update
//+kubebuilder:rbac:groups=habanalabs.habana.ai,resources=clusterpolicies/status,verbs=get;update;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the ClusterPolicy object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.17.2/pkg/reconcile
func (r *ClusterPolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if r.IsOpenshift {
		err := r.ocpConfigureNamespaceMonitoring(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}
	}

	logger := log.FromContext(ctx).WithValues("component", "cluster-policy")

	var clusterPolicy habanalabsv1.ClusterPolicy
	err := r.Get(ctx, req.NamespacedName, &clusterPolicy)
	if err != nil {
		if errors.IsNotFound(err) {
			logger.Info("ClusterPolicy resource not found", "name", req.NamespacedName)
			return ctrl.Result{}, nil
		}
		logger.Error(err, "getting ClusterPolicy", "resource", clusterPolicy.Name)
		return ctrl.Result{}, err
	}

	if !clusterPolicy.ObjectMeta.DeletionTimestamp.IsZero() {
		if err := r.Delete(ctx, &clusterPolicy, &logger); err != nil {
			if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
				Type:    "Available",
				Status:  metav1.ConditionFalse,
				Reason:  clusterPolicyAvailableConditionName,
				Message: "All or part of the child resources failed to be deleted",
			}); err2 != nil {
				logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name, "operation", "delete")
			}
			logger.Error(err, "deleting ClusterPolicy", "resource", clusterPolicy.Name)
			return ctrl.Result{}, fmt.Errorf("deleting ClusterPolicy resources: %w", err)
		}
		return ctrl.Result{}, nil
	}

	// If first reconciliation set cluster policy as not ready
	if len(clusterPolicy.Status.Conditions) == 0 {
		if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
			Type:    "Available",
			Status:  metav1.ConditionFalse,
			Reason:  clusterPolicyAvailableConditionName,
			Message: "All child resources were reconciled",
		}); err2 != nil {
			logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name, "operation", "init")
		}
		if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
			Type:    "Ready",
			Status:  metav1.ConditionFalse,
			Reason:  clusterPolicyAvailableConditionName,
			Message: "All child resources are ready",
		}); err2 != nil {
			logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name, "operation", "init")
		}
	}

	if err := r.ResourcesReconcilers(ctx, &clusterPolicy, &logger); err != nil {
		if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
			Type:    "Available",
			Status:  metav1.ConditionFalse,
			Reason:  clusterPolicyAvailableConditionName,
			Message: "All or part of the child resources failed to be reconciled",
		}); err2 != nil {
			logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name, "operation", "reconcile")
		}
		logger.Error(err, "reconciling ClusterPolicy", "resource", clusterPolicy.Name)
		return ctrl.Result{}, fmt.Errorf("reconciling ClusterPolicy resources: %w", err)
	}

	// Update Available and Ready conditions: available=sub-resources created, ready=sub-resources ready
	if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
		Type:    "Available",
		Status:  metav1.ConditionTrue,
		Reason:  clusterPolicyAvailableConditionName,
		Message: "All child resources were reconciled",
	}); err2 != nil {
		logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name)
	}

	ready := true
	for _, condition := range clusterPolicy.Status.Conditions {
		if condition.Reason != clusterPolicyReadyConditionName && !getStatusConditionStatus(&clusterPolicy, condition.Reason) {
			ready = false
		}
	}
	if err2 := updateStatusCondition(ctx, r.Client, &clusterPolicy, metav1.Condition{
		Type:    "Ready",
		Status:  condStatus(ready),
		Reason:  clusterPolicyReadyConditionName,
		Message: "All child resources are ready",
	}); err2 != nil {
		logger.Error(err2, "updating status condition", "resource", clusterPolicy.Name)
	}

	logger.Info("Successfully reconciled ClusterPolicy", "resource", clusterPolicy.Name)
	return ctrl.Result{}, nil
}

// Delete all the operator's sub resources
func (r *ClusterPolicyReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy, logger *logr.Logger) error {
	// TODO: use error.join to allow deletion of other resources in case of failure
	if err := r.RuntimeReconciler.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting runtime: %w", err)
	}
	if err := r.DevicePluginReconciler.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting device plugin: %w", err)
	}
	if err := r.DRAResourceDriver.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting DRA resource driver: %w", err)
	}
	if err := r.DriverReconciler.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting driver: %w", err)
	}
	if err := r.MetricExporter.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting metric exporter: %w", err)
	}
	if err := r.FeatureDiscovery.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting feature discovery: %w", err)
	}
	if err := r.BmcMonitoring.Delete(ctx, cp); err != nil {
		return fmt.Errorf("deleting bmc monitoring: %w", err)
	}
	// if err := r.Finalizer.Delete(ctx, cp); err != nil {
	// 	return err
	// }

	logger.Info("Successfully deleted ClusterPolicy", "resource", cp.Name)
	return nil
}

// Reconcile all the operator's sub resources
func (r *ClusterPolicyReconciler) ResourcesReconcilers(ctx context.Context, cp *habanalabsv1.ClusterPolicy, logger *logr.Logger) error {
	// TODO: use error.join to allow deletion of other resources in case of failure.
	// TODO: use errors join, to not fail on deletion
	// TODO: use errgroup

	// if err := r.Finalizer.Add(ctx, cp); err != nil {
	// 	return err
	// }
	if err := r.DriverReconciler.Reconcile(ctx, cp); err != nil {
		r.updateConditionFalse(ctx, cp, driverReadyConditionName, err.Error())
		return fmt.Errorf("reconciling driver: %w", err)
	}
	mode := cp.Spec.AcceleratorAllocationMode
	if mode == "" {
		mode = habanalabsv1.AcceleratorAllocationModeDevicePlugin
	}

	switch mode {
	case habanalabsv1.AcceleratorAllocationModeDevicePlugin:
		if err := r.reconcileAllocationMode(ctx, cp,
			"dra-resource-driver",
			r.DRAResourceDriver.Delete,
			draResourceDriverReadyConditionName,
		); err != nil {
			return err
		}
		if err := r.DevicePluginReconciler.Reconcile(ctx, cp); err != nil {
			r.updateConditionFalse(ctx, cp, devicePluginReadyConditionName, err.Error())
			return fmt.Errorf("reconciling device plugin: %w", err)
		}

	case habanalabsv1.AcceleratorAllocationModeDRA:
		if err := r.reconcileAllocationMode(ctx, cp,
			"device-plugin",
			r.DevicePluginReconciler.Delete,
			devicePluginReadyConditionName,
		); err != nil {
			return err
		}
		if err := r.DRAResourceDriver.Reconcile(ctx, cp); err != nil {
			r.updateConditionFalse(ctx, cp, draResourceDriverReadyConditionName, err.Error())
			return fmt.Errorf("reconciling DRA resource driver: %w", err)
		}

	default:
		return fmt.Errorf("unsupported accelerator_allocation_mode: %q", mode)
	}
	if err := r.RuntimeReconciler.Reconcile(ctx, cp); err != nil {
		r.updateConditionFalse(ctx, cp, runtimeReadyConditionName, err.Error())
		return fmt.Errorf("reconciling runtime: %w", err)
	}
	if err := r.MetricExporter.Reconcile(ctx, cp); err != nil {
		r.updateConditionFalse(ctx, cp, metricExporterReadyConditionName, err.Error())
		return fmt.Errorf("reconciling metric exporter: %w", err)
	}
	if err := r.FeatureDiscovery.Reconcile(ctx, cp); err != nil {
		r.updateConditionFalse(ctx, cp, featureDiscoveryReadyConditionName, err.Error())
		return fmt.Errorf("reconciling feature discovery: %w", err)
	}
	if err := r.BmcMonitoring.Reconcile(ctx, cp); err != nil {
		r.updateConditionFalse(ctx, cp, bmcMonitoringReadyConditionName, err.Error())
		return fmt.Errorf("reconciling bmc monitoring: %w", err)
	}

	return nil
}

func (r *ClusterPolicyReconciler) reconcileAllocationMode(
	ctx context.Context,
	cp *habanalabsv1.ClusterPolicy,
	disabledComponentName string,
	disableDelete func(context.Context, *habanalabsv1.ClusterPolicy) error,
	disableConditionName string,
) error {
	disabledComponentDeployed, err := r.componentDaemonSetExists(ctx, cp, disabledComponentName)
	if err != nil {
		return fmt.Errorf("checking %s deployment: %w", disabledComponentName, err)
	}

	if disabledComponentDeployed {
		// Delete will set the condition to True with a disabled-mode message
		if err := disableDelete(ctx, cp); err != nil {
			r.updateConditionFalse(ctx, cp, disableConditionName, err.Error())
			return fmt.Errorf("deleting %s while switching accelerator allocation mode: %w", disabledComponentName, err)
		}
	} else {
		// Component was not deployed, so set the condition to True explicitly
		message := fmt.Sprintf("Disabled by accelerator allocation mode: %s not deployed", disabledComponentName)
		if err := updateStatusCondition(ctx, r.Client, cp, metav1.Condition{
			Type:    disableConditionName,
			Status:  metav1.ConditionTrue,
			Reason:  disableConditionName,
			Message: message,
		}); err != nil {
			return fmt.Errorf("updating %s status: %w", disabledComponentName, err)
		}
	}

	return nil
}

func (r *ClusterPolicyReconciler) componentDaemonSetExists(ctx context.Context, cp *habanalabsv1.ClusterPolicy, component string) (bool, error) {
	// DaemonSet name follows the convention "<clusterPolicyName>-<component>-ds"
	dsName := fmt.Sprintf("%s-%s-ds", cp.Name, component)

	var ds appsv1.DaemonSet
	err := r.Client.Get(ctx, types.NamespacedName{
		Namespace: r.OperatorNamespace,
		Name:      dsName,
	}, &ds)
	if err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

func (r *ClusterPolicyReconciler) updateConditionFalse(ctx context.Context, cp *habanalabsv1.ClusterPolicy, condName, msg string) {
	err := updateStatusCondition(ctx, r.Client, cp, metav1.Condition{
		Type:               condName,
		Status:             metav1.ConditionFalse,
		Reason:             condName,
		LastTransitionTime: metav1.Now(),
		Message:            msg,
	})
	if err != nil {
		log.Log.Error(err, "updating status condition")
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *ClusterPolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// TODO: do we need it? will we get events on objects that are not managed by us?
	return ctrl.NewControllerManagedBy(mgr).
		For(&habanalabsv1.ClusterPolicy{}).
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, o client.Object) []reconcile.Request {
			var requests []ctrl.Request
			var clusterPolicies habanalabsv1.ClusterPolicyList
			err := r.Client.List(ctx, &clusterPolicies)
			if err != nil {
				return nil
			}
			for _, clusterPolicy := range clusterPolicies.Items {
				requests = append(requests, reconcile.Request{
					NamespacedName: client.ObjectKey{
						Name:      clusterPolicy.Name,
						Namespace: clusterPolicy.Namespace,
					},
				})
			}
			return requests
		})).
		Owns(&appsv1.DaemonSet{}).
		Owns(&corev1.ServiceAccount{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&corev1.Service{}).
		Owns(&rbacv1.Role{}).
		Owns(&rbacv1.RoleBinding{}).
		Owns(&rbacv1.ClusterRole{}).
		Owns(&rbacv1.ClusterRoleBinding{}).
		Complete(r)
}

func (r *ClusterPolicyReconciler) ocpConfigureNamespaceMonitoring(ctx context.Context) error {
	logger := log.FromContext(ctx).WithValues("component", "namespace-monitoring")
	logger.Info("Starting operator namespace monitoring configuration",
		"operatorNamespace", r.OperatorNamespace)

	if r.OperatorNamespace != operatorDefaultNamespace {
		// Following OpenShift/Prometheus best practices, operator
		// should be installed in a dedicated namespace. If the operator
		// is not installed in the default namespace, we skip the namespace
		// monitoring verification.
		logger.Info("Operator is not installed in the default namespace, skipping namespace monitoring verification",
			"operatorNamespace", r.OperatorNamespace)
		return nil
	}

	logger.Info("Checking if OpenShift monitoring is enabled on operator namespace")
	ns := &corev1.Namespace{}
	opts := client.ObjectKey{Name: r.OperatorNamespace}
	if err := r.Get(ctx, opts, ns); err != nil {
		return fmt.Errorf("ERROR: could not get Namespace %s from client: %v", r.OperatorNamespace, err)
	}

	if val, ok := ns.ObjectMeta.Labels[ocpNamespaceMonitoringLabelKey]; ok {
		if val == ocpNamespaceMonitoringLabelValue {
			logger.Info("OpenShift monitoring is enabled on operator namespace")
		} else {
			logger.Info("WARNING: OpenShift monitoring currently disabled on user request")
		}

		return nil
	}

	logger.Info("Enabling OpenShift monitoring on operator namespace")
	patch := client.MergeFrom(ns.DeepCopy())
	ns.ObjectMeta.Labels[ocpNamespaceMonitoringLabelKey] = ocpNamespaceMonitoringLabelValue
	if err := r.Patch(ctx, ns, patch); err != nil {
		return fmt.Errorf("unable to label namespace %s for operator monitoring, err %v",
			r.OperatorNamespace, err)
	}

	return nil
}
