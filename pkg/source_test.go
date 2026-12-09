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
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"istio.io/release-builder/pkg/model"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestTagRepo(t *testing.T) {
	cases := []struct {
		name      string
		version   string
		goVersion bool
		want      []string
	}{
		{"release", "1.2.3", false, []string{"1.2.3"}},
		{"release with go version", "1.2.3", true, []string{"1.2.3", "v1.2.3"}},
		{"prerelease with go version", "1.2.0-beta.0", true, []string{"1.2.0-beta.0", "v1.2.0-beta.0"}},
		{"dev build with go version", "1.2-alpha.abc123", true, []string{"1.2-alpha.abc123"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			git(t, dir, "init", "-q")
			git(t, dir, "commit", "-q", "--allow-empty", "--no-gpg-sign", "-m", "init")
			manifest := model.Manifest{Version: tt.version}

			if err := TagRepo(manifest, dir, tt.goVersion); err != nil {
				t.Fatal(err)
			}
			// Tagging again at the same commit is a no-op
			if err := TagRepo(manifest, dir, tt.goVersion); err != nil {
				t.Fatal(err)
			}
			if got := strings.Fields(git(t, dir, "tag", "--points-at", "HEAD")); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got tags %v, want %v", got, tt.want)
			}

			// Moving an existing tag is an error
			git(t, dir, "commit", "-q", "--allow-empty", "--no-gpg-sign", "-m", "next")
			if err := TagRepo(manifest, dir, tt.goVersion); err == nil {
				t.Fatal("expected error retagging a new commit")
			}
		})
	}
}
