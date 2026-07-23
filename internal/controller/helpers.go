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
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	IsOpenshift    = true
	IsNotOpenshift = false
)

// getResources returns the resources from the cp if exist or the default
func getResources(cpResources habanalabsv1.ClusterPolicyContainerLimitsAndRequests, defaultResources resources) resources {
	var resources resources

	resources.limitCpu = cmp.Or(cpResources.Limits.CPU, defaultResources.limitCpu)
	resources.limitMemory = cmp.Or(cpResources.Limits.Memory, defaultResources.limitMemory)
	resources.requestCpu = cmp.Or(cpResources.Requests.CPU, defaultResources.requestCpu)
	resources.requestMemory = cmp.Or(cpResources.Requests.Memory, defaultResources.requestMemory)

	return resources
}

// Return the status of a daemonset
func getDaemonSetStatus(ctx context.Context, client client.Client, obj *appsv1.DaemonSet) (string, error) {
	currentObjKind := &appsv1.DaemonSet{}
	err := client.Get(ctx, types.NamespacedName{Name: obj.GetName(), Namespace: obj.GetNamespace()}, currentObjKind)
	if err != nil {
		if errors.IsNotFound(err) {
			return "Not exists", nil
		}
		return "", err
	}

	currentStatus := currentObjKind.Status
	switch {
	case currentStatus.DesiredNumberScheduled == 0:
		return "Unscheduled", nil
	case currentStatus.CurrentNumberScheduled < currentStatus.DesiredNumberScheduled:
		return "Error", nil
	case currentStatus.NumberReady < currentStatus.DesiredNumberScheduled:
		return "In progress", nil
	default:
		return "Ready", nil
	}
}

func condStatus(cond bool) metav1.ConditionStatus {
	if cond {
		return metav1.ConditionTrue
	} else {
		return metav1.ConditionFalse
	}
}

func updateStatusCondition(ctx context.Context, client client.Client, cp *habanalabsv1.ClusterPolicy, condition metav1.Condition) error {
	nn := types.NamespacedName{Name: cp.GetName(), Namespace: cp.GetNamespace()}
	logger := log.FromContext(ctx).WithValues("component", "status-condition-updater", "name", nn.Name, "namespace", nn.Namespace, "reason", condition.Reason)
	attempt := 0

	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		attempt++
		latest := &habanalabsv1.ClusterPolicy{}
		if err := client.Get(ctx, nn, latest); err != nil {
			return err
		}

		updated := upsertStatusCondition(latest, condition)
		if !updated {
			logger.V(1).Info("Skipping status condition update because condition is unchanged", "attempt", attempt)
			*cp = *latest
			return nil
		}

		if err := client.Status().Update(ctx, latest); err != nil {
			if errors.IsConflict(err) {
				logger.V(1).Info("Conflict while updating status condition, retrying", "attempt", attempt)
			}
			return err
		}

		if attempt > 1 {
			logger.V(1).Info("Status condition update succeeded after retries", "attempt", attempt)
		}
		*cp = *latest
		return nil
	})
}

func upsertStatusCondition(cp *habanalabsv1.ClusterPolicy, condition metav1.Condition) bool {
	// Update the existing condition from the slice if exists
	for i, currentCondition := range cp.Status.Conditions {
		if condition.Reason == currentCondition.Reason {
			// If no update is required do nothing
			if currentCondition.Status == condition.Status && currentCondition.Message == condition.Message {
				return false
			}

			condition.LastTransitionTime = metav1.Now()
			cp.Status.Conditions[i] = condition
			return true
		}
	}

	condition.LastTransitionTime = metav1.Now()
	cp.Status.Conditions = append(cp.Status.Conditions, condition)
	return true
}

func getStatusConditionStatus(cp *habanalabsv1.ClusterPolicy, reason string) bool {
	for _, condition := range cp.Status.Conditions {
		if reason == condition.Reason {
			if condition.Status == "True" {
				return true
			}
			break
		}
	}
	return false
}

func getStatusCondition(cp *habanalabsv1.ClusterPolicy, reason string) *metav1.Condition {
	for i, condition := range cp.Status.Conditions {
		if reason == condition.Reason {
			return &cp.Status.Conditions[i]
		}
	}
	return nil
}

func validateImageInput(img habanalabsv1.ClusterPolicyContainerImage) error {
	if !isRepositoryValid(img.Repository) {
		return fmt.Errorf("image repository is invalid: %s", img.Repository)
	}

	if !isTagValid(img.Tag) {
		return fmt.Errorf("image tag is invalid: %s", img.Tag)
	}

	return nil
}

func isRepositoryValid(repo string) bool {
	if len(repo) == 0 {
		return false
	}

	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 {
		return false
	}

	host := parts[0]
	path := parts[1]

	// If the host contains dots, we consider it to be a hostname/IP
	if strings.Contains(host, ".") {
		// Should start with alphanum, may have dots in between, end with alphanum + optional port
		hostRegex := regexp.MustCompile(`^((([a-zA-Z0-9][a-zA-Z0-9-])*[a-zA-Z0-9])+\.)*[a-zA-Z0-9]+(:\d+)?$`)
		if !hostRegex.MatchString(host) {
			return false
		}
	} else {
		// If there's no host part, the whole repo is considered a path
		path = repo
	}

	parts = strings.Split(path, "/")
	for _, part := range parts {
		if len(part) == 0 {
			return false
		}

		// Each directory should start and end with alphanum.
		pathRegex := regexp.MustCompile(`^[a-zA-Z0-9]+[a-zA-Z0-9-_\.]*[a-zA-Z0-9]+$`)
		if !pathRegex.MatchString(part) {
			return false
		}
	}

	return true
}

func isTagValid(tag string) bool {
	if len(tag) == 0 {
		return false
	}

	tagRegex := regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9._~-]*)[a-zA-Z0-9]$`)

	return tagRegex.MatchString(tag)
}
