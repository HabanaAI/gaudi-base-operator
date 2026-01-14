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
	"sort"
	"strings"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/reconcilers"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/utils"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	driverReadyConditionName    = "DriverReady"
	defaultHabanaRegistry       = "vault.habana.ai"
	defaultHabanaRepoPath       = "artifactory/gaudi-installer/repos"
	defaultHabanaDockerRegistry = defaultHabanaRegistry + "/gaudi-docker"
	distroTypeLabel             = "habana.ai/distro.type"
	deviceCountLabel            = "habana.ai/device.count"
	distroOsTreeVersionLabel    = "habana.ai/distro.ostree-version"
	manageNetworkPath           = "/etc/manage_network_ifs.sh"
	installerScriptPath         = "/usr/bin/habanalabs-installer.sh"
)

type DriverReconciler struct {
	daemonset              *reconcilers.Reconciler
	serviceAccount         *reconcilers.Reconciler
	sccRoleBinding         *reconcilers.Reconciler
	client                 client.Client
	namespace              string
	component              string
	isOpenshift            bool
	defaultRunnerResources resources
	defaultLoaderResources resources
}

func NewDriverReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *DriverReconciler {
	component := "driver"

	dsr := reconcilers.NewReconciler(client, scheme, component)
	serviceAccountReconciler := reconcilers.NewReconciler(client, scheme, component)
	sccRoleBindingReconciler := reconcilers.NewReconciler(client, scheme, component)

	return &DriverReconciler{
		daemonset:      dsr,
		serviceAccount: serviceAccountReconciler,
		sccRoleBinding: sccRoleBindingReconciler,
		isOpenshift:    isOpenshift,
		client:         client,
		namespace:      namespace,
		component:      component,
		defaultRunnerResources: resources{
			limitCpu:      intstr.FromString("20m"),
			limitMemory:   "64Mi",
			requestCpu:    intstr.FromString("10m"),
			requestMemory: "32Mi",
		},
		defaultLoaderResources: resources{
			limitCpu:      intstr.FromString("500m"),
			limitMemory:   "8Gi",
			requestCpu:    intstr.FromString("100m"),
			requestMemory: "2Gi",
		},
	}
}

func (r *DriverReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	if cp.Spec.Driver.Enabled != nil {
		if !*cp.Spec.Driver.Enabled {
			logger.Info("Driver is not enabled, skipping reconciliation")
			return nil
		}
	}

	for _, dtype := range cp.Spec.Driver.DriverLoader.OSDistroTypes {
		img := habanalabsv1.ClusterPolicyContainerImage(dtype)

		if err := validateImageInput(img); err != nil {
			return fmt.Errorf("validating input: %w", err)
		}
	}

	if err := validateImageInput(cp.Spec.Driver.DriverRunner.Image); err != nil {
		return fmt.Errorf("validating input: %w", err)
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err := r.serviceAccount.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
	if err != nil {
		return fmt.Errorf("reconciling service account: %w", err)
	}

	desiredDsList, err := r.generateDaemonSetPerOs(ctx, cp)
	if err != nil {
		return fmt.Errorf("reconciling daemon set: %w", err)
	}

	proxyMgr, err := utils.NewProxyManager(ctx, r.client, r.isOpenshift, r.namespace, cp)
	if err != nil {
		return fmt.Errorf("failed to create proxy manager: %w", err)
	}
	for _, desiredDs := range desiredDsList {
		if r.isOpenshift {
			sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
			err = r.sccRoleBinding.Reconcile(ctx, cp, sccRoleBinding, &rbacv1.RoleBinding{})
			if err != nil {
				return fmt.Errorf("reconciling scc role binding: %w", err)
			}
		}

		err = proxyMgr.InjectProxyToPod(&desiredDs.Spec.Template)
		if err != nil {
			return fmt.Errorf("injecting proxy to pod: %w", err)
		}

		err = r.daemonset.Reconcile(ctx, cp, desiredDs, &v1.DaemonSet{})
		if err != nil {
			return fmt.Errorf("reconciling daemon set: %w", err)
		}
		// Update cluster policy status
		daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, desiredDs)
		if err != nil {
			return fmt.Errorf("getting daemonset status: %w", err)
		}
		err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
			Type:    driverReadyConditionName,
			Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
			Reason:  driverReadyConditionName,
			Message: daemonSetStatus,
		})
		if err != nil {
			return fmt.Errorf("updating cluster policy status: %w", err)
		}
	}

	logger.Info("Completed reconcile")
	return nil
}

