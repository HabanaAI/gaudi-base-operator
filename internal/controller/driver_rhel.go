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
	"fmt"
	"strings"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
)

func (r *DriverReconciler) getRhelVolumeMounts() []corev1.VolumeMount {
	return []corev1.VolumeMount{
		{
			Name:      "shared-volume",
			MountPath: "/shared",
			ReadOnly:  false,
		},
		{
			Name:      "yum-repos",
			MountPath: "/host/etc/yum.repos.d",
			ReadOnly:  true,
		},
		{
			Name:      "entitlement",
			MountPath: "/etc/pki/entitlement",
			ReadOnly:  true,
		},
		{
			Name:      "rhsm",
			MountPath: "/etc/rhsm",
			ReadOnly:  true,
		},
		{
			Name:      "lib-firmware",
			MountPath: "/lib/firmware",
			ReadOnly:  false,
		},
	}
}

func (r *DriverReconciler) getRhelVolumes() []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "shared-volume",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
		{
			Name: "yum-repos",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/yum.repos.d",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "entitlement",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/pki/entitlement",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "rhsm",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/rhsm",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
		{
			Name: "lib-firmware",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/lib/firmware",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
	}
}

func (r *DriverReconciler) getRhelInstallerCommand(cp *habanalabsv1.ClusterPolicy) string {
	externalPortsCommand := r.getInitContainerExternalPortsCommand(cp)
	envDevSettingsCommand := r.getEnvDevSettingsCommand(cp)
	flushFirmwareCommand := r.getInitContainerFirmwareFlushCommand(cp)
	requiredPackages := []string{
		"curl",
		"ethtool",
		"gcc-c++",
		"gcc",
		"git",
		"gnupg2",
		"iproute",
		"make",
		"wget",
	}
	certs_update_command := "if [ -f /etc/pki/custom-ca/tls-ca-bundle.pem ]; then cp /etc/pki/custom-ca/tls-ca-bundle.pem /etc/pki/ca-trust/source/anchors/custom-tls-ca-bundle.pem; update-ca-trust extract; fi"
	args := []string{
		certs_update_command,
		"/bin/cp -rf /host/etc/yum.repos.d/* /etc/yum.repos.d",
		fmt.Sprintf("dnf install -y --allowerasing %s", strings.Join(requiredPackages, " ")),
		envDevSettingsCommand,
		r.getInstallerScriptCopyCmd(),
		flushFirmwareCommand,
		"/usr/bin/habanalabs-installer.sh install --type k8s -y -v",
		externalPortsCommand,
		"kill -SIGHUP $(pidof kubelet)",
		"echo \"Finished installing habanalabs drivers\"",
	}

	return strings.Join(args, ";\n")
}
