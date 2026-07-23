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
	"reflect"
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestGetResources(t *testing.T) {
	type args struct {
		cpResources      habanalabsv1.ClusterPolicyContainerLimitsAndRequests
		defaultResources resources
	}

	defaultResource := resources{
		limitCpu:      intstr.FromString("20m"),
		limitMemory:   "64Mi",
		requestCpu:    intstr.FromString("10m"),
		requestMemory: "32Mi",
	}

	tests := []struct {
		name string
		args args
		want resources
	}{
		{
			name: "cp values exist",
			args: args{
				cpResources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
					Limits: habanalabsv1.ClusterPolicyContainerResources{
						CPU:    intstr.FromInt(2),
						Memory: "4Mi",
					},
					Requests: habanalabsv1.ClusterPolicyContainerResources{
						CPU:    intstr.FromInt(1),
						Memory: "2Mi",
					},
				},
				defaultResources: defaultResource,
			},
			want: resources{
				limitCpu:      intstr.FromInt(2),
				limitMemory:   "4Mi",
				requestCpu:    intstr.FromInt(1),
				requestMemory: "2Mi",
			},
		},
		{
			name: "cp values doesn't exist, should return default",
			args: args{
				cpResources:      habanalabsv1.ClusterPolicyContainerLimitsAndRequests{},
				defaultResources: defaultResource,
			},
			want: defaultResource,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getResources(tt.args.cpResources, tt.args.defaultResources); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("getResources() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDaemonGetStatus(t *testing.T) {
	tests := []struct {
		name            string
		daemonSet       appsv1.DaemonSet
		createDaemonSet bool
		want            string
	}{
		{
			name: "daemonset is ready",
			daemonSet: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: "ns",
				},
				Status: appsv1.DaemonSetStatus{
					CurrentNumberScheduled: 1,
					DesiredNumberScheduled: 1,
					NumberReady:            1,
				},
			},
			want:            "Ready",
			createDaemonSet: true,
		},
		{
			name: "daemonset is in progress",
			daemonSet: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: "ns",
				},
				Status: appsv1.DaemonSetStatus{
					CurrentNumberScheduled: 1,
					DesiredNumberScheduled: 1,
					NumberReady:            0,
				},
			},
			want:            "In progress",
			createDaemonSet: true,
		},
		{
			name: "daemonset is errored",
			daemonSet: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: "ns",
				},
				Status: appsv1.DaemonSetStatus{
					CurrentNumberScheduled: 0,
					DesiredNumberScheduled: 1,
					NumberReady:            0,
				},
			},
			want:            "Error",
			createDaemonSet: true,
		},
		{
			name: "daemonset is unscheduled",
			daemonSet: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: "ns",
				},
				Status: appsv1.DaemonSetStatus{
					CurrentNumberScheduled: 0,
					DesiredNumberScheduled: 0,
					NumberReady:            0,
				},
			},
			want:            "Unscheduled",
			createDaemonSet: true,
		},
		{
			name: "daemonset not exists",
			daemonSet: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test",
					Namespace: "ns",
				},
			},
			createDaemonSet: false,
			want:            "Not exists",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var client client.Client
			ctx := context.TODO()
			if tt.createDaemonSet {
				client, _ = utils.CreateClientAndScheme(&tt.daemonSet)
			} else {
				client, _ = utils.CreateClientAndScheme()
			}

			got, err := getDaemonSetStatus(ctx, client, &tt.daemonSet)
			if err != nil {
				t.Errorf("getDaemonSetStatus() = %v, want %v", err, tt.want)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("getDaemonSetStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUpdateStatusCondition(t *testing.T) {
	tests := []struct {
		name          string
		clusterPolicy habanalabsv1.ClusterPolicy
		condition     metav1.Condition
	}{
		{
			name: "Create new condition",
			clusterPolicy: habanalabsv1.ClusterPolicy{
				ObjectMeta: metav1.ObjectMeta{
					Name: "clusterpolicy",
				},
			},
			condition: metav1.Condition{
				Status:  "True",
				Type:    "Ready",
				Reason:  "Test",
				Message: "New",
			},
		},
		{
			name: "Update existing condition",
			clusterPolicy: habanalabsv1.ClusterPolicy{
				ObjectMeta: metav1.ObjectMeta{
					Name: "clusterpolicy",
				},
				Status: habanalabsv1.ClusterPolicyStatus{
					Conditions: []metav1.Condition{
						{
							Status:  "True",
							Type:    "Ready",
							Reason:  "Test",
							Message: "Existing",
						},
					},
				},
			},
			condition: metav1.Condition{
				Status:  "False",
				Type:    "Ready",
				Reason:  "Test",
				Message: "New",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var client client.Client
			ctx := context.TODO()
			client, _ = utils.CreateClientAndScheme(&tt.clusterPolicy)

			err := updateStatusCondition(ctx, client, &tt.clusterPolicy, metav1.Condition{
				Type:    tt.condition.Type,
				Status:  tt.condition.Status,
				Reason:  tt.condition.Reason,
				Message: tt.condition.Message,
			})
			if err != nil {
				t.Errorf("updateStatusCondition() failed: %v", err)
			}
			require.Len(t, tt.clusterPolicy.Status.Conditions, 1)
			require.Equal(t, tt.condition.Status, tt.clusterPolicy.Status.Conditions[0].Status)
			require.Equal(t, tt.condition.Type, tt.clusterPolicy.Status.Conditions[0].Type)
			require.Equal(t, tt.condition.Reason, tt.clusterPolicy.Status.Conditions[0].Reason)
			require.Equal(t, tt.condition.Message, tt.clusterPolicy.Status.Conditions[0].Message)
		})
	}
}

func TestUpsertStatusCondition(t *testing.T) {
	tests := []struct {
		name          string
		clusterPolicy habanalabsv1.ClusterPolicy
		condition     metav1.Condition
		wantUpdated   bool
		wantMessage   string
	}{
		{
			name: "No-op when status and message are unchanged",
			clusterPolicy: habanalabsv1.ClusterPolicy{
				Status: habanalabsv1.ClusterPolicyStatus{
					Conditions: []metav1.Condition{
						{Type: "Ready", Reason: "Test", Status: metav1.ConditionTrue, Message: "Same"},
					},
				},
			},
			condition:   metav1.Condition{Type: "Ready", Reason: "Test", Status: metav1.ConditionTrue, Message: "Same"},
			wantUpdated: false,
			wantMessage: "Same",
		},
		{
			name: "Updates existing condition",
			clusterPolicy: habanalabsv1.ClusterPolicy{
				Status: habanalabsv1.ClusterPolicyStatus{
					Conditions: []metav1.Condition{
						{Type: "Ready", Reason: "Test", Status: metav1.ConditionTrue, Message: "Old"},
					},
				},
			},
			condition:   metav1.Condition{Type: "Ready", Reason: "Test", Status: metav1.ConditionFalse, Message: "New"},
			wantUpdated: true,
			wantMessage: "New",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := upsertStatusCondition(&tt.clusterPolicy, tt.condition)
			require.Equal(t, tt.wantUpdated, updated)
			require.Equal(t, tt.wantMessage, tt.clusterPolicy.Status.Conditions[0].Message)
		})
	}
}

