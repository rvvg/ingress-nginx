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

package redirect

import (
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	networking "k8s.io/api/networking/v1"

	"k8s.io/ingress-nginx/internal/ingress/annotations/parser"
	"k8s.io/ingress-nginx/internal/ingress/errors"
	"k8s.io/ingress-nginx/internal/ingress/resolver"
)

const (
	defRedirectURL = "http://some-site.com"
)

func TestPermanentRedirectWithDefaultCode(t *testing.T) {
	rp := NewParser(resolver.Mock{})
	if rp == nil {
		t.Fatalf("Expected a parser.IngressAnnotation but returned nil")
	}

	ing := new(networking.Ingress)

	data := make(map[string]string, 1)
	data[parser.GetAnnotationWithPrefix(permanentRedirectAnnotation)] = defRedirectURL
	ing.SetAnnotations(data)

	i, err := rp.Parse(ing)
	if err != nil {
		t.Errorf("Unexpected error with ingress: %v", err)
	}
	redirect, ok := i.(*Config)
	if !ok {
		t.Errorf("Expected a Redirect type")
	}
	if redirect.URL != defRedirectURL {
		t.Errorf("Expected %v as redirect but returned %s", defRedirectURL, redirect.URL)
	}
	if redirect.Code != defaultPermanentRedirectCode {
		t.Errorf("Expected %v as redirect to have a code %d but had %d", defRedirectURL, defaultPermanentRedirectCode, redirect.Code)
	}
}

func TestPermanentRedirectWithCustomCode(t *testing.T) {
	rp := NewParser(resolver.Mock{})
	if rp == nil {
		t.Fatalf("Expected a parser.IngressAnnotation but returned nil")
	}

	testCases := map[string]struct {
		input        int
		expectOutput int
	}{
		"valid code":   {http.StatusPermanentRedirect, http.StatusPermanentRedirect},
		"invalid code": {http.StatusTeapot, defaultPermanentRedirectCode},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			ing := new(networking.Ingress)

			data := make(map[string]string, 2)
			data[parser.GetAnnotationWithPrefix(permanentRedirectAnnotation)] = defRedirectURL
			data[parser.GetAnnotationWithPrefix(permanentRedirectAnnotationCode)] = strconv.Itoa(tc.input)
			ing.SetAnnotations(data)

			i, err := rp.Parse(ing)
			if err != nil {
				t.Errorf("Unexpected error with ingress: %v", err)
			}
			redirect, ok := i.(*Config)
			if !ok {
				t.Errorf("Expected a redirect Config type")
			}
			if redirect.URL != defRedirectURL {
				t.Errorf("Expected %v as redirect but returned %s", defRedirectURL, redirect.URL)
			}
			if redirect.Code != tc.expectOutput {
				t.Errorf("Expected %v as redirect to have a code %d but had %d", defRedirectURL, tc.expectOutput, redirect.Code)
			}
		})
	}
}

func TestTemporalRedirectWithDefaultCode(t *testing.T) {
	rp := NewParser(resolver.Mock{})
	if rp == nil {
		t.Fatalf("Expected a parser.IngressAnnotation but returned nil")
	}

	ing := new(networking.Ingress)

	data := make(map[string]string, 1)
	data[parser.GetAnnotationWithPrefix(fromToWWWRedirAnnotation)] = "true"
	data[parser.GetAnnotationWithPrefix(temporalRedirectAnnotation)] = defRedirectURL
	ing.SetAnnotations(data)

	i, err := rp.Parse(ing)
	if err != nil {
		t.Errorf("Unexpected error with ingress: %v", err)
	}
	redirect, ok := i.(*Config)
	if !ok {
		t.Errorf("Expected a Redirect type")
	}
	if redirect.URL != defRedirectURL {
		t.Errorf("Expected %v as redirect but returned %s", defRedirectURL, redirect.URL)
	}
	if redirect.Code != http.StatusFound {
		t.Errorf("Expected %v as redirect to have a code %d but had %d", defRedirectURL, http.StatusFound, redirect.Code)
	}
}

func TestTemporalRedirectWithCustomCode(t *testing.T) {
	rp := NewParser(resolver.Mock{})
	if rp == nil {
		t.Fatalf("Expected a parser.IngressAnnotation but returned nil")
	}

	testCases := map[string]struct {
		input        int
		expectOutput int
	}{
		"valid code":   {http.StatusTemporaryRedirect, http.StatusTemporaryRedirect},
		"invalid code": {http.StatusTeapot, http.StatusFound},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			ing := new(networking.Ingress)

			data := make(map[string]string, 2)
			data[parser.GetAnnotationWithPrefix(fromToWWWRedirAnnotation)] = "true"
			data[parser.GetAnnotationWithPrefix(temporalRedirectAnnotation)] = defRedirectURL
			data[parser.GetAnnotationWithPrefix(temporalRedirectAnnotationCode)] = strconv.Itoa(tc.input)
			ing.SetAnnotations(data)

			i, err := rp.Parse(ing)
			if err != nil {
				t.Errorf("Unexpected error with ingress: %v", err)
			}
			redirect, ok := i.(*Config)
			if !ok {
				t.Errorf("Expected a Redirect type")
			}
			if redirect.URL != defRedirectURL {
				t.Errorf("Expected %v as redirect but returned %s", defRedirectURL, redirect.URL)
			}
			if redirect.Code != tc.expectOutput {
				t.Errorf("Expected %v as redirect to have a code %d but had %d", defRedirectURL, tc.expectOutput, redirect.Code)
			}
		})
	}
}

