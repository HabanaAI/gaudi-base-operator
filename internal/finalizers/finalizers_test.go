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
	"testing"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/test/utils"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func TestContains(t *testing.T) {
	type testCase struct {
		name           string                      // Test name
		cp             *habanalabsv1.ClusterPolicy // Test cluster policy
		expectedOutput bool                        // Expected function output
	}

	tests := []testCase{
		{
			name: "contain finalizer with existing no error",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
					Finalizers: []string{
						"cluster-policy-deletion-finalizer",
					},
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
						},
					},
				},
			},
			expectedOutput: true,
		},
		{
			name: "contain finalizer without existing no error",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
						},
					},
				},
			},
			expectedOutput: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client, _ := utils.CreateClientAndScheme(test.cp)

			fz := NewFinalizer(client)
			contains := fz.Contains(test.cp)

			require.Equal(t, test.expectedOutput, contains)
		})
	}
}

func TestAdd(t *testing.T) {
	type testCase struct {
		name               string                      // Test name
		cp                 *habanalabsv1.ClusterPolicy // Test cluster policy
		expectedFinalizers []string                    // Finalizers expected to be added
	}

	tests := []testCase{
		{
			name: "add finalizer test with no error expected and all crd fields",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(2),
									Memory: "2Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(1),
									Memory: "1Mi",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("4m"),
									Memory: "4Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("3m"),
									Memory: "3Mi",
								},
							},
						},
					},
					NodeSelector: map[string]string{
						"label": "value",
					},
				},
			},
			expectedFinalizers: []string{
				"cluster-policy-deletion-finalizer",
			},
		},
		{
			name: "add finalizer test with no error expected and only necessary crd fields",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(2),
									Memory: "2Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(1),
									Memory: "1Mi",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("4m"),
									Memory: "4Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("3m"),
									Memory: "3Mi",
								},
							},
						},
					},
				},
			},
			expectedFinalizers: []string{
				"cluster-policy-deletion-finalizer",
			},
		},
		{
			name: "add finalizer test already exists",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
					Finalizers: []string{
						"cluster-policy-deletion-finalizer",
					},
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
						},
					},
				},
			},
			expectedFinalizers: []string{
				"cluster-policy-deletion-finalizer",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client, _ := utils.CreateClientAndScheme(test.cp)
			context := context.TODO()

			// Copy the entire cluster policy to ensure no other fields changed
			originalCP := test.cp.DeepCopy()
			originalCP.Finalizers = test.expectedFinalizers
			fz := NewFinalizer(client)
			err := fz.Add(context, test.cp)
			originalCP.ResourceVersion = test.cp.ResourceVersion

			require.NoError(t, err)
			require.Equal(t, originalCP, test.cp)
		})
	}
}

func TestDelete(t *testing.T) {
	type testCase struct {
		name string                      // Test name
		cp   *habanalabsv1.ClusterPolicy // Test cluster policy
	}

	tests := []testCase{
		{
			name: "delete finalizer test with no error expected and all crd fields",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
					Finalizers: []string{
						"cluster-policy-deletion-finalizer",
					},
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(2),
									Memory: "2Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromInt(1),
									Memory: "1Mi",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
							Resources: habanalabsv1.ClusterPolicyContainerLimitsAndRequests{
								Limits: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("4m"),
									Memory: "4Mi",
								},
								Requests: habanalabsv1.ClusterPolicyContainerResources{
									CPU:    intstr.FromString("3m"),
									Memory: "3Mi",
								},
							},
						},
					},
					NodeSelector: map[string]string{
						"label": "value",
					},
				},
			},
		},
		{
			name: "delete finalizer test with no error expected and only necessary crd fields",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
					Finalizers: []string{
						"cluster-policy-deletion-finalizer",
					},
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
						},
					},
				},
			},
		},
		{
			name: "delete finalizer test not existsing",
			cp: &habanalabsv1.ClusterPolicy{
				ObjectMeta: v1.ObjectMeta{
					Name: "test-cp",
				},
				Spec: habanalabsv1.ClusterPolicySpec{
					Driver: habanalabsv1.ClusterPolicySpecDriver{
						DriverLoader: habanalabsv1.ClusterPolicyDriverLoader{
							OSDistroTypes: map[string]habanalabsv1.ClusterPolicyOSDistroType{
								"ubuntu_22.04": {
									Repository: "gaudi-docker",
									Tag:        "1.0.0",
								},
							},
						},
						DriverRunner: habanalabsv1.ClusterPolicyContainer{
							Image: habanalabsv1.ClusterPolicyContainerImage{
								Repository: "test-driver-runner-repo",
								Tag:        "test-driver-runner-tag",
							},
						},
					},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client, _ := utils.CreateClientAndScheme(test.cp)
			context := context.TODO()

			// Copy the entire cluster policy to ensure no other fields changed
			originalCP := test.cp.DeepCopy()
			originalCP.Finalizers = nil
			fz := NewFinalizer(client)
			err := fz.Delete(context, test.cp)
			originalCP.ResourceVersion = test.cp.ResourceVersion

			require.NoError(t, err)
			require.Equal(t, originalCP, test.cp)
		})
	}
}
