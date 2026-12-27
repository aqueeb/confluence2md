// SPDX-License-Identifier: Apache-2.0

package confluence

import "testing"

func TestResolveLinks(t *testing.T) {
	const base = "https://example.atlassian.net/wiki"

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "site-relative page link",
			in:   `<a href="/wiki/spaces/SEC/pages/123/Policy">Policy</a>`,
			want: `<a href="https://example.atlassian.net/wiki/spaces/SEC/pages/123/Policy">Policy</a>`,
		},
		{
			name: "profile link",
			in:   `<a href="/wiki/display/~5b1234">Someone</a>`,
			want: `<a href="https://example.atlassian.net/wiki/display/~5b1234">Someone</a>`,
		},
		{
			name: "image src",
			in:   `<img src="/wiki/aa-avatar/abc.png" alt="">`,
			want: `<img src="https://example.atlassian.net/wiki/aa-avatar/abc.png" alt="">`,
		},
		{
			name: "path-relative link stays under the base path",
			in:   `<img src="download/attachments/1/x.png">`,
			want: `<img src="https://example.atlassian.net/wiki/download/attachments/1/x.png">`,
		},
		{
			name: "single quotes are kept",
			in:   `<a href='/wiki/spaces/ENG/overview'>Home</a>`,
			want: `<a href='https://example.atlassian.net/wiki/spaces/ENG/overview'>Home</a>`,
		},
		{
			name: "query string is kept",
			in:   `<a href="/wiki/pages/viewpage.action?pageId=5&amp;x=1">x</a>`,
			want: `<a href="https://example.atlassian.net/wiki/pages/viewpage.action?pageId=5&amp;x=1">x</a>`,
		},
		{
			name: "in-page anchors are left alone",
			in:   `<a href='#Section-One'>One</a><a href="#Two">Two</a>`,
			want: `<a href='#Section-One'>One</a><a href="#Two">Two</a>`,
		},
		{
			name: "absolute links are left alone",
			in:   `<a href="https://other.example.com/page">x</a><a href="mailto:a@example.com">mail</a>`,
			want: `<a href="https://other.example.com/page">x</a><a href="mailto:a@example.com">mail</a>`,
		},
		{
			name: "data URIs are left alone",
			in:   `<img src="data:image/png;base64,AAAA">`,
			want: `<img src="data:image/png;base64,AAAA">`,
		},
		{
			name: "attribute-looking text outside tags is not touched",
			in:   `<p>set href="/foo" in config</p>`,
			want: `<p>set href="/foo" in config</p>`,
		},
		{
			name: "encoded characters are kept",
			in:   `<a href="/wiki/spaces/ENG/pages/9/R%26D+Notes%3A+2026">x</a>`,
			want: `<a href="https://example.atlassian.net/wiki/spaces/ENG/pages/9/R%26D+Notes%3A+2026">x</a>`,
		},
		{
			name: "no links",
			in:   `<p>plain</p>`,
			want: `<p>plain</p>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveLinks(tt.in, base); got != tt.want {
				t.Errorf("ResolveLinks()\n got: %s\nwant: %s", got, tt.want)
			}
		})
	}
}

func TestResolveLinks_ContextPath(t *testing.T) {
	in := `<a href="/confluence/display/OPS/Runbook">Runbook</a>`
	want := `<a href="https://intranet.example.com/confluence/display/OPS/Runbook">Runbook</a>`
	if got := ResolveLinks(in, "https://intranet.example.com/confluence"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