func TestUpdateStatusConditionWithStaleObject(t *testing.T) {
	ctx := context.TODO()

	base := &habanalabsv1.ClusterPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: "clusterpolicy"},
	}

	k8sClient, _ := utils.CreateClientAndScheme(base)

	stale := base.DeepCopy()

	latest := &habanalabsv1.ClusterPolicy{}
	err := k8sClient.Get(ctx, client.ObjectKey{Name: base.Name}, latest)
	require.NoError(t, err)

	err = updateStatusCondition(ctx, k8sClient, latest, metav1.Condition{
		Type:    "Ready",
		Status:  metav1.ConditionFalse,
		Reason:  "Test",
		Message: "latest update",
	})
	require.NoError(t, err)

	err = updateStatusCondition(ctx, k8sClient, stale, metav1.Condition{
		Type:    "Ready",
		Status:  metav1.ConditionTrue,
		Reason:  "Test",
		Message: "stale update",
	})
	require.NoError(t, err)

	current := &habanalabsv1.ClusterPolicy{}
	err = k8sClient.Get(ctx, client.ObjectKey{Name: base.Name}, current)
	require.NoError(t, err)
	require.Len(t, current.Status.Conditions, 1)
	require.Equal(t, "stale update", current.Status.Conditions[0].Message)
}

func TestImagePathRegExInvalid(t *testing.T) {
	reposInvalid := []string{
		"",
		"example.com/ space",
		"incompetent[.com//foo",
		"愛.com/dip/dap",
		"foo_bar.com",
	}

	tagsInvalid := []string{
		"",
		"愛",
		"aaaa-",
		"-aaaa",
	}

	for _, repo := range reposInvalid {
		require.EqualValues(t, isRepositoryValid(repo), false, "falsely accepted %s", repo)
	}

	for _, tag := range tagsInvalid {
		require.EqualValues(t, isTagValid(tag), false, "falsely accepted %s", tag)
	}
}

func TestImagePathRegExValid(t *testing.T) {
	reposValid := []string{
		"repo.com/foo/bar",
		"repo.com:9090/foo",
		"grc.io/dummy/doo",
		"docker.io/dummy/doo",
		"intel/intel-container",
		"192.168.0.1/dist/my-container",
		"192.168.0.1:8080/dist/my-container",
		"1.2.3.4:8080/dist/my-container",
		"a.b.c.d:80/dist/my-container",
		"foo-bar.com/foo/bar",
		"artifactory/gaudi-docker-redhat",
	}

	tagsInvalid := []string{
		"1.0.0",
		"1.0.0-10",
		"0.0.1-0",
		"1.2.3-99",
		"0.32.0-92834sadf",
		"0.0.1-2544e50",
		"latest",
		"devel",
	}

	for _, repo := range reposValid {
		require.EqualValues(t, isRepositoryValid(repo), true, "falsely declined %s", repo)
	}

	for _, tag := range tagsInvalid {
		require.EqualValues(t, isTagValid(tag), true, "falsely declined %s", tag)
	}
}
