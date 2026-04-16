#!/bin/bash -e

yq eval '.clusterpolicy.image_registry = strenv(ARTIFACTORY_SERVER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.feature_discovery.runner.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/habanalabs/habanalabs-feature-discovery"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.images |= with_entries(.value["repository"] = (strenv(ARTIFACTORY_SERVER) + "/docker/" + .value.repository | sub("docker.io/", "")))' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.external_ports = true' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.hugepage = 7777' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.repo_server = "artifactory-kfs.habana-labs.com"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.repo_path = "artifactory/devops/repos"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_loader.mlnx_ofed_repo_path = "artifactory/devops/tencentos"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_runner.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/generic/habanalabs/driver-installer"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.runtime.runner.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/habanalabs/habana-container-runtime"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.device_plugin.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/habanalabs/k8s-device-plugin"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.device_plugin.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.metric_exporter.runner.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/habanalabs/metric-exporter"' -i hack/helm/values.yaml
yq eval '.clusterpolicy.bmc_monitoring.image.repository = strenv(ARTIFACTORY_SERVER) + "/docker-local/" + strenv(VERSION) + "/habanalabs/bmc-exporter"' -i hack/helm/values.yaml
