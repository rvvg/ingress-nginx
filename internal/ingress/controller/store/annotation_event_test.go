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

package store

import (
	"strings"
	"testing"

	networking "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"

	"k8s.io/ingress-nginx/internal/ingress/annotations"
	"k8s.io/ingress-nginx/internal/ingress/annotations/parser"
	ngx_config "k8s.io/ingress-nginx/internal/ingress/controller/config"
	"k8s.io/ingress-nginx/internal/ingress/resolver"
)

// An Ingress that is ignored because of an invalid annotation must get a Warning event that names the annotation
// (#12873).
func TestSyncIngressReportsInvalidAnnotation(t *testing.T) {
	tests := map[string]struct {
		annotations   map[string]string
		riskLevel     string
		blocklist     string
		expectedInMsg string
	}{
		"risky annotation": {
			annotations: map[string]string{
				parser.GetAnnotationWithPrefix("configuration-snippet"): "more_set_headers \"X: y\";",
			},
			riskLevel:     "High",
			expectedInMsg: "configuration-snippet is too risky",
		},
		"invalid annotation value": {
			annotations: map[string]string{
				parser.GetAnnotationWithPrefix("permanent-redirect"): "https://example.com/ path",
			},
			riskLevel:     "Critical",
			expectedInMsg: "permanent-redirect",
		},
		"blocked annotation value": {
			annotations: map[string]string{
				parser.GetAnnotationWithPrefix("permanent-redirect"): "https://example.com/blocked",
			},
			riskLevel:     "Critical",
			blocklist:     "blocked",
			expectedInMsg: "blocked",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := record.NewFakeRecorder(10)
			s := &k8sStore{
				annotations:   annotations.NewAnnotationExtractor(resolver.Mock{AnnotationsRiskLevel: tc.riskLevel}),
				recorder:      recorder,
				backendConfig: ngx_config.Configuration{AnnotationValueWordBlocklist: tc.blocklist},
			}
			s.syncIngress(&networking.Ingress{
				ObjectMeta: metav1.ObjectMeta{Name: "invalid-annotation", Namespace: metav1.NamespaceDefault, Annotations: tc.annotations},
			})

			select {
			case event := <-recorder.Events:
				if !strings.HasPrefix(event, "Warning AnnotationValidationFailed") || !strings.Contains(event, tc.expectedInMsg) {
					t.Errorf("unexpected event %q, expected a warning that mentions %q", event, tc.expectedInMsg)
				}
			default:
				t.Errorf("expected a warning event")
			}
		})
	}
}
