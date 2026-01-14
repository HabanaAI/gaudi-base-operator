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
	"embed"
	"fmt"
	"slices"
	"sort"
	"strings"

	rbac_v1 "k8s.io/api/rbac/v1"

	prometheus_v1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"

	"k8s.io/apimachinery/pkg/runtime/serializer/json"
	"k8s.io/kubectl/pkg/scheme"
)

//go:embed assets/*
var templates embed.FS

type Resources struct {
	Role           rbac_v1.Role
	RoleBinding    rbac_v1.RoleBinding
	ServiceMonitor prometheus_v1.ServiceMonitor
	count          int
}

func LoadResources(component string, isOpenShift bool) Resources {
	res := Resources{}

	supportedEnvs := []string{}
	if isOpenShift {
		supportedEnvs = append(supportedEnvs, "openshift")
	}

	assets := loadAssets(component, supportedEnvs)
	serializer := json.NewSerializerWithOptions(
		json.DefaultMetaFactory,
		scheme.Scheme,
		scheme.Scheme,
		json.SerializerOptions{Yaml: true, Pretty: false, Strict: false},
	)
	for _, asset := range assets {
		asset_content := readFile(asset)
		_, gvk, err := serializer.Decode(asset_content, nil, nil)
		if err != nil {
			panic(err)
		}

		resource := gvk.Group + "/" + gvk.Version + "/" + gvk.Kind
		err = nil
		switch resource {
		case "rbac.authorization.k8s.io/v1/Role":
			_, _, err = serializer.Decode(asset_content, nil, &res.Role)
		case "rbac.authorization.k8s.io/v1/RoleBinding":
			_, _, err = serializer.Decode(asset_content, nil, &res.RoleBinding)
		case "monitoring.coreos.com/v1/ServiceMonitor":
			_, _, err = serializer.Decode(asset_content, nil, &res.ServiceMonitor)
		default:
			panic("Unknown resource: " + resource)
		}
		if err != nil {
			panic("resource conversion failed: " + err.Error())
		}

		res.count++
	}

	return res
}

func (r *Resources) Count() int {
	return r.count
}

func loadAssets(component string, supportedEnvs []string) []string {
	assetsDir := "assets/" + component
	assets, err := templates.ReadDir(assetsDir)
	if err != nil {
		panic(err)
	}

	assetNames := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.IsDir() {
			continue
		}

		parts := strings.Split(asset.Name(), ".")
		if len(parts) == 3 && !slices.Contains(supportedEnvs, parts[1]) {
			continue
		}
		assetNames = append(assetNames, fmt.Sprintf("%s/%s", assetsDir, asset.Name()))
	}

	sort.Strings(assetNames)
	return assetNames
}

func readFile(asset string) []byte {
	assetContent, err := templates.ReadFile(asset)
	if err != nil {
		panic(err)
	}

	return assetContent
}