func (r *DriverReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	desiredDsList, err := r.generateDaemonSetPerOs(ctx, cp)
	if err != nil {
		return fmt.Errorf("failed to generate daemon set: %w", err)
	}

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err = r.daemonset.Delete(ctx, ds)
	if err != nil {
		return fmt.Errorf("failed to generate daemon set: %w", err)
	}
	for _, ds := range desiredDsList {
		err := r.daemonset.Delete(ctx, ds)
		if err != nil {
			return err
		}
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err = r.serviceAccount.Delete(ctx, serviceAccount)
	if err != nil {
		return err
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Delete(ctx, sccRoleBinding)
		if err != nil {
			return err
		}
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}

	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    driverReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  driverReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (dr *DriverReconciler) generateDaemonSetPerOs(ctx context.Context, cp *habanalabsv1.ClusterPolicy) ([]*v1.DaemonSet, error) {
	// Get OS distro types from nodes
	osDistroTypes, err := getNodeOsDistroTypes(ctx, dr.client)
	if err != nil {
		return nil, fmt.Errorf("failed to get OS distro types: %w", err)
	}
	// Create daemon set for each OS distro type
	var daemonSetList []*v1.DaemonSet
	for osDistroType, osTreeVersions := range osDistroTypes {
		if len(osTreeVersions) == 0 {
			osTreeVersions = append(osTreeVersions, "")
		}
		for _, osTreeVersion := range osTreeVersions {
			daemonSet, err := dr.generateDaemonSet(ctx, cp, osDistroType, osTreeVersion)
			if err != nil {
				return nil, fmt.Errorf("failed to generate daemon set: %w", err)
			}
			daemonSetList = append(daemonSetList, daemonSet)
		}
	}

	return daemonSetList, nil
}

func getNodeOsDistroTypes(ctx context.Context, client client.Client) (map[string][]string, error) {
	osDistroTypes := map[string][]string{}

	nodes := &corev1.NodeList{}
	err := client.List(ctx, nodes)
	if err != nil {
		return osDistroTypes, fmt.Errorf("failed to list nodes: %w", err)
	}

	for _, node := range nodes.Items {
		deviceCount, exists := node.Labels[deviceCountLabel]
		if !exists || deviceCount == "0" {
			continue
		}

		nodeDistroType, exists := node.Labels[distroTypeLabel]
		if !exists {
			continue
		}

		// If not openshift then the map will contain only keys and act like a list
		if _, exists := osDistroTypes[nodeDistroType]; !exists {
			osDistroTypes[nodeDistroType] = []string{}
		}

		if nodeOsTreeVersion, exists := node.Labels[distroOsTreeVersionLabel]; exists {
			osDistroTypes[nodeDistroType] = append(osDistroTypes[nodeDistroType], nodeOsTreeVersion)
		}
	}
	return osDistroTypes, nil
}

type DriverDeamonSetBuilder struct {
	daemonSet *v1.DaemonSet
	name      string
}

func NewDriverDaemonSetBuilder(cp *habanalabsv1.ClusterPolicy, namespace string, component string) *DriverDeamonSetBuilder {
	daemonSet := models.DaemonSet(cp, component, namespace, models.WithDeviceExistsNodeAffinity())
	daemonSet.Spec.Template.Spec.ServiceAccountName = models.ServiceAccount(cp, component, namespace).Name
	daemonSet.Spec.Template.Spec.Containers = []corev1.Container{}
	daemonSet.Spec.Template.Spec.HostNetwork = true
	daemonSet.Spec.Template.Spec.HostPID = true
	daemonSet.Spec.Template.Spec.InitContainers = []corev1.Container{}
	daemonSet.Spec.Template.Spec.Volumes = []corev1.Volume{}
	return &DriverDeamonSetBuilder{
		daemonSet: daemonSet,
	}
}

func (b *DriverDeamonSetBuilder) SetName(name string) {
	b.name = name
}

func (b *DriverDeamonSetBuilder) SetLabel(labelName, labelValue string) {
	b.daemonSet.Labels[labelName] = labelValue
}

func (b *DriverDeamonSetBuilder) AddNodeSelectorRequirement(requirement corev1.NodeSelectorRequirement) {
	nodeSelectorTerm := &b.daemonSet.Spec.Template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions
	*nodeSelectorTerm = append(*nodeSelectorTerm, requirement)
}

func (b *DriverDeamonSetBuilder) AddVolumes(volumes []corev1.Volume) {
	b.daemonSet.Spec.Template.Spec.Volumes = append(b.daemonSet.Spec.Template.Spec.Volumes, volumes...)
}

func (b *DriverDeamonSetBuilder) AddContainers(containers []corev1.Container) {
	b.daemonSet.Spec.Template.Spec.Containers = append(b.daemonSet.Spec.Template.Spec.Containers, containers...)
}

func (b *DriverDeamonSetBuilder) AddInitContainers(initContainers []corev1.Container) {
	b.daemonSet.Spec.Template.Spec.InitContainers = append(b.daemonSet.Spec.Template.Spec.InitContainers, initContainers...)
}

func (b *DriverDeamonSetBuilder) Build() *v1.DaemonSet {
	b.daemonSet.Name = strings.ReplaceAll(b.daemonSet.Name, "-ds", fmt.Sprintf("-%s-ds", b.name))
	b.daemonSet.Spec.Template.ObjectMeta.Labels = b.daemonSet.Labels
	b.daemonSet.Spec.Selector = &metav1.LabelSelector{
		MatchLabels: b.daemonSet.Labels,
	}

	return b.daemonSet
}

func (r *DriverReconciler) generateDaemonSet(ctx context.Context, cp *habanalabsv1.ClusterPolicy, osDistroType, osTreeVersion string) (*v1.DaemonSet, error) {
	if len(osDistroType) <= 0 {
		return nil, fmt.Errorf("osDistroType is empty")
	}

	distroName := strings.Split(osDistroType, "_")[0]
	if r.isOpenshift {
		distroName = "ocp"
	}
	distroType := strings.Split(osDistroType, "_")[1]
	distroType = strings.ReplaceAll(distroType, ".", "-")

	builder := NewDriverDaemonSetBuilder(cp, r.namespace, r.component)
	builder.SetName(fmt.Sprintf("%s-%s", distroName, distroType))
	builder.SetLabel(distroTypeLabel, osDistroType)
	builder.AddNodeSelectorRequirement(
		corev1.NodeSelectorRequirement{
			Key:      distroTypeLabel,
			Operator: corev1.NodeSelectorOpIn,
			Values:   []string{osDistroType},
		},
	)
	builder.AddContainers(r.getContainers(cp))

	switch distroName {
	case "rhel", "tencentos", "amzn":
		builder.AddVolumes(r.getRhelVolumes())
		initContainer, err := r.getInitContainers(
			ctx,
			cp,
			osDistroType,
			osTreeVersion,
			r.getRhelInstallerCommand(cp),
			r.getRhelVolumeMounts(),
		)
		if err != nil {
			return nil, err
		}
		builder.AddInitContainers(initContainer)
	case "ubuntu":
		builder.AddVolumes(r.getUbuntuVolumes())
		initContainer, err := r.getInitContainers(
			ctx,
			cp,
			osDistroType,
			osTreeVersion,
			r.getUbuntuInstallerCommand(cp),
			r.getUbuntuVolumeMounts(),
		)
		if err != nil {
			return nil, err
		}
		builder.AddInitContainers(initContainer)
	case "ocp":
		dashOsTreeVersion := strings.ReplaceAll(osTreeVersion, ".", "-")
		builder.SetName(fmt.Sprintf("%s-%s-%s", distroName, distroType, dashOsTreeVersion))
		builder.SetLabel(distroOsTreeVersionLabel, osTreeVersion)
		builder.AddNodeSelectorRequirement(
			corev1.NodeSelectorRequirement{
				Key:      distroOsTreeVersionLabel,
				Operator: corev1.NodeSelectorOpIn,
				Values:   []string{osTreeVersion},
			},
		)
		builder.AddVolumes(r.getOpenshiftVolumes())
		initContainer, err := r.getInitContainers(
			ctx,
			cp,
			osDistroType,
			osTreeVersion,
			r.getOpenshiftInstallerCommand(cp),
			r.getOpenshiftVolumeMounts(),
		)
		if err != nil {
			return nil, err
		}
		builder.AddInitContainers(initContainer)
	}

	daemonSet := builder.Build()
	return daemonSet, nil
}

func (r *DriverReconciler) getInitContainers(ctx context.Context, cp *habanalabsv1.ClusterPolicy, osDistroType, osTreeVersion, installerCmd string, volumeMounts []corev1.VolumeMount) ([]corev1.Container, error) {
	scriptContainerResources := getResources(cp.Spec.Driver.DriverRunner.Resources, r.defaultRunnerResources)
	installerResources := getResources(cp.Spec.Driver.DriverLoader.Resources, r.defaultLoaderResources)

	// Init container
	copyScriptCmds := fmt.Sprintf("cp %s /shared/habanalabs-installer.sh; cp %s /shared/manage_network_ifs.sh", installerScriptPath, manageNetworkPath)

	// DTK init container
	var installerImage string
	var err error
	if r.isOpenshift {
		installerImage, err = r.getOpenshiftDTKImage(ctx, osTreeVersion)
	} else {
		installerImage, err = r.getDistroImage(cp, osDistroType)
	}
	if err != nil {
		return nil, err
	}

	return []corev1.Container{
		{
			Name:    fmt.Sprintf("%s-%s-init", cp.Name, r.component),
			Image:   r.getInstallerScriptImage(cp),
			Command: []string{"sh", "-c"},
			Args:    []string{copyScriptCmds},
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(scriptContainerResources.limitCpu.String()),
					corev1.ResourceMemory: resource.MustParse(scriptContainerResources.limitMemory),
				},
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(scriptContainerResources.requestCpu.String()),
					corev1.ResourceMemory: resource.MustParse(scriptContainerResources.requestMemory),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Privileged: ptr.To(false),
			},
			VolumeMounts: volumeMounts,
		},
		{
			Name:    fmt.Sprintf("%s-%s-dtk-init", cp.Name, r.component),
			Image:   installerImage,
			Command: []string{"bash", "-c"},
			Args:    []string{installerCmd},
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(installerResources.limitCpu.String()),
					corev1.ResourceMemory: resource.MustParse(installerResources.limitMemory),
				},
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(installerResources.requestCpu.String()),
					corev1.ResourceMemory: resource.MustParse(installerResources.requestMemory),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Privileged: ptr.To(true),
			},
			VolumeMounts: volumeMounts,
		},
	}, nil
}

