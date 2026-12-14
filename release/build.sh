#!/bin/bash

# Copyright Istio Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#    http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

WD=$(dirname "$0")
WD=$(cd "$WD"; pwd)
ROOT=$(dirname "$WD")

# Ensure we are running from the repo root
cd "${ROOT}"

set -eu
set +x

# Where to push images
PRERELEASE_DOCKER_HUB=${PRERELEASE_DOCKER_HUB:-ghcr.io/istio/prerelease-testing}
R2_BUCKET=${R2_BUCKET:-istio-prerelease/prerelease}
R2_HELM_BUCKET=${R2_HELM_BUCKET:-istio-prerelease/charts}
R2_HELM_URL=${R2_HELM_URL:-https://blob.istio.io/istio-prerelease/charts}
COSIGN_KEY=${COSIGN_KEY:-}
GITHUB_ORG=${GITHUB_ORG:-istio}
ARCH=${ARCH:-linux/amd64,linux/arm64}
ARCHS=$(echo "[$ARCH]" | sed 's/, */, /g')

if [[ -n ${ISTIO_ENVOY_BASE_URL:-} ]]; then
  PROXY_OVERRIDE="proxyOverride: ${ISTIO_ENVOY_BASE_URL}"
fi

# this is just which version to embed in the Helm charts
DOCKER_HUB=${DOCKER_HUB:-docker.io/istio}

# When set, we skip the actual build, scan base images, and create and push new ones if needed.
BUILD_BASE_IMAGES=${BUILD_BASE_IMAGES:=false}

VERSION=${VERSION:-$(cat "${WD}/trigger-build")}

WORK_DIR="$(mktemp -d)/build"
mkdir -p "${WORK_DIR}"

MANIFEST=$(cat <<EOF
version: "${VERSION}"
docker: "${DOCKER_HUB}"
directory: "${WORK_DIR}"
architectures: ${ARCHS}
dependencies:
${DEPENDENCIES:-$(cat <<EOD
  istio:
    goversionenabled: true
    git: https://github.com/${GITHUB_ORG}/istio
    branch: release-1.32
  api:
    git: https://github.com/${GITHUB_ORG}/api
    auto: modules
    goversionenabled: true
  proxy:
    git: https://github.com/${GITHUB_ORG}/proxy
    auto: deps
  ztunnel:
    git: https://github.com/${GITHUB_ORG}/ztunnel
    auto: deps
  client-go:
    git: https://github.com/${GITHUB_ORG}/client-go
    auto: modules
    goversionenabled: true
  test-infra:
    git: https://github.com/${GITHUB_ORG}/test-infra
    branch: master
  tools:
    git: https://github.com/${GITHUB_ORG}/tools
    branch: release-1.32
  envoy:
    git: https://github.com/envoyproxy/envoy
    auto: proxy_workspace
  release-builder:
    git: https://github.com/${GITHUB_ORG}/release-builder
    branch: release-1.32
EOD
)}
dashboards:
  istio-extension-dashboard: 13277
  istio-mesh-dashboard: 7639
  istio-performance-dashboard: 11829
  istio-service-dashboard: 7636
  istio-workload-dashboard: 7630
  pilot-dashboard: 7645
  ztunnel-dashboard: 21306
${PROXY_OVERRIDE:-}
EOF
)

# This command will will invoke istio make rules that parse the CF_CREDENTIALS env var and use them to authenticate to S3 endpoints.
# Useful when PROXY_OVERRIDE is set to s3://...
go run main.go build --manifest <(echo "${MANIFEST}")

go run main.go validate --release "${WORK_DIR}/out"

# This requires us to grab the cosign key, and we want to use our workload identity credentials, rather than the r2 AWS_* credentials.
go run main.go publish --release "${WORK_DIR}/out" \
  --cosignkey "${COSIGN_KEY:-}" \
  --dockerhub "${PRERELEASE_DOCKER_HUB}" \
  --dockertags "${VERSION}"

ENDPOINT="$(echo "${CF_PRERELEASE_CREDENTIALS}" | jq -r '.endpoint' | tr -d '\n')"
AWS_ACCESS_KEY_ID="$(echo "${CF_PRERELEASE_CREDENTIALS}" | jq -r '.access_key' | tr -d '\n')" \
  AWS_SECRET_ACCESS_KEY="$(echo "${CF_PRERELEASE_CREDENTIALS}" | jq -r '.secret_key' | tr -d '\n')" \
  AWS_REGION="$(echo "${CF_PRERELEASE_CREDENTIALS}" | jq -r '.region' | tr -d '\n')" \
  AWS_SESSION_TOKEN="$(echo "${CF_PRERELEASE_CREDENTIALS}" | jq -r '.session_token' | tr -d '\n')" \
  go run main.go publish --release "${WORK_DIR}/out" \
  --s3bucket "${R2_BUCKET}" \
  --s3helmbucket "${R2_HELM_BUCKET}" \
  --s3helmurl "${R2_HELM_URL}" \
  --helmhub "${PRERELEASE_DOCKER_HUB}/charts" \
  --s3-base-endpoint "${ENDPOINT}"