func TestIsValidURL(t *testing.T) {
	invalid := "ok.com"
	urlParse, err := url.Parse(invalid)
	if err != nil {
		t.Errorf("unexpected error %v", err)
	}

	expected := errors.Errorf("only http and https are valid protocols (%v)", urlParse.Scheme)
	err = isValidURL(invalid)
	if reflect.DeepEqual(expected.Error, err.Error) {
		t.Errorf("expected '%v' but got '%v'", expected, err)
	}

	valid := "http://ok.com"
	err = isValidURL(valid)
	if err != nil {
		t.Errorf("expected nil but got %v", err)
	}
}

func TestParseAnnotations(t *testing.T) {
	ing := new(networking.Ingress)

	data := map[string]string{}
	data[parser.GetAnnotationWithPrefix(relativeRedirectsAnnotation)] = "true"
	ing.SetAnnotations(data)

	_, err := NewParser(&resolver.Mock{}).Parse(ing)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// test ingress using the annotation without a TLS section
	_, err = NewParser(&resolver.Mock{}).Parse(ing)
	if err != nil {
		t.Errorf("unexpected error parsing ingress with relative-redirects")
	}
}

func TestValidateRedirectURL(t *testing.T) {
	valid := []string{
		"https://example.com",
		"https://example.com$request_uri",
		"https://www.example.com/$request_uri",
		"$scheme://example.com$request_uri",
		"https://$1.toolforge.org/$3$is_args$args",
		"https://redirect-target.com/v2/$1?mode=legacy",
		"https://example.com/$1/en/page/$2",
		"https://www.example.com/?key=value%20space",
		"/backoffice/#/ext/bopl/licensee/frontend/new/#/decommissioned",
		"https://example.com/?a=$arg_lang&ref=$http_referer",
		"https://user@example.com/+path!",
		"http://example.com:$server_port/%2Fa%c3%A9",
		"https://example.com/#fragment",
	}
	for _, v := range valid {
		if err := validateRedirectURL(v); err != nil {
			t.Errorf("expected %q to be valid: %v", v, err)
		}
	}

	invalid := []string{
		"https://example.com/ path",
		"https://example.com/;return 200",
		"https://example.com/${request_uri}",
		"https://example.com/'x'",
		`https://example.com/"x"`,
		"https://example.com/\nreturn 200",
		"https://example.com/$",
		"https://example.com/$unknown_variable",
		"https://example.com/$http_",
		"https://example.com/{x}",
		"#/fragment",
		"https://example.com/%zz",
		"https://example.com/%4",
		"https://example.com/%",
		"https://example.com/%%41",
		"https://example.com/$0",
	}
	for _, v := range invalid {
		if err := validateRedirectURL(v); err == nil {
			t.Errorf("expected %q to be invalid", v)
		}
	}
}

func TestIsValidURLWithVariables(t *testing.T) {
	valid := []string{
		"$scheme://example.com$request_uri",
		"http://example.com:$server_port/path",
		"https://example.com/%zz",
		"HTTPS://example.com",
	}
	for _, v := range valid {
		if err := isValidURL(v); err != nil {
			t.Errorf("expected %q to be valid: %v", v, err)
		}
	}

	invalid := []string{
		"ftp://example.com",
		"/relative/path",
		"$host/path",
		"example.com",
	}
	for _, v := range invalid {
		if err := isValidURL(v); err == nil {
			t.Errorf("expected %q to be invalid", v)
		}
	}
}

func TestUsesDecodedPath(t *testing.T) {
	tests := map[string]bool{
		"https://example.com":                      false,
		"https://example.com$request_uri":          false,
		"https://example.com/?a=$arg_uri&b=$args":  false,
		"https://example.com$uri":                  true,
		"https://example.com$document_uri$is_args": true,
		"https://example.com/$1/page":              true,
		"https://$host/$2":                         true,
	}
	for url, expected := range tests {
		if got := UsesDecodedPath(url); got != expected {
			t.Errorf("UsesDecodedPath(%q) = %v, expected %v", url, got, expected)
		}
	}
}