func (r *DriverReconciler) getEnvDevSettingsCommand(cp *habanalabsv1.ClusterPolicy) string {
	generateRepos := "TRUE"
	if cp.Spec.Driver.DriverLoader.RepoPath != defaultHabanaRepoPath {
		generateRepos = "FALSE"
	}
	envDevVars := map[string]string{
		"HL_CUSTOM_HUGEPAGE":           fmt.Sprintf("%d", cp.Spec.Driver.DriverLoader.Hugepages),
		"HABANA_SERVER_NAME":           cp.Spec.Driver.DriverLoader.RepoServer,
		"HABANALABS_REPO_PATH":         cp.Spec.Driver.DriverLoader.RepoPath,
		"HABANALABS_MLNX_REPO_PATH":    cp.Spec.Driver.DriverLoader.MlnxOfedRepoPath,
		"HABANALABS_MLNX_OFED_VERSION": cp.Spec.Driver.DriverLoader.MlnxOfedVersion,
		"GENERATE_REPOS":               generateRepos,
	}

	if envDevVars["HL_CUSTOM_HUGEPAGE"] == "0" {
		envDevVars["HL_CUSTOM_HUGEPAGE"] = ""
	}

	// Sort the map by key ASC to prevent random looping over the dict that creates random reconciliations
	envDevKeys := make([]string, len(envDevVars))
	for key := range envDevVars {
		envDevKeys = append(envDevKeys, key)
	}
	sort.Strings(envDevKeys)

	var envDev []string

	for _, key := range envDevKeys {
		value := envDevVars[key]
		if value != "" {
			envDev = append(envDev, fmt.Sprintf("echo %s=%s >> /usr/bin/.env.dev", key, value))
		}
	}
	envDevCommand := strings.Join(envDev, ";")
	if envDevCommand == "" {
		envDevCommand = ":"
	}
	return envDevCommand
}

