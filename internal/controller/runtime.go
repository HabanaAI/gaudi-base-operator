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
	"bytes"
	"cmp"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"path/filepath"
	"time"

	"maps"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/models"
	"github.com/HabanaAI/habana-ai-operator/internal/controller/reconcilers"
	"gopkg.in/yaml.v3"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	kuberr "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

//go:embed engine_runtime_configurations/*
var engineTemplates embed.FS

const (
	runtimeRestartAnnotation  = "kubectl.kubernetes.io/restartedAt"
	runtimeReadyConditionName = "RuntimeReady"
)

type RuntimeReconciler struct {
	daemonSet            *reconcilers.Reconciler
	configMap            *reconcilers.Reconciler
	serviceAccount       *reconcilers.Reconciler
	sccRoleBinding       *reconcilers.Reconciler
	daemonSetAnnotations map[string]string
	isOpenshift          bool
	client               client.Client
	namespace            string
	defaultResource      resources
	component            string
}

type engineConfiguration struct {
	Path               string            `yaml:"path"`
	InstallationScript string            `yaml:"installationScript"`
	RemovalScript      string            `yaml:"removalScript"`
	Configuration      string            `yaml:"configuration"`
	ExtraFiles         map[string]string `yaml:"extraFiles"`
}

func NewRuntimeReconciler(client client.Client, scheme *runtime.Scheme, namespace string, isOpenshift bool) *RuntimeReconciler {
	component := "runtime"
	daemonSetReconciler := reconcilers.NewReconciler(client, scheme, component)
	configMapReconciler := reconcilers.NewReconciler(client, scheme, component)
	serviceAccountReconciler := reconcilers.NewReconciler(client, scheme, component)
	sccRoleBindingReconciler := reconcilers.NewReconciler(client, scheme, component)

	return &RuntimeReconciler{
		daemonSet:      daemonSetReconciler,
		configMap:      configMapReconciler,
		serviceAccount: serviceAccountReconciler,
		sccRoleBinding: sccRoleBindingReconciler,
		isOpenshift:    isOpenshift,
		client:         client,
		namespace:      namespace,
		component:      component,
		defaultResource: resources{
			limitCpu:      intstr.FromString("20m"),
			limitMemory:   "64Mi",
			requestCpu:    intstr.FromString("10m"),
			requestMemory: "32Mi",
		},
	}
}

func (r *RuntimeReconciler) Reconcile(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)
	if cp.Spec.Runtime.Enabled != nil {
		if !*cp.Spec.Runtime.Enabled {
			logger.Info("Runtime is not enabled, skipping reconciliation")
			return nil
		}
	}

	if err := validateImageInput(cp.Spec.Runtime.Runner.Image); err != nil {
		return fmt.Errorf("validating image input: %w", err)
	}

	serviceAccount := models.ServiceAccount(cp, r.component, r.namespace)
	err := r.serviceAccount.Reconcile(ctx, cp, serviceAccount, &corev1.ServiceAccount{})
	if err != nil {
		return fmt.Errorf("reconciling service account: %w", err)
	}

	if r.isOpenshift {
		sccRoleBinding := models.PrivilegedSCCRoleBinding(cp, r.component, r.namespace)
		err = r.sccRoleBinding.Reconcile(ctx, cp, sccRoleBinding, &rbacv1.RoleBinding{})
		if err != nil {
			return fmt.Errorf("reconciling scc role binding: %w", err)
		}
	}

	preReconcileConfigMap := models.ConfigMap(cp, r.component, r.namespace)
	err = r.client.Get(ctx, client.ObjectKeyFromObject(preReconcileConfigMap), preReconcileConfigMap)
	if err != nil && !kuberr.IsNotFound(err) {
		return err
	}

	desiredCM, err := r.generateConfigMap(cp)
	if err != nil {
		return err
	}

	err = r.configMap.Reconcile(ctx, cp, desiredCM, &corev1.ConfigMap{})
	if err != nil {
		return fmt.Errorf("reconcililing config map: %w", err)
	}

	postReconcileConfigMap := models.ConfigMap(cp, r.component, r.namespace)
	err = r.client.Get(ctx, client.ObjectKeyFromObject(postReconcileConfigMap), postReconcileConfigMap)
	if err != nil && !kuberr.IsNotFound(err) {
		return err
	}

	// If the configMap changed, the daemonSet pods needs to be restarted.
	// kubectl.kubernetes.io/restartedAt is a label added when running `kubectl rollout restart` to cause reconciliation.
	if preReconcileConfigMap.ResourceVersion != "" &&
		preReconcileConfigMap.ResourceVersion != postReconcileConfigMap.ResourceVersion {
		if r.daemonSetAnnotations == nil {
			r.daemonSetAnnotations = map[string]string{}
		}
		r.daemonSetAnnotations[runtimeRestartAnnotation] = time.Now().Format(time.RFC3339)
	}

	desriedDs, err := r.generateDaemonSet(cp)
	if err != nil {
		return err
	}
	if err := r.daemonSet.Reconcile(ctx, cp, desriedDs, &v1.DaemonSet{}); err != nil {
		return fmt.Errorf("reconcililng daemon set: %w", err)
	}

	// Update cluster policy status
	daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, desriedDs)
	if err != nil {
		return fmt.Errorf("getting daemonset status: %w", err)
	}
	err = updateStatusCondition(ctx, r.client, cp, metav1.Condition{
		Type:    runtimeReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  runtimeReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed reconcile")
	return nil
}

// TODO: make it more generic
func (r *RuntimeReconciler) Delete(ctx context.Context, cp *habanalabsv1.ClusterPolicy) error {
	logger := log.FromContext(ctx).WithValues("component", r.component)

	ds := models.DaemonSet(cp, r.component, r.namespace)
	err := r.daemonSet.Delete(ctx, ds)
	if err != nil {
		return err
	}

	err = r.waitUntilDaemonSetDeleted(ctx, ds)
	if err != nil {
		return err
	}

	cm := models.ConfigMap(cp, r.component, r.namespace)
	if err := r.configMap.Delete(ctx, cm); err != nil {
		return err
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
		Type:    runtimeReadyConditionName,
		Status:  condStatus(daemonSetStatus == reconcilers.ComponentReady),
		Reason:  runtimeReadyConditionName,
		Message: daemonSetStatus,
	})
	if err != nil {
		return fmt.Errorf("updating cluster policy status: %w", err)
	}

	logger.Info("Completed deletion")
	return nil
}

