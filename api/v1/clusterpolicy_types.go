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

package v1

import (
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

type ClusterPolicySpecMetricExporter struct {
	Runner ClusterPolicyContainer `json:"runner"`

	// +kubebuilder:validation:Integer
	// +kubebuilder:validation:Minimum=1024
	// +kubebuilder:validation:Maximum=65536
	// Port for the Metric Exporter
	Port int `json:"port,omitempty"`

	Interval time.Duration `json:"interval,omitempty"`
}

// ClusterPolicySpecRuntime defines the required runtime daemon set and config map configuration.
type ClusterPolicySpecRuntime struct {

	// Enabled indicates whether the runtime installation is enabled or not.
	Enabled *bool `json:"enabled,omitempty"`

	// Runtime runner configuration.
	Runner ClusterPolicyContainer `json:"runner"`

	// Driver runner configuration.
	Configuration ClusterPolicySpecRuntimeConfiguration `json:"configuration"`
}

// ClusterPolicySpecRuntimeConfiguration defines the required runtime config map content.
type ClusterPolicySpecRuntimeConfiguration struct {
	// +kubebuilder:validation:Enum=crio;containerd;docker
	// Container engine type, one of: crio, containerd, docker.
	ContainerEngine string `json:"container_engine"`

	// Path where the container runtime configuration file is located. In case empty a default path will be used.
	ContainerRuntimeConfigurationPath string `json:"container_runtime_configuration_path,omitempty"`

	// Container runtime configuration to set for the selected container engine. In case empty a default configuration will be used.
	EngineContainerRuntimeConfiguration string `json:"engine_container_runtime_configuration,omitempty"`

	// Gaudi runtime configuration. In case empty a default configuration will be used.
	HabanaContainerRuntimeConfiguration string `json:"habana_container_runtime_configuration,omitempty"`
}

// ClusterPolicySpecDriver defines the required driver daemon set configuration.
type ClusterPolicySpecDriver struct {

	// Enabled indicates whether the driver installation is enabled or not.
	Enabled *bool `json:"enabled,omitempty"`

	// Driver loader configuration.
	DriverLoader ClusterPolicyDriverLoader `json:"driver_loader,omitempty"`

	// Driver runner configuration.
	DriverRunner ClusterPolicyContainer `json:"driver_runner"`
}

// ClusterPolicyContainerImage defines the container image.
type ClusterPolicyContainerImage struct {
	// Image repository name.
	Repository string `json:"repository"`

	// Tag to be used.
	Tag string `json:"tag"`
}

// ClusterPolicyContainerResources defines the container resources.
type ClusterPolicyContainerResources struct {
	// +kubebuilder:validation:XIntOrString
	// +kubebuilder:validation:Pattern=^[1-9][0-9]*m?$
	// Container CPU resource.
	CPU intstr.IntOrString `json:"cpu,omitempty"`

	// Container Memory resource.
	Memory string `json:"memory,omitempty"`
}

// ClusterPolicyContainerLimitsAndRequests defines the container limits and requests.
type ClusterPolicyContainerLimitsAndRequests struct {
	// Container cpu and memory limits.
	Limits ClusterPolicyContainerResources `json:"limits,omitempty"`

	// Container cpu and memory requests.
	Requests ClusterPolicyContainerResources `json:"requests,omitempty"`
}

// ClusterPolicyContainer defines the container configuration.
type ClusterPolicyContainer struct {
	// Container name and tag.
	Image ClusterPolicyContainerImage `json:"image"`

	// Container resources.
	Resources ClusterPolicyContainerLimitsAndRequests `json:"resources,omitempty"`
}

// ClusterPolicyDRAResourceDriver defines DRA resource driver specific configuration.
type ClusterPolicyDRAResourceDriver struct {
	ClusterPolicyContainer `json:",inline"`
}

type ClusterPolicyFeatureDiscoverySpec struct {
	Runner ClusterPolicyContainer `json:"runner"`

	// NFDEnabled sets the feature-discovery as NFD local plugin. By default,
	// we do the labeling ourselves.
	NFDEnabled bool `json:"nfd_plugin,omitempty"`
}

// ClusterPolicyOSDistroType defines the OS distro type images.
type ClusterPolicyOSDistroType struct {
	// OS distro type
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
}

// ClusterPolicyDriverLoader defines the driver loader configuration.
type ClusterPolicyDriverLoader struct {
	// Driver loader container images.
	OSDistroTypes map[string]ClusterPolicyOSDistroType `json:"images,omitempty"`

	// Repo server to be used for driver packages download.
	RepoServer string `json:"repo_server,omitempty"`

	// Repo path containing habanalabs packages inside the repo server.
	RepoPath string `json:"repo_path,omitempty"`

	// Repo path containing mlnx ofed archive inside the repo server.
	MlnxOfedRepoPath string `json:"mlnx_ofed_repo_path,omitempty"`

	// Name of the mlnx ofed archive inside the repo path.
	MlnxOfedVersion string `json:"mlnx_ofed_version,omitempty"`

	// Hugepage value.
	Hugepages int `json:"hugepage,omitempty"`

	// Enable/Disable external ports.
	ExternalPorts bool `json:"external_ports,omitempty"`

	// Container resources.
	Resources ClusterPolicyContainerLimitsAndRequests `json:"resources,omitempty"`

	// Flush firmware to Habanalabs accelerator cards.
	FirmwareFlush bool `json:"firmware_flush,omitempty"`
}

const (
	AcceleratorAllocationModeDevicePlugin = "device-plugin"
	AcceleratorAllocationModeDRA          = "dra"
)

// ClusterPolicySpec defines the desired state of ClusterPolicy.
type ClusterPolicySpec struct {
	// Driver daemon set configuration.
	Driver ClusterPolicySpecDriver `json:"driver"`

	//+kubebuilder:validation:Enum=device-plugin;dra
	//+kubebuilder:default=device-plugin
	// Accelerator resource allocation mode.
	AcceleratorAllocationMode string `json:"accelerator_allocation_mode,omitempty"`

	//+kubebuilder:default={image: {repository: "vault.habana.ai/docker-k8s-device-plugin/docker-k8s-device-plugin", tag: "latest"}}
	// Device plugin daemon set configuration.
	DevicePlugin ClusterPolicyContainer `json:"device_plugin"`

	// DRA resource driver daemon set configuration.
	DRAResourceDriver ClusterPolicyDRAResourceDriver `json:"dra_resource_driver,omitempty"`

	//+kubebuilder:default={runner: {image: {repository: "repository", tag: "latest"}}, configuration: {container_engine: "crio"}}
	// Runtime daemon set and configmap configuration.
	Runtime ClusterPolicySpecRuntime `json:"runtime"`

	// Metric exporter daemon set configuration.
	MetricExporter ClusterPolicySpecMetricExporter `json:"metric_exporter"`
	//+kubebuilder:default={runner: {image: {repository: "repository", tag: "latest"}}}
	// Runtime daemon set and configmap configuration.
	FeatureDiscovery ClusterPolicyFeatureDiscoverySpec `json:"feature_discovery"`

	// BMC monitoring daemon set configuration.
	BmcMonitoring ClusterPolicyContainer `json:"bmc_monitoring"`

	// Node label to set as a selector for the the created daemonsets.
	NodeSelector map[string]string `json:"node_selector,omitempty"`

	// Image Registry settings.
	ImageRegistry string `json:"image_registry,omitempty"`

	// Proxy settings.
	Proxy ClusterPolicyProxy `json:"proxy,omitempty"`
}

// ClusterPolicyProxy defines the proxy configuration.
type ClusterPolicyProxy struct {
	// Proxy config map name.
	ConfigMapName string `json:"config_map_name,omitempty"`
}

// ClusterPolicyStatus defines the observed state of ClusterPolicy.
type ClusterPolicyStatus struct {
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:resource:path=clusterpolicies,scope=Cluster

// ClusterPolicy is the Schema for the clusterpolicies API.
type ClusterPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ClusterPolicySpec   `json:"spec,omitempty"`
	Status ClusterPolicyStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// ClusterPolicyList contains a list of ClusterPolicy.
type ClusterPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ClusterPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ClusterPolicy{}, &ClusterPolicyList{})
}
