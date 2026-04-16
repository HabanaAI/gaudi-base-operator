#!/bin/bash -e

yq eval '.clusterpolicy.feature_discovery.runner.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.driver.driver_runner.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.runtime.runner.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.device_plugin.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.metric_exporter.runner.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
yq eval '.clusterpolicy.bmc_monitoring.image.tag = strenv(VERSION) + "-" + strenv(BUILD_NUMBER)' -i hack/helm/values.yaml