func (r *RuntimeReconciler) generateDaemonSet(cp *habanalabsv1.ClusterPolicy) (*v1.DaemonSet, error) {
	daemonSet := models.DaemonSet(cp, r.component, r.namespace, models.WithDeviceExistsNodeAffinity(), models.WithDriverLoadedNodeAffinity())
	daemonSet.Annotations = r.daemonSetAnnotations

	resources := getResources(cp.Spec.Runtime.Runner.Resources, r.defaultResource)

	engineConfiguration, err := r.getEngineConfiguration(cp)
	if err != nil {
		return nil, err
	}

	// Remove the file name from the mount directory
	engineVolumePath := filepath.Dir(engineConfiguration.Path)
	podTemplateSpec := daemonSet.Spec.Template

	podTemplateSpec.Spec.ServiceAccountName = models.ServiceAccount(cp, r.component, r.namespace).Name
	podTemplateSpec.Spec.Volumes = []corev1.Volume{
		{
			Name: "container-engine-configuration",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: engineVolumePath,
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "etc-habana-container-runtime",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/habana-container-runtime",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "oci-hooks",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/run/containers/oci/hooks.d",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "usr-bin",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: r.getBinariesPath(),
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "configuration-configmap",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: models.ConfigMap(cp, r.component, r.namespace).Name,
					},
				},
			},
		},
	}

	podTemplateSpec.Spec.HostPID = true
	podTemplateSpec.Spec.PriorityClassName = "system-node-critical"

	podTemplateSpec.Spec.Containers = []corev1.Container{
		{
			Name:    fmt.Sprintf("%s-%s", cp.Name, r.component),
			Image:   fmt.Sprintf("%s:%s", cp.Spec.Runtime.Runner.Image.Repository, cp.Spec.Runtime.Runner.Image.Tag),
			Command: []string{"sh", "-c"},
			Args: []string{fmt.Sprintf(`cp /usr/bin/habana-container* /host/usr/bin
if [ -s /configuration/habana_container_runtime ]; then
	cp /configuration/habana_container_runtime /host/etc/habana-container-runtime/config.toml
else
	cp /etc/habana-container-runtime/config.toml /host/etc/habana-container-runtime/config.toml
fi
%s
sleep infinity`, engineConfiguration.InstallationScript)},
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
				Privileged: ptr.To(true),
				RunAsUser:  ptr.To(int64(0)), // Run as root user
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "container-engine-configuration",
					MountPath: fmt.Sprintf("/host%s", engineVolumePath),
					ReadOnly:  false,
				},
				{
					Name:      "etc-habana-container-runtime",
					MountPath: "/host/etc/habana-container-runtime",
					ReadOnly:  false,
				},
				{
					Name:      "oci-hooks",
					MountPath: "/host/usr/share/containers/oci/hooks.d",
					ReadOnly:  false,
				},
				{
					Name:      "usr-bin",
					MountPath: "/host/usr/bin",
					ReadOnly:  false,
				},
				{
					Name:      "configuration-configmap",
					MountPath: "/configuration",
				},
			},
			Lifecycle: &corev1.Lifecycle{
				PreStop: &corev1.LifecycleHandler{
					Exec: &corev1.ExecAction{
						Command: []string{
							"/bin/sh",
							"-c",
							fmt.Sprintf(
								`%s
								rm /host/usr/bin/habana-container* /host/etc/habana-container-runtime/config.toml`,
								engineConfiguration.RemovalScript,
							),
						},
					},
				},
			},
		},
	}

	daemonSet.Spec.Template = podTemplateSpec

	return daemonSet, nil
}