func (r *DriverReconciler) getContainers(cp *habanalabsv1.ClusterPolicy) []corev1.Container {
	resources := getResources(cp.Spec.Driver.DriverRunner.Resources, r.defaultRunnerResources)

	return []corev1.Container{
		{
			Name:    fmt.Sprintf("%s-%s", cp.Name, r.component),
			Image:   fmt.Sprintf("%s:%s", cp.Spec.Driver.DriverRunner.Image.Repository, cp.Spec.Driver.DriverRunner.Image.Tag),
			Command: []string{"sleep"},
			Args:    []string{"infinity"},
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(resources.limitCpu.String()),
					corev1.ResourceMemory: resource.MustParse(resources.limitMemory),
				},
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(resources.requestCpu.String()),
					corev1.ResourceMemory: resource.MustParse(resources.requestMemory),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Privileged: ptr.To(false),
			},
		},
	}
}

func (r *DriverReconciler) getInstallerScriptImage(cp *habanalabsv1.ClusterPolicy) string {
	installerImage := cp.Spec.Driver.DriverRunner.Image
	image := fmt.Sprintf("%s:%s", installerImage.Repository, installerImage.Tag)
	return image
}

func (r *DriverReconciler) getDistroImage(cp *habanalabsv1.ClusterPolicy, osDistroType string) (string, error) {
	distroDriverLoaderImageDictValue, exists := cp.Spec.Driver.DriverLoader.OSDistroTypes[osDistroType]
	if !exists {
		return "", fmt.Errorf("image for OS %s was not defined", osDistroType)
	}
	distroDriverLoaderImage := fmt.Sprintf("%s:%s", distroDriverLoaderImageDictValue.Repository, distroDriverLoaderImageDictValue.Tag)
	return distroDriverLoaderImage, nil
}

