// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	// tagPattern matches a single opening HTML tag, so attribute-looking text
	// in the page body itself is never rewritten.
	tagPattern = regexp.MustCompile(`<[a-zA-Z][^>]*>`)

	// linkAttrPattern matches href and src attributes with either quote
	// style. The TOC macro uses single quotes (href='#...'), so both are
	// needed.
	linkAttrPattern = regexp.MustCompile(`(?i)(\s(?:href|src)\s*=\s*)(?:"([^"]*)"|'([^']*)')`)
)

// ResolveLinks rewrites site-relative links and image sources in a page body
// (e.g. /wiki/spaces/ENG/pages/123) into absolute URLs on baseURL, so they
// still work once the Markdown is read outside Confluence. Absolute URLs,
// in-page #anchors and anything that doesn't parse are left alone.
func ResolveLinks(html, baseURL string) string {
	// The trailing slash makes path-relative links like "download/x.png"
	// resolve under the base path rather than replacing its last segment.
	base, err := url.Parse(strings.TrimRight(baseURL, "/") + "/")
	if err != nil {
		return html
	}

	resolveAttr := func(attr string) string {
		m := linkAttrPattern.FindStringSubmatch(attr)
		prefix, value, quote := m[1], m[2], `"`
		if m[3] != "" {
			value, quote = m[3], "'"
		}

		if value == "" || strings.HasPrefix(value, "#") {
			return attr
		}
		ref, err := url.Parse(value)
		if err != nil || ref.IsAbs() {
			return attr
		}
		return prefix + quote + base.ResolveReference(ref).String() + quote
	}

	return tagPattern.ReplaceAllStringFunc(html, func(tag string) string {
		return linkAttrPattern.ReplaceAllStringFunc(tag, resolveAttr)
	})
}
