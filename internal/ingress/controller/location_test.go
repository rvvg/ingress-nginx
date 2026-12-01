/*
Copyright 2026 The Kubernetes Authors.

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

	"k8s.io/ingress-nginx/pkg/apis/ingress"
)

// Only the Exact location added for a Prefix path is marked, so that a declared Exact path stays exact when the
// locations of the server become regexes (#10618).
const fooPath = "/foo"

func TestUpdateServerLocationsMarksExactFromPrefix(t *testing.T) {
	prefix := pathTypePrefix
	exact := pathTypeExact

	locations := updateServerLocations([]*ingress.Location{
		{Path: fooPath, PathType: &prefix},
		{Path: "/bar", PathType: &exact},
	})

	got := map[string]bool{}
	for _, l := range locations {
		if *l.PathType == pathTypeExact {
			got[l.Path] = l.ExactFromPrefix
		}
	}

	if fromPrefix, ok := got[fooPath]; !ok || !fromPrefix {
		t.Errorf("expected an Exact location /foo marked as added for the Prefix path, got %v", got)
	}
	if fromPrefix, ok := got["/bar"]; !ok || fromPrefix {
		t.Errorf("expected the declared Exact location /bar not to be marked, got %v", got)
	}
}

func TestLocationEqualComparesPathType(t *testing.T) {
	prefix := pathTypePrefix
	exact := pathTypeExact

	l1 := &ingress.Location{Path: fooPath, PathType: &prefix}
	l2 := &ingress.Location{Path: fooPath, PathType: &exact}
	if l1.Equal(l2) {
		t.Errorf("expected locations with different path types to differ")
	}

	l3 := &ingress.Location{Path: fooPath, PathType: &exact, ExactFromPrefix: true}
	if l2.Equal(l3) {
		t.Errorf("expected a declared Exact location and one added for a Prefix path to differ")
	}
}