func (r *DriverReconciler) getInitContainerExternalPortsCommand(cp *habanalabsv1.ClusterPolicy) string {
	externalPortsSupported := `test -d $(grep -Hl 1da3 /sys/bus/pci/devices/*/vendor | head -n 1 | xargs -n1 dirname)/net`
	externalPortsScriptFlag := "--down"
	if cp.Spec.Driver.DriverLoader.ExternalPorts {
		externalPortsScriptFlag = "--up"
	}
	return fmt.Sprintf("sleep 10s; if %s; then %s %s; fi", externalPortsSupported, manageNetworkPath, externalPortsScriptFlag)
}

func (r *DriverReconciler) getInitContainerFirmwareFlushCommand(cp *habanalabsv1.ClusterPolicy) string {
	cmd := ":"
	if cp.Spec.Driver.DriverLoader.FirmwareFlush {
		cmd = "/usr/bin/habanalabs-installer.sh install --type k8s -y -v --skip-driver-load; yes | hl-fw-loader"
	}
	return cmd
}

func (r *DriverReconciler) getInstallerScriptCopyCmd() string {
	cmd := fmt.Sprintf(`echo "Waiting for installer scripts to be available...";
until [ -f /shared/habanalabs-installer.sh ] && [ -f /shared/manage_network_ifs.sh ]; do
	sleep 1;
done;
cp /shared/habanalabs-installer.sh /usr/bin/habanalabs-installer.sh;
cp /shared/manage_network_ifs.sh %s`, manageNetworkPath)
	return cmd
}
