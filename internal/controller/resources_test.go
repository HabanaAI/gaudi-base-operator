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
	"testing"
)

func TestLoadAssets(t *testing.T) {
	component := "metric-exporter"
	supportedEnvs := []string{"openshift"}

	assets := loadAssets(component, supportedEnvs)
	if len(assets) == 0 {
		t.Errorf("Expected assets to be loaded, but got none")
	}
}

func TestReadFile(t *testing.T) {
	asset := "assets/metric-exporter/0100_prom_role.openshift.yaml"

	content := readFile(asset)
	if len(content) == 0 {
		t.Errorf("Expected file content, but got empty")
	}
}

func TestLoadResources(t *testing.T) {
	component := "metric-exporter"
	isOpenShift := true

	resources := LoadResources(component, isOpenShift)
	if resources.Count() != 2 {
		t.Errorf("Expected resources to be loaded, but got none")
	}
}
