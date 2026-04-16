#!/bin/bash -e

# Environment variables (set these if you want to override the defaults)
BIN_REPO=${BIN_REPO:-}
URL=${URL:-}
HELM_VERSION=${HELM_VERSION:-3.15.0}
KUSTOMIZE_VERSION=${KUSTOMIZE_VERSION:-5.4.1}
GO_VERSION=${GO_VERSION:-1.22.3}

# Determine URLs for downloading artifacts
if [ -n "$URL" ] && [ -n "$BIN_REPO" ]; then
  HELM_URL="${URL}:443/artifactory/${BIN_REPO}/helm/v${HELM_VERSION}/helm-v${HELM_VERSION}-linux-amd64.tar.gz"
  KUSTOMIZE_URL="${URL}:443/artifactory/${BIN_REPO}/kustomize/v${KUSTOMIZE_VERSION}/kustomize_v${KUSTOMIZE_VERSION}_linux_amd64.tar.gz"
  GO_URL="${URL}:443/artifactory/${BIN_REPO}/go/go${GO_VERSION}/go${GO_VERSION}.linux-amd64.tar.gz"
else
  HELM_URL="https://get.helm.sh/helm-v${HELM_VERSION}-linux-amd64.tar.gz"
  KUSTOMIZE_URL="https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv${KUSTOMIZE_VERSION}/kustomize_v${KUSTOMIZE_VERSION}_linux_amd64.tar.gz"
  GO_URL="https://golang.org/dl/go${GO_VERSION}.linux-amd64.tar.gz"
fi

# Update the package list
if [[ ! -f "/etc/redhat-release" ]]; then
  sudo apt-get update
fi

# Install prerequisites
if [[ -f "/etc/redhat-release" ]]; then
  sudo dnf install -y epel-release
else
  sudo apt-get install -y apt-transport-https ca-certificates curl software-properties-common
fi


# Install helm
echo "Installing Helm ${HELM_VERSION}"
wget "$HELM_URL"
tar xf "helm-v${HELM_VERSION}-linux-amd64.tar.gz" -C "/tmp"
HELM_TMP_BIN="/tmp/linux-amd64/helm"
sudo cp "$HELM_TMP_BIN" /usr/local/bin/helm
rm -rf "$HELM_TMP_BIN" "helm-v${HELM_VERSION}-linux-amd64.tar.gz"

# Verify helm installation
helm version

# Install kustomize
echo "Installing kustomize ${KUSTOMIZE_VERSION}"
curl -LO "$KUSTOMIZE_URL"
tar -zxvf "kustomize_v${KUSTOMIZE_VERSION}_linux_amd64.tar.gz"
sudo cp kustomize /usr/local/bin/
rm "kustomize_v${KUSTOMIZE_VERSION}_linux_amd64.tar.gz" kustomize

# Verify kustomize installation
kustomize version

# Install Go
echo "Installing Go ${GO_VERSION}"
curl -LO "$GO_URL"
# Remove previous Go version
sudo rm -rf /usr/local/share/go
sudo tar -C /usr/local -xzf "go${GO_VERSION}.linux-amd64.tar.gz"
sudo ln -fs /usr/local/go/bin/go /usr/local/bin/go
rm "go${GO_VERSION}.linux-amd64.tar.gz"

# Add Go to the PATH
if [ -f ~/.bashrc ]; then
  sed -i '/npu-stack/d' ~/.bashrc
fi
# echo "export PATH=$PATH:/usr/local/" >> ~/.bashrc
# source ~/.bashrc

if [[ -f /opt/gopath ]]; then
  sudo chown -R $USER:$(id -g) /opt/gopath
fi

# Verify Go installation
go version
