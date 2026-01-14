// Copyright 2025 Intel Corporation. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package fuzz

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	api "github.com/HabanaAI/habana-ai-operator/api/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func FuzzClusterPolicy(f *testing.F) {
	fmt.Println("Fuzzing ClusterPolicy")

	scheme := runtime.NewScheme()
	err := api.AddToScheme(scheme)
	if err != nil {
		f.Fatalf("failed to register scheme: %v", err)
	}

	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		f.Fatalf("No KUBECONFIG env set, cannot continue")
	}

	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		f.Fatalf("failed to create config: %v", err)
	}

	kubernetesClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		f.Fatalf("failed to create client: %v", err)
	}

	f.Add(
		"vault.habana.ai",
		"habana-ai-operator/driver/ubuntu22.04/driver-installer",
		"artifactory/gaudi-installer/deps",
		"mlnx-ofed-5.8-2.0.3.0-rhel8.4-x86_64.tar.gz",
		"vault.habana.ai/habana-ai-operator/driver/ubuntu22.04/driver-installer",
		"1.20.0-543",
		100,
		1025,
	)

	f.Fuzz(func(t *testing.T, repoServer, repoPath, mlnxRepo, mlnxVersion, uRepo, uTag string, hugepages, metricPort int) {
		// Ensure that the generated inputs are valid
		if hugepages <= 0 || hugepages > 1024 {
			t.SkipNow()
		}

		if metricPort <= 0 || metricPort > 65535 {
			t.SkipNow()
		}

		spec := &api.ClusterPolicy{
			TypeMeta: v1.TypeMeta{
				APIVersion: "habana.ai/v1",
				Kind:       "ClusterPolicy",
			},
			ObjectMeta: v1.ObjectMeta{
				Name: "fuzz-cluster-policy",
			},
			Spec: api.ClusterPolicySpec{
				Runtime: api.ClusterPolicySpecRuntime{
					Runner: api.ClusterPolicyContainer{},
					Configuration: api.ClusterPolicySpecRuntimeConfiguration{
						ContainerEngine:                     "containerd",
						EngineContainerRuntimeConfiguration: "foobar",
						HabanaContainerRuntimeConfiguration: "barfoo",
					},
				},
				Driver: api.ClusterPolicySpecDriver{
					DriverLoader: api.ClusterPolicyDriverLoader{
						RepoServer:       repoServer,
						RepoPath:         repoPath,
						MlnxOfedRepoPath: mlnxRepo,
						MlnxOfedVersion:  mlnxVersion,
						Hugepages:        hugepages,
						ExternalPorts:    true,
						OSDistroTypes: map[string]api.ClusterPolicyOSDistroType{
							"ubuntu_22.04": {
								Repository: "vault.habana.ai/habana-ai-operator/driver/ubuntu22.04/driver-installer",
								Tag:        uTag,
							},
							"ubuntu_24.04": {
								Repository: "vault.habana.ai/habana-ai-operator/driver/ubuntu24.04/driver-installer",
								Tag:        uTag,
							},
						},
					},
					DriverRunner: api.ClusterPolicyContainer{
						Image: api.ClusterPolicyContainerImage{
							Repository: "vault.habana.ai/habana-ai-operator/driver/ubuntu22.04/driver-installer",
							Tag:        uTag,
						},
					},
				},
				BmcMonitoring: api.ClusterPolicyContainer{
					Image: api.ClusterPolicyContainerImage{
						Repository: uRepo,
						Tag:        uTag,
					},
				},
				DevicePlugin: api.ClusterPolicyContainer{
					Image: api.ClusterPolicyContainerImage{
						Repository: uRepo,
						Tag:        uTag,
					},
				},
				FeatureDiscovery: api.ClusterPolicyFeatureDiscoverySpec{
					Runner: api.ClusterPolicyContainer{
						Image: api.ClusterPolicyContainerImage{
							Repository: uRepo,
							Tag:        uTag,
						},
					},
					NFDEnabled: true,
				},
				MetricExporter: api.ClusterPolicySpecMetricExporter{
					Runner: api.ClusterPolicyContainer{
						Image: api.ClusterPolicyContainerImage{
							Repository: uRepo,
							Tag:        uTag,
						},
					},
					Port: metricPort,
				},
			},
		}

		// Apply and delete, don't care for the result.
		// Operator should be observed for ERRORs and crashes.
		// If create fails, don't just continue without delete.
		_ = kubernetesClient.Create(context.Background(), spec)

		time.Sleep(time.Millisecond * 5)

		_ = kubernetesClient.Delete(context.Background(), spec)
	})
}
