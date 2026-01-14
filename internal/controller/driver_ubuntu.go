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

func (r *DriverReconciler) getUbuntuVolumeMounts() []corev1.VolumeMount {
	return []corev1.VolumeMount{
		{
			Name:      "shared-volume",
			MountPath: "/shared",
			ReadOnly:  false,
		},
		{
			Name:      "apt",
			MountPath: "/host/etc/apt",
			ReadOnly:  true,
		},
		{
			Name:      "keyrings",
			MountPath: "/usr/share/keyrings",
			ReadOnly:  true,
		},
		{
			Name:      "lib-firmware",
			MountPath: "/lib/firmware",
			ReadOnly:  false,
		},
	}
}

func (r *DriverReconciler) getUbuntuVolumes() []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "shared-volume",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
		{
			Name: "apt",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/etc/apt",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "keyrings",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/usr/share/keyrings",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
		{
			Name: "lib-firmware",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/lib/firmware",
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
	}
}

func (r *DriverReconciler) getUbuntuInstallerCommand(cp *habanalabsv1.ClusterPolicy) string {
	externalPortsCommand := r.getInitContainerExternalPortsCommand(cp)
	envDevSettingsCommand := r.getEnvDevSettingsCommand(cp)
	flushFirmwareCommand := r.getInitContainerFirmwareFlushCommand(cp)
	requiredPackages := []string{
		"apt-utils",
		"build-essential",
		"ca-certificates",
		"curl",
		"git",
		"gnupg2",
		"iproute2",
		"udev",
		"wget",
	}
	args := fmt.Sprintf(`/bin/rm -rf /etc/apt/*;
/bin/cp -rf /host/etc/apt/* /etc/apt;
apt update;
apt-get install -y --no-install-recommends %s;
/lib/systemd/systemd-udevd --daemon && udevadm control --reload-rules;
%s;
%s;
%s;
/usr/bin/habanalabs-installer.sh install --type k8s -y -v;
%s;
kill -SIGHUP $(pidof kubelet);
echo "Finished installing habanalabs drivers"`,
		strings.Join(requiredPackages, " "),
		envDevSettingsCommand,
		r.getInstallerScriptCopyCmd(),
		flushFirmwareCommand,
		externalPortsCommand)

	return args
}
