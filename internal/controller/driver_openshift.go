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
	"strings"

	habanalabsv1 "github.com/HabanaAI/habana-ai-operator/api/v1"
	ocpimagev1 "github.com/openshift/api/image/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

const (
	openshiftFirmwarePath = "/opt/lib/firmware"
)

func (r *DriverReconciler) getOpenshiftDTKImage(ctx context.Context, osTreeVersion string) (string, error) {
	imageStreamName := "driver-toolkit"
	var imageStream ocpimagev1.ImageStream
	err := r.client.Get(ctx, types.NamespacedName{Namespace: "openshift", Name: "driver-toolkit"}, &imageStream)
	if err != nil {
		return "", err
	}

	for _, tag := range imageStream.Spec.Tags {
		if tag.Name == osTreeVersion {
			return tag.From.Name, nil
		}
	}

	return "", fmt.Errorf("unable to find DTK image inside the %s imagestream", imageStreamName)
}

func (r *DriverReconciler) getOpenshiftVolumeMounts() []corev1.VolumeMount {
	return []corev1.VolumeMount{
		{
			Name:      "shared-volume",
			MountPath: "/shared",
			ReadOnly:  false,
		},
		{
			Name:      "firmware-class-path",
			MountPath: "/sys/module/firmware_class/parameters/path",
			ReadOnly:  false,
		},
		{
			Name:      "lib-firmware",
			MountPath: "/lib/firmware",
			ReadOnly:  false,
		},
	}
}

func (r *DriverReconciler) getOpenshiftVolumes() []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "shared-volume",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
		{
			Name: "firmware-class-path",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/sys/module/firmware_class/parameters/path",
					Type: ptr.To(corev1.HostPathFile),
				},
			},
		},
		{
			Name: "lib-firmware",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: openshiftFirmwarePath,
					Type: ptr.To(corev1.HostPathDirectoryOrCreate),
				},
			},
		},
	}
}

func (r *DriverReconciler) getOpenshiftInstallerCommand(cp *habanalabsv1.ClusterPolicy) string {
	updateFirmwarePathCommand := fmt.Sprintf("echo -n %s > /sys/module/firmware_class/parameters/path", openshiftFirmwarePath)
	externalPortsCommand := r.getInitContainerExternalPortsCommand(cp)
	envDevSettingsCommand := r.getEnvDevSettingsCommand(cp)
	flushFirmwareCommand := r.getInitContainerFirmwareFlushCommand(cp)
	certs_update_command := "if [ -f /etc/pki/custom-ca/tls-ca-bundle.pem ]; then cp /etc/pki/custom-ca/tls-ca-bundle.pem /etc/pki/ca-trust/source/anchors/custom-tls-ca-bundle.pem; update-ca-trust extract; fi"

	args := []string{
		certs_update_command,
		updateFirmwarePathCommand,
		"rm -f /etc/yum/vars/releasever",
		"dnf install --allowerasing -y dnf",
		"dnf install --allowerasing -y curl ethtool",
		r.getInstallerScriptCopyCmd(),
		envDevSettingsCommand,
		flushFirmwareCommand,
		"/usr/bin/habanalabs-installer.sh install --type k8s -y -v",
		externalPortsCommand,
		"kill -SIGHUP $(pidof kubelet)",
		"echo \"Finished installing habanalabs drivers\"",
	}

	return strings.Join(args, ";\n")
}
