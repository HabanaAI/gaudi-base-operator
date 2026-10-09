# Copyright (c) 2024 Intel Corporation
# SPDX-License-Identifier: Apache-2.0

FROM golang:1.26.7 AS golang
FROM gcr.io/distroless/static:nonroot AS distroless
FROM registry.access.redhat.com/ubi9/ubi-micro:latest as ubi9-base

FROM golang AS workspace
ARG HTTP_PROXY=""
ARG HTTPS_PROXY=""
ARG NO_PROXY=""
ENV http_proxy=${HTTP_PROXY}
ENV https_proxy=${HTTPS_PROXY}
ENV no_proxy=${NO_PROXY}
ENV HTTP_PROXY=${HTTP_PROXY}
ENV HTTPS_PROXY=${HTTPS_PROXY}
ENV NO_PROXY=${NO_PROXY}
ARG REMOTE_USER=user-name-goes-here
ARG REMOTE_UID=1000
ARG REMOTE_GID=$REMOTE_UID
RUN getent group ${REMOTE_GID} > /dev/null 2>&1 || groupadd --gid ${REMOTE_GID} ${REMOTE_USER}
RUN useradd --uid $REMOTE_UID --gid $REMOTE_GID -m $REMOTE_USER

FROM golang AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /workspace
COPY go.mod go.mod
COPY go.sum go.sum
# cache deps before building and copying source so that we don't need to re-download as much
# and so that source changes don't invalidate our downloaded layer
RUN go mod download
COPY cmd/main.go cmd/main.go
COPY api/ api/
COPY internal/ internal/
ENV GCFLAGS="all=-spectre=all -N -l"
ENV ASMFLAGS=""
ENV LDFLAGS="all=-s -w"
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build ${GOFLAGS} -trimpath -mod=readonly -gcflags="${GCFLAGS}" -asmflags="${ASMFLAGS}" -ldflags="${LDFLAGS}" -a -o manager cmd/main.go
RUN go get github.com/google/go-licenses && \
    go run github.com/google/go-licenses save ./... --save_path=licenses || true
ENV CHECKSEC_REF="No RELRO,No Canary found,NX enabled,No PIE,N/A,N/A,No Symbols,N/A,0,0"
RUN apt-get update -y && apt-get --no-install-recommends -y install file && \
    wget -q https://raw.githubusercontent.com/slimm609/checksec/refs/heads/main/checksec.bash -O checksec && \
    chmod +x checksec && \
    ./checksec --file=/workspace/manager --output=csv | grep -q "${CHECKSEC_REF}"

FROM ubi9-base AS ubi9
ARG VERSION=""
ARG BUILD_DATE=""
WORKDIR /
COPY --from=builder /workspace/manager .
COPY --from=builder /workspace/licenses /licenses
COPY LICENSE /licenses/intel-gaudi-base-operator/LICENSE
USER 65532:65532
ENTRYPOINT ["/manager"]
LABEL created="${BUILD_DATE}"
LABEL summary="Intel Gaudi Base Operator for Kubernetes"
LABEL description="Intel Gaudi Base Operator automates the management of all necessary Intel Gaudi software components on a Kubernetes cluster."
LABEL licenses="Apache-2.0"
LABEL source=https://github.com/HabanaAI/gaudi-base-operator
LABEL name="Intel Gaudi Base Operator for Kubernetes"
LABEL vendor="Intel Corp."
LABEL version="${VERSION}"
LABEL release="${VERSION}"

FROM distroless AS production
ARG VERSION=""
ARG BUILD_DATE=""
WORKDIR /
COPY --from=builder /workspace/manager .
COPY --from=builder /workspace/licenses /licenses
COPY LICENSE /licenses/intel-gaudi-base-operator/LICENSE
USER 65532:65532
ENTRYPOINT ["/manager"]
LABEL org.opencontainers.image.vendor="Intel Corp."
LABEL org.opencontainers.image.title="Intel Gaudi Base Operator for Kubernetes"
LABEL org.opencontainers.image.description="Intel Gaudi Base Operator automates the management of all necessary Intel Gaudi software components on a Kubernetes cluster."
LABEL org.opencontainers.image.version="${VERSION}"
LABEL org.opencontainers.image.created="${BUILD_DATE}"
LABEL org.opencontainers.image.source=https://github.com/HabanaAI/gaudi-base-operator
LABEL org.opencontainers.image.licenses="Apache-2.0"
