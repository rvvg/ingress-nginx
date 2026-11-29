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
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/onsi/ginkgo/v2"
	networking "k8s.io/api/networking/v1"

	"k8s.io/ingress-nginx/test/e2e/framework"
)

const useRegexAnnotation = "nginx.ingress.kubernetes.io/use-regex"

var _ = framework.DescribeAnnotation("permanent-redirect permanent-redirect-code", func() {
	f := framework.NewDefaultFramework("redirect")

	ginkgo.It("should respond with a standard redirect code", func() {
		ginkgo.By("setting permanent-redirect annotation")

		host := "redirect"
		redirectPath := "/something"
		redirectURL := "http://redirect.example.com"

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/permanent-redirect": redirectURL,
		}

		ing := framework.NewSingleIngress(host, redirectPath, host, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, fmt.Sprintf("return 301 %s;", redirectURL))
			})

		ginkgo.By("sending request to redirected URL path")
		f.HTTPTestClient().
			GET(redirectPath).
			WithHeader("Host", host).
			Expect().
			Status(http.StatusMovedPermanently).
			Header("Location").Equal(redirectURL)
	})

	ginkgo.It("should respond with a custom redirect code", func() {
		ginkgo.By("setting permanent-redirect-code annotation")

		host := "redirect"
		redirectPath := "/something"
		redirectURL := "http://redirect.example.com"
		redirectCode := http.StatusFound

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/permanent-redirect":      redirectURL,
			"nginx.ingress.kubernetes.io/permanent-redirect-code": strconv.Itoa(redirectCode),
		}

		ing := framework.NewSingleIngress(host, redirectPath, host, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, fmt.Sprintf("return %d %s;", redirectCode, redirectURL))
			})

		ginkgo.By("sending request to redirected URL path")
		f.HTTPTestClient().
			GET(redirectPath).
			WithHeader("Host", host).
			Expect().
			Status(redirectCode).
			Header("Location").Equal(redirectURL)
	})

	ginkgo.It("should redirect to a URL with NGINX variables", func() {
		host := "redirect"
		redirectPath := "/something"
		redirectURL := "http://redirect.example.com$request_uri"

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/permanent-redirect": redirectURL,
		}

		ing := framework.NewSingleIngress(host, redirectPath, host, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, fmt.Sprintf("return 301 %s;", redirectURL))
			})

		ginkgo.By("sending request to redirected URL path")
		f.HTTPTestClient().
			GET(redirectPath+"/page").
			WithQuery("a", "b").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusMovedPermanently).
			Header("Location").Equal("http://redirect.example.com/something/page?a=b")
	})

	ginkgo.It("should reject a CR or LF in the decoded path of a redirect", func() {
		host := "redirect"
		redirectPath := "/something"
		redirectURL := "http://redirect.example.com$uri$is_args$args"

		annotations := map[string]string{
			"nginx.ingress.kubernetes.io/permanent-redirect": redirectURL,
		}

		ing := framework.NewSingleIngress(host, redirectPath, host, f.Namespace, framework.EchoService, 80, annotations)
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, `if ($redirect_uri_has_crlf) {`) &&
					strings.Contains(server, fmt.Sprintf("return 301 %s;", redirectURL))
			})

		ginkgo.By("sending a request without CR or LF")
		f.HTTPTestClient().
			GET(redirectPath+"/page").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusMovedPermanently).
			Header("Location").Equal("http://redirect.example.com/something/page")

		// The client percent-encodes the path, so the request line carries "%0D%0A".
		ginkgo.By("sending a request with an encoded CR LF in the path")
		f.HTTPTestClient().
			GET(redirectPath+"/page\r\nSet-Cookie: injected=1").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusBadRequest).
			Header("Set-Cookie").Empty()
	})

	ginkgo.It("should keep the regex captures of the location in a redirect", func() {
		host := "redirect"
		redirectURL := "http://redirect.example.com$1"

		annotations := map[string]string{
			useRegexAnnotation: enableAnnotation,
			"nginx.ingress.kubernetes.io/permanent-redirect": redirectURL,
		}

		ing := framework.NewSingleIngress(host, "/capture(/.*)", host, f.Namespace, framework.EchoService, 80, annotations)
		implementationSpecific := networking.PathTypeImplementationSpecific
		ing.Spec.Rules[0].HTTP.Paths[0].PathType = &implementationSpecific
		f.EnsureIngress(ing)

		f.WaitForNginxServer(host,
			func(server string) bool {
				return strings.Contains(server, `if ($redirect_uri_has_crlf) {`) &&
					strings.Contains(server, fmt.Sprintf("return 301 %s;", redirectURL))
			})

		ginkgo.By("sending a request that the location regex captures")
		f.HTTPTestClient().
			GET("/capture/some/page").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusMovedPermanently).
			Header("Location").Equal("http://redirect.example.com/some/page")

		ginkgo.By("sending a request with an encoded CR LF in the captured path")
		f.HTTPTestClient().
			GET("/capture/page\r\nSet-Cookie: injected=1").
			WithHeader("Host", host).
			Expect().
			Status(http.StatusBadRequest).
			Header("Set-Cookie").Empty()
	})
})
