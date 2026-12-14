// Copyright Istio Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pkg

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"

	"istio.io/istio/pkg/log"
	"istio.io/release-builder/pkg/model"
	"istio.io/release-builder/pkg/util"
)

// Sources will copy all dependencies require, pulling from Github if required, and set up the working tree.
// This includes locally tagging all git repos with the version being built, so that the right version is present in binaries.
func Sources(manifest model.Manifest) error {
	// Clone istio first, as it is needed to determine which other dependencies to use
	if err := cloneRepo(manifest, "istio", manifest.Dependencies.Istio); err != nil {
		return err
	}

	for repo, dependency := range manifest.Dependencies.Get() {
		if repo == "istio" || repo == "envoy" {
			continue
		}
		if dependency == nil {
			log.Warnf("skipping clone of missing dependency: %v", repo)
			continue
		}
		if err := cloneRepo(manifest, repo, dependency); err != nil {
			return err
		}
	}

	// Clone envoy at the end. It needs proxy repo to determine its SHA.
	if manifest.Dependencies.Envoy != nil {
		if err := cloneRepo(manifest, "envoy", manifest.Dependencies.Envoy); err != nil {
			return err
		}
	}

	return nil
}

func cloneRepo(manifest model.Manifest, repo string, dependency *model.Dependency) error {
	src := path.Join(manifest.SourceDir(), repo)
	// Fetch the dependency
	if err := util.Clone(repo, *dependency, src); err != nil {
		return fmt.Errorf("failed to resolve %+v: %v", dependency, err)
	}
	log.Infof("Resolved %v", repo)
	// Also copy it to the working directory
	if err := util.CopyDir(src, manifest.RepoDir(repo)); err != nil {
		return fmt.Errorf("failed to copy dependency %v to working directory: %v", repo, err)
	}
	// Tag the repo. This allows the build process to look at the git tag for version information
	if err := TagRepo(manifest, manifest.RepoDir(repo), dependency.GoVersionEnabled); err != nil {
		return fmt.Errorf("failed to tag repo %v: %v", repo, err)
	}
	return nil
}

// The release expects a working directory with:
// * sources/ contains all of the sources to build from. These should not be modified
// * work/ initially contains all the sources, but may be modified during the build
// * out/ contains all final artifacts
func SetupWorkDir(dir string) error {
	if err := os.MkdirAll(path.Join(dir, "sources"), 0o750); err != nil {
		return fmt.Errorf("failed to set up working directory: %v", err)
	}
	if err := os.MkdirAll(path.Join(dir, "work"), 0o750); err != nil {
		return fmt.Errorf("failed to set up working directory: %v", err)
	}
	if err := os.MkdirAll(path.Join(dir, "out"), 0o750); err != nil {
		return fmt.Errorf("failed to set up working directory: %v", err)
	}
	return nil
}

// TagRepo tags a given git repo with the version from the manifest.
// If goVersionEnabled is set, it also adds the Go module style tag (v1.2.3). Go reads this tag
// at build time and stamps it as the main module version in the binaries' build info.
func TagRepo(manifest model.Manifest, repo string, goVersionEnabled bool) error {
	headSha, err := GetSha(repo, "HEAD")
	if err != nil {
		return fmt.Errorf("failed to get HEAD SHA: %v", err)
	}
	tags := []string{manifest.Version}
	if goVersionEnabled && !strings.HasPrefix(manifest.Version, "v") {
		if goVersion, ok := util.GoVersion(manifest.Version); ok {
			tags = append(tags, goVersion)
		} else {
			log.Infof("Version %v is not a strict semantic version, skipping Go version tag", manifest.Version)
		}
	}
	for _, tag := range tags {
		currentTagSha, _ := GetSha(repo, tag)
		if currentTagSha != "" {
			if currentTagSha == headSha {
				log.Infof("Tag %v already exists, but points to the right place.", tag)
				continue
			}
			return fmt.Errorf("tag %v already exists, retagging would move from %v to %v", tag, currentTagSha, headSha)
		}
		cmd := util.VerboseCommand("git", "tag", "--no-sign", tag)
		cmd.Dir = repo
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

// GetSha returns the SHA for a given reference, or error if sha is not found
func GetSha(repo string, ref string) (string, error) {
	buf := bytes.Buffer{}
	cmd := exec.Command("git", "rev-list", "-n", "1", ref)
	cmd.Stdout = &buf
	cmd.Dir = repo
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// StandardizeManifest will convert a manifest to a fixed SHA, rather than a branch
// This allows outputting the exact version used after the build is complete
func StandardizeManifest(manifest *model.Manifest) error {
	for repo, dep := range manifest.Dependencies.Get() {
		if dep == nil {
			continue
		}
		sha, err := GetSha(manifest.RepoDir(repo), "HEAD")
		if err != nil {
			return fmt.Errorf("failed to get SHA for %v: %v", repo, err)
		}
		newDep := model.Dependency{
			Sha:              strings.TrimSpace(sha),
			GoVersionEnabled: dep.GoVersionEnabled,
		}
		manifest.Dependencies.Set(repo, newDep)
	}
	return nil
}
