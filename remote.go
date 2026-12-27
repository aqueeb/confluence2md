// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/aqueeb/confluence2md/confluence"
	"github.com/aqueeb/confluence2md/converter"
)

// maxFileNameBytes keeps generated names under the 255-byte limit most Linux
// filesystems have, with room left for the .md extension and a page ID
// suffix. It's counted in bytes rather than characters because non-Latin
// titles can take three or four bytes per character.
const maxFileNameBytes = 200

// pullFromConfluence fetches the page at cfg.pageURL (and optionally
// everything under it) and writes each page out as Markdown.
func pullFromConfluence(ctx context.Context, cfg *config) error {
	baseURL, ref, err := confluence.ParsePageURL(cfg.pageURL)
	if err != nil {
		return err
	}

	client := confluence.NewClient(baseURL, cfg.token, cfg.user)
	if cfg.verbose {
		client.OnDeprecation = func(notice string) {
			fmt.Fprintf(os.Stderr, "Note: %s\n", notice)
		}
	}

	id, err := client.ResolveID(ctx, ref)
	if err != nil {
		return err
	}

	// Only the title is needed up front. Page bodies are fetched as each
	// file is written, so --dry-run never asks Confluence to render them.
	root, err := client.GetPageInfo(ctx, id)
	if err != nil {
		return err
	}

	p := &puller{
		client:   client,
		verbose:  cfg.verbose,
		dryRun:   cfg.dryRun,
		maxDepth: cfg.depth,
		used:     make(map[string]bool),
	}

	if !cfg.recursive {
		out := cfg.outputPath
		if out == "" {
			out = filepath.Join(cfg.outDir, pageFileName(root.Title, root.ID)+".md")
		}
		return p.writePage(ctx, root, out)
	}

	p.pullTree(ctx, root, cfg.outDir, 0)
	if err := ctx.Err(); err != nil {
		return err
	}

	if cfg.dryRun {
		fmt.Printf("\nWould write %d pages\n", p.seen)
	} else {
		fmt.Printf("\nConverted %d/%d pages\n", p.converted, p.seen)
	}

	// A failed child listing hides a whole subtree, so those pages never
	// show up in seen. Count it separately or the run would look complete.
	var problems []string
	if failed := p.seen - p.converted; failed > 0 {
		problems = append(problems, fmt.Sprintf("%d page(s) failed", failed))
	}
	if p.listFailures > 0 {
		problems = append(problems, fmt.Sprintf("the children of %d page(s) could not be listed, so the pages below them were skipped", p.listFailures))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s, see warnings above", strings.Join(problems, "; "))
	}
	return nil
}

// puller walks a page tree and writes it to disk.
type puller struct {
	client   *confluence.Client
	verbose  bool
	dryRun   bool
	maxDepth int // 0 means no limit

	// used tracks output paths already written in this run, so two pages
	// whose titles sanitize to the same name don't overwrite each other.
	used map[string]bool

	seen      int
	converted int

	// listFailures counts pages whose children couldn't be listed.
	listFailures int
}

// pullTree writes page into dir, then recurses into its children. A page
// with children gets a directory of the same name next to its .md file:
//
//	Parent.md
//	Parent/Child.md
//	Parent/Child/Grandchild.md
//
// Failures on individual pages are reported and skipped so one bad page
// doesn't stop the whole export.
func (p *puller) pullTree(ctx context.Context, page confluence.PageSummary, dir string, depth int) {
	name := p.uniqueName(dir, page)
	if err := p.writePage(ctx, page, filepath.Join(dir, name+".md")); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %q: %v\n", page.Title, err)
	}

	if p.maxDepth > 0 && depth >= p.maxDepth {
		return
	}

	children, err := p.client.ChildPages(ctx, page.ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: skipping children of %q: %v\n", page.Title, err)
		p.listFailures++
		return
	}

	for _, child := range children {
		if ctx.Err() != nil {
			return
		}
		p.pullTree(ctx, child, filepath.Join(dir, name), depth+1)
	}
}

// writePage fetches a page's body, converts it and writes it to outputPath.
func (p *puller) writePage(ctx context.Context, summary confluence.PageSummary, outputPath string) error {
	p.seen++

	if p.dryRun {
		fmt.Printf("[dry-run] Would write: %s -> %s\n", summary.Title, outputPath)
		p.converted++
		return nil
	}

	if p.verbose {
		fmt.Printf("Converting: %s (id %s) -> %s\n", summary.Title, summary.ID, outputPath)
	}

	page, err := p.client.GetPage(ctx, summary.ID)
	if err != nil {
		return fmt.Errorf("failed to fetch: %w", err)
	}

	// Links to other pages, profiles and images can come through as
	// site-relative paths, which break once the file leaves Confluence.
	html := confluence.ResolveLinks(page.HTML, p.client.BaseURL)

	markdown, err := converter.ConvertHTMLToMarkdown(html)
	if err != nil {
		return fmt.Errorf("failed to convert to Markdown: %w", err)
	}

	// export_view doesn't include the page title, so add it back as the H1
	if page.Title != "" {
		markdown = "# " + page.Title + "\n\n" + markdown
	}

	if dir := filepath.Dir(outputPath); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create output directory: %w", err)
		}
	}
	if err := os.WriteFile(outputPath, []byte(markdown), 0644); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	if !p.verbose {
		fmt.Printf("Converted: %s -> %s\n", page.Title, outputPath)
	}
	p.converted++
	return nil
}

// uniqueName picks a file name for page within dir that hasn't been used yet
// in this run. Comparison is case-insensitive since macOS and Windows are.
func (p *puller) uniqueName(dir string, page confluence.PageSummary) string {
	name := pageFileName(page.Title, page.ID)
	key := strings.ToLower(filepath.Join(dir, name))
	if p.used[key] {
		name = name + "-" + page.ID
		key = strings.ToLower(filepath.Join(dir, name))
	}
	p.used[key] = true
	return name
}

// pageFileName turns a page title into something safe to use as a file or
// directory name on any OS. Spaces become dashes to match the naming used
// for converted .doc exports.
func pageFileName(title, id string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(title) {
		switch {
		case strings.ContainsRune(`/\:*?"<>|+`, r), unicode.IsSpace(r), unicode.IsControl(r):
			if !lastDash {
				b.WriteRune('-')
				lastDash = true
			}
		default:
			b.WriteRune(r)
			lastDash = false
		}
	}

	name := strings.Trim(b.String(), "-.")
	if len(name) > maxFileNameBytes {
		name = strings.TrimRight(truncateBytes(name, maxFileNameBytes), "-.")
	}
	if name == "" {
		name = "page-" + id
	}
	return name
}

// truncateBytes shortens s to at most n bytes without cutting a multi-byte
// character in half.
func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := 0
	for i := range s {
		if i > n {
			break
		}
		cut = i
	}
	return s[:cut]
}
