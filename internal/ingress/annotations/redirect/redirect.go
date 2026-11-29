/*
Copyright 2017 The Kubernetes Authors.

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
	"fmt"
	"net/http"
	"regexp"
	"strings"

	networking "k8s.io/api/networking/v1"

	"k8s.io/ingress-nginx/internal/ingress/annotations/parser"
	"k8s.io/ingress-nginx/internal/ingress/errors"
	"k8s.io/ingress-nginx/internal/ingress/resolver"
)

const (
	defaultPermanentRedirectCode = http.StatusMovedPermanently
	defaultTemporalRedirectCode  = http.StatusFound
)

// Config returns the redirect configuration for an Ingress rule
type Config struct {
	URL       string `json:"url"`
	Code      int    `json:"code"`
	FromToWWW bool   `json:"fromToWWW"`
	Relative  bool   `json:"relative"`
}

const (
	fromToWWWRedirAnnotation        = "from-to-www-redirect"
	temporalRedirectAnnotation      = "temporal-redirect"
	temporalRedirectAnnotationCode  = "temporal-redirect-code"
	permanentRedirectAnnotation     = "permanent-redirect"
	permanentRedirectAnnotationCode = "permanent-redirect-code"
	relativeRedirectsAnnotation     = "relative-redirects"
)

var redirectAnnotations = parser.Annotation{
	Group: "redirect",
	Annotations: parser.AnnotationFields{
		fromToWWWRedirAnnotation: {
			Validator:     parser.ValidateBool,
			Scope:         parser.AnnotationScopeLocation,
			Risk:          parser.AnnotationRiskLow, // Low, as it allows just a set of options
			Documentation: `In some scenarios, it is required to redirect from www.domain.com to domain.com or vice versa, which way the redirect is performed depends on the configured host value in the Ingress object.`,
		},
		temporalRedirectAnnotation: {
			Validator: validateRedirectURL,
			Scope:     parser.AnnotationScopeLocation,
			Risk:      parser.AnnotationRiskMedium, // Medium, as it allows arbitrary URLs that needs to be validated
			Documentation: `This annotation allows you to return a temporal redirect (Return Code 302) instead of sending data to the upstream. 
			For example setting this annotation to https://www.google.com would redirect everything to Google with a Return Code of 302 (Moved Temporarily).`,
		},
		temporalRedirectAnnotationCode: {
			Validator:     parser.ValidateInt,
			Scope:         parser.AnnotationScopeLocation,
			Risk:          parser.AnnotationRiskLow, // Low, as it allows just a set of options
			Documentation: `This annotation allows you to modify the status code used for temporal redirects.`,
		},
		permanentRedirectAnnotation: {
			Validator: validateRedirectURL,
			Scope:     parser.AnnotationScopeLocation,
			Risk:      parser.AnnotationRiskMedium, // Medium, as it allows arbitrary URLs that needs to be validated
			Documentation: `This annotation allows to return a permanent redirect (Return Code 301) instead of sending data to the upstream. 
			For example setting this annotation https://www.google.com would redirect everything to Google with a code 301`,
		},
		permanentRedirectAnnotationCode: {
			Validator:     parser.ValidateInt,
			Scope:         parser.AnnotationScopeLocation,
			Risk:          parser.AnnotationRiskLow, // Low, as it allows just a set of options
			Documentation: `This annotation allows you to modify the status code used for permanent redirects.`,
		},
		relativeRedirectsAnnotation: {
			Validator:     parser.ValidateBool,
			Scope:         parser.AnnotationScopeLocation,
			Risk:          parser.AnnotationRiskLow,
			Documentation: `If enabled, redirects issued by nginx will be relative. See https://nginx.org/en/docs/http/ngx_http_core_module.html#absolute_redirect`,
		},
	},
}

type redirect struct {
	r                resolver.Resolver
	annotationConfig parser.Annotation
}

// NewParser creates a new redirect annotation parser
func NewParser(r resolver.Resolver) parser.IngressAnnotation {
	return redirect{
		r:                r,
		annotationConfig: redirectAnnotations,
	}
}

// Parse parses the annotations contained in the ingress
// rule used to create a redirect in the paths defined in the rule.
// If the Ingress contains both annotations the execution order is
// temporal and then permanent
func (r redirect) Parse(ing *networking.Ingress) (interface{}, error) {
	r3w, err := parser.GetBoolAnnotation(fromToWWWRedirAnnotation, ing, r.annotationConfig.Annotations)
	if err != nil && !errors.IsMissingAnnotations(err) {
		return nil, err
	}

	rr, err := parser.GetBoolAnnotation(relativeRedirectsAnnotation, ing, r.annotationConfig.Annotations)
	if err != nil && !errors.IsMissingAnnotations(err) {
		return nil, err
	}

	tr, err := parser.GetStringAnnotation(temporalRedirectAnnotation, ing, r.annotationConfig.Annotations)
	if err != nil && !errors.IsMissingAnnotations(err) {
		return nil, err
	}

	if tr != "" {
		trc, err := parser.GetIntAnnotation(temporalRedirectAnnotationCode, ing, r.annotationConfig.Annotations)
		if err != nil && !errors.IsMissingAnnotations(err) {
			return nil, err
		}

		if trc < http.StatusMultipleChoices || trc > http.StatusTemporaryRedirect {
			trc = defaultTemporalRedirectCode
		}

		if err := isValidURL(tr); err != nil {
			return nil, err
		}

		return &Config{
			URL:       tr,
			Code:      trc,
			FromToWWW: r3w,
			Relative:  rr,
		}, nil
	}

	pr, err := parser.GetStringAnnotation(permanentRedirectAnnotation, ing, r.annotationConfig.Annotations)
	if err != nil && !errors.IsMissingAnnotations(err) {
		return nil, err
	}

	prc, err := parser.GetIntAnnotation(permanentRedirectAnnotationCode, ing, r.annotationConfig.Annotations)
	if err != nil && !errors.IsMissingAnnotations(err) {
		return nil, err
	}

	if prc < http.StatusMultipleChoices || prc > http.StatusPermanentRedirect {
		prc = defaultPermanentRedirectCode
	}

	if pr != "" || r3w {
		return &Config{
			URL:       pr,
			Code:      prc,
			FromToWWW: r3w,
			Relative:  rr,
		}, nil
	}

	if rr {
		return &Config{
			Relative: rr,
		}, nil
	}

	return nil, errors.ErrMissingAnnotations
}

// Equal tests for equality between two Redirect types
func (r1 *Config) Equal(r2 *Config) bool {
	if r1 == r2 {
		return true
	}
	if r1 == nil || r2 == nil {
		return false
	}
	if r1.URL != r2.URL {
		return false
	}
	if r1.Code != r2.Code {
		return false
	}
	if r1.FromToWWW != r2.FromToWWW {
		return false
	}
	if r1.Relative != r2.Relative {
		return false
	}
	return true
}

// redirectURLRegex allows the URL characters plus "$" for NGINX variables and regex captures, "%" for percent
// encoding, "#" for fragments and "+", "@", "!". Spaces, quotes, ";", "{" and "}" stay forbidden: the URL is written
// unquoted into the "return" directive, so they would break the configuration.
var redirectURLRegex = regexp.MustCompile("^[" + `\-\.\_\~a-zA-Z0-9\/:,?&=$%#+@!` + "]*$")

// redirectVariableRegex matches the NGINX variables and regex captures referenced in a redirect URL.
// NGINX reads only "$1" to "$9" as captures: "$0" would be an unknown variable.
var redirectVariableRegex = regexp.MustCompile(`\$([1-9]|[A-Za-z_][A-Za-z0-9_]*)?`)

// redirectVariables are the NGINX variables allowed in a redirect URL. An unknown variable would make
// "nginx -t" fail and block the configuration of every Ingress, so variables are checked against this list.
var redirectVariables = map[string]bool{
	"args":           true,
	"document_uri":   true,
	"host":           true,
	"http_host":      true,
	"is_args":        true,
	"query_string":   true,
	"request_method": true,
	"request_uri":    true,
	"scheme":         true,
	"server_name":    true,
	"server_port":    true,
	"uri":            true,
}

// redirectVariablePrefixes are the prefixes of the NGINX variables that exist for any suffix.
var redirectVariablePrefixes = []string{"arg_", "cookie_", "http_"}

// invalidPercentEncodingRegex matches a "%" that is not followed by two hexadecimal digits.
var invalidPercentEncodingRegex = regexp.MustCompile(`%([^0-9A-Fa-f]|.[^0-9A-Fa-f]|.?$)`)

// validateRedirectURL validates the value of the permanent-redirect and temporal-redirect annotations.
func validateRedirectURL(s string) error {
	if !redirectURLRegex.MatchString(s) {
		return fmt.Errorf("value %s is invalid", s)
	}
	// NGINX reads a "#" at the start of a word as a comment, which would break the "return" directive.
	if strings.HasPrefix(s, "#") {
		return fmt.Errorf("value %s must not start with #", s)
	}
	if invalidPercentEncodingRegex.MatchString(s) {
		return fmt.Errorf("value %s has a %% that is not followed by two hexadecimal digits", s)
	}
	for _, m := range redirectVariableRegex.FindAllStringSubmatch(s, -1) {
		if !isAllowedRedirectVariable(m[1]) {
			return fmt.Errorf("value %s references the unsupported variable %q", s, m[0])
		}
	}
	return nil
}

// UsesDecodedPath reports whether the redirect URL references a variable that holds the percent-decoded request
// path: $uri, $document_uri or a regex capture. A decoded path can contain CR and LF, which NGINX would copy into
// the Location header, so the template rejects such requests before the redirect. The captures come from the
// location regex or a rewrite in the same location, both matched against the decoded path, so checking $uri at the
// redirect covers them.
func UsesDecodedPath(s string) bool {
	for _, m := range redirectVariableRegex.FindAllStringSubmatch(s, -1) {
		name := m[1]
		if name == "uri" || name == "document_uri" || (len(name) == 1 && name[0] >= '1' && name[0] <= '9') {
			return true
		}
	}
	return false
}

func isAllowedRedirectVariable(name string) bool {
	if len(name) == 1 && name[0] >= '1' && name[0] <= '9' {
		return true
	}
	if redirectVariables[name] {
		return true
	}
	for _, prefix := range redirectVariablePrefixes {
		if strings.HasPrefix(name, prefix) && len(name) > len(prefix) {
			return true
		}
	}
	return false
}

// redirectSchemeRegex matches the scheme of an absolute temporal-redirect URL: an http scheme, as accepted
// before NGINX variables were allowed, or the scheme of the request, as in "$scheme://example.com$request_uri".
var redirectSchemeRegex = regexp.MustCompile(`^(\$scheme|(?i:http)[A-Za-z0-9+.-]*):`)

// isValidURL checks that a temporal-redirect URL is absolute with an http scheme. The rest of the URL is not
// parsed: it may contain NGINX variables, as in "http://example.com:$server_port".
func isValidURL(s string) error {
	if !redirectSchemeRegex.MatchString(s) {
		return errors.Errorf("only absolute http and https URLs are valid (%v)", s)
	}
	return nil
}

func (r redirect) GetDocumentation() parser.AnnotationFields {
	return r.annotationConfig.Annotations
}

func (r redirect) Validate(anns map[string]string) error {
	maxrisk := parser.StringRiskToRisk(r.r.GetSecurityConfiguration().AnnotationsRiskLevel)
	return parser.CheckAnnotationRisk(anns, maxrisk, redirectAnnotations.Annotations)
}
