/*
Copyright 2018 The Kubernetes Authors.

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

package annotations

import (
	"crypto/tls"
	"net/http"
	"strings"

	"github.com/onsi/ginkgo/v2"
	"github.com/stretchr/testify/assert"

	"k8s.io/ingress-nginx/test/e2e/framework"
)

var _ = framework.DescribeAnnotation("app-root", func() {
	f := framework.NewDefaultFramework("approot")

	ginkgo.BeforeEach(func() {
		f.NewEchoDeployment()
	})

	ginkgo.It("should redirect to /foo", func() {
		host := "approot.bar.com"

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/app-root": "/foo",
		}

		ing := framework.NewSingleIngress(host, "/", host, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, `if ($uri = /) {`) &&
					strings.Contains(server, `return 302 $scheme://$http_host/foo;`)
			})

		f.HTTPTestClient().
			GET("/").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusFound).
			Header("Location").Equal("http://approot.bar.com/foo")
	})

	ginkgo.It("should redirect to /foo over HTTPS directly when the host redirects to HTTPS", func() {
		host := "approot-tls.bar.com"

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/app-root": "/foo",
		}

		ing := framework.NewSingleIngressWithTLS(host, "/", host, []string{host}, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		_, err := framework.CreateIngressTLSSecret(f.KubeClientSet,
			ing.Spec.TLS[0].Hosts,
			ing.Spec.TLS[0].SecretName,
			ing.Namespace)
		assert.Nil(ginkgo.GinkgoT(), err)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, `return 302 $app_root_redirect_base/foo;`)
			})

		ginkgo.By("sending a plain HTTP request")
		f.HTTPTestClient().
			GET("/").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusFound).
			Header("Location").Equal("https://approot-tls.bar.com/foo")

		ginkgo.By("sending an HTTPS request with a port in the Host header")
		f.HTTPTestClientWithTLSConfig(&tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // Ignore the gosec error in testing
			ServerName:         host,
		}).
			GET("/").
			WithURL(f.GetURL(framework.HTTPS)).
			WithHeader("Host", host+":8443").
			Expect().
			Status(http.StatusFound).
			Header("Location").Equal("https://approot-tls.bar.com:8443/foo")
	})
})