func (r *RuntimeReconciler) generateConfigMap(cp *habanalabsv1.ClusterPolicy) (*corev1.ConfigMap, error) {
	cm := models.ConfigMap(cp, r.component, r.namespace)

	engineConfiguration, err := r.getEngineConfiguration(cp)
	if err != nil {
		return nil, err
	}

	engineContainerRuntime := cmp.Or(cp.Spec.Runtime.Configuration.EngineContainerRuntimeConfiguration, engineConfiguration.Configuration)

	data := map[string]string{
		"engine_container_runtime": engineContainerRuntime,
		"habana_container_runtime": cp.Spec.Runtime.Configuration.HabanaContainerRuntimeConfiguration,
	}

	maps.Copy(data, engineConfiguration.ExtraFiles)
	cm.Data = data

	return cm, nil
}

func (r *RuntimeReconciler) getEngineConfiguration(cp *habanalabsv1.ClusterPolicy) (engineConfiguration, error) {
	engine := cp.Spec.Runtime.Configuration.ContainerEngine
	var engineConfiguration engineConfiguration
	engineTemplateBytes, err := fs.ReadFile(engineTemplates, fmt.Sprintf("engine_runtime_configurations/%s.yaml", engine))
	if err != nil {
		return engineConfiguration, err
	}
	err = yaml.Unmarshal(engineTemplateBytes, &engineConfiguration)
	if err != nil {
		return engineConfiguration, err
	}

	if cp.Spec.Runtime.Configuration.ContainerRuntimeConfigurationPath != "" {
		engineConfiguration.Path = cp.Spec.Runtime.Configuration.ContainerRuntimeConfigurationPath
	}

	templateVars := map[string]string{
		"path":         engineConfiguration.Path,
		"binariesPath": r.getBinariesPath(),
	}

	engineConfiguration.InstallationScript, err = r.parseTemplatedField(engineConfiguration.InstallationScript, templateVars)
	if err != nil {
		return engineConfiguration, err
	}
	engineConfiguration.RemovalScript, err = r.parseTemplatedField(engineConfiguration.RemovalScript, templateVars)
	if err != nil {
		return engineConfiguration, err
	}
	engineConfiguration.Configuration, err = r.parseTemplatedField(engineConfiguration.Configuration, templateVars)
	if err != nil {
		return engineConfiguration, err
	}

	for item := range engineConfiguration.ExtraFiles {
		parsedItem, err := r.parseTemplatedField(engineConfiguration.ExtraFiles[item], templateVars)
		if err != nil {
			return engineConfiguration, err
		}
		engineConfiguration.ExtraFiles[item] = parsedItem
	}

	return engineConfiguration, nil
}

func (r *RuntimeReconciler) parseTemplatedField(field string, templateVars map[string]string) (string, error) {
	tmpl, err := template.New("template").Parse(field)
	if err != nil {
		return "", err
	}

	var parsedResult bytes.Buffer
	err = tmpl.Execute(&parsedResult, templateVars)
	if err != nil {
		return "", err
	}

	return parsedResult.String(), nil
}

func (r *RuntimeReconciler) getBinariesPath() string {
	if r.isOpenshift {
		return "/usr/local/habana/bin"
	}
	return "/usr/bin"
}

func (r *RuntimeReconciler) waitUntilDaemonSetDeleted(ctx context.Context, ds *v1.DaemonSet) error {
	for {
		daemonSetStatus, err := getDaemonSetStatus(ctx, r.client, ds)
		if err != nil {
			return err
		}
		if daemonSetStatus == "Not exists" {
			return nil
		}
		time.Sleep(5 * time.Second)
	}
}
