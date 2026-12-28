package parser

import (
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Doc holds the indexed metadata for a single markdown file.
type Doc struct {
	Title         string
	Description   string
	Type          string
	Tags          []string
	ExternalRefs  []ExternalReference
	Relationships []Relationship
	HeaderLines   int    // number of physical lines before the first body line
	FilePath      string // set from the path argument, not from frontmatter
	// BodyOffset is the byte offset of the first character after the closing
	// "---\n" delimiter in the raw file bytes — i.e. where the markdown body
	// starts. Slicing fileContent[doc.BodyOffset:] yields the body only.
	// If the file has no body (frontmatter only), BodyOffset equals len(fileContent)
	// so the slice returns "".
	BodyOffset int
	Bundle     string // set by index package during Rebuild, not by the parser
}

// FrontmatterInfo holds the result of frontmatter detection.
type FrontmatterInfo struct {
	HasFrontmatter bool
	YAMLBlock      string // raw YAML between delimiters (empty if !HasFrontmatter)
	BodyOffset     int    // byte offset of markdown body start
}

// frontmatter is the YAML structure we unmarshal into.
type frontmatter struct {
	Title         string    `yaml:"title"`
	Description   string    `yaml:"description"`
	Type          string    `yaml:"type"`
	Tags          []string  `yaml:"tags"`
	ExternalRefs  yaml.Node `yaml:"external_refs"`
	Relationships yaml.Node `yaml:"relationships"`
}

// DetectFrontmatter checks if content starts with "---\n" and has a closing
// "---" delimiter. Single source of truth for frontmatter detection.
func DetectFrontmatter(content string) FrontmatterInfo {
	if !strings.HasPrefix(content, "---\n") {
		return FrontmatterInfo{}
	}
	rest := content[len("---\n"):]
	end := findClosingDelimiter(rest)
	if end < 0 {
		return FrontmatterInfo{}
	}
	bodyOffset := 4 + end + 4
	if bodyOffset > len(content) {
		bodyOffset = len(content)
	}
	return FrontmatterInfo{
		HasFrontmatter: true,
		YAMLBlock:      rest[:end],
		BodyOffset:     bodyOffset,
	}
}

// Parse reads the file at path, extracts YAML frontmatter, and returns a Doc.
//
// Returns (Doc{}, false, nil) if the file has no "---" frontmatter or is missing
// the "type" field (invariant I-3).
// Returns (Doc{}, false, err) on file read or YAML parse error.
// Warns to stderr if title or description is missing, but still returns (doc, true, nil).
// doc.FilePath is always set to the path argument.
func Parse(path string) (Doc, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, false, err
	}
	return ParseContent(path, data)
}

// ParseContent applies the same indexing rules as Parse to captured file bytes.
// It does not read path; that value identifies the document in the result and
// diagnostics. The caller must not change data during the call.
func ParseContent(path string, data []byte) (Doc, bool, error) {
	content := string(data)

	fmInfo := DetectFrontmatter(content)
	if !fmInfo.HasFrontmatter {
		return Doc{}, false, nil
	}

	var fm frontmatter
	if err := DecodeFrontmatter(fmInfo.YAMLBlock, &fm); err != nil {
		return Doc{}, false, err
	}
	// Other Markdown formats may use the same extension key for their own metadata.
	if fm.Type == "" {
		return Doc{}, false, nil
	}
	doc, err := fm.document()
	if err != nil {
		return Doc{}, false, err
	}
	doc.FilePath = path
	doc.BodyOffset = fmInfo.BodyOffset
	doc.HeaderLines = strings.Count(content[:doc.BodyOffset], "\n")

	if doc.Title == "" {
		fmt.Fprintf(os.Stderr, "okf-mcp: WARN: %q: missing title\n", path)
	}
	if doc.Description == "" {
		fmt.Fprintf(os.Stderr, "okf-mcp: WARN: %q: missing description\n", path)
	}

	return doc, true, nil
}

// ParseMetadata decodes all OKF fields for explicit document validation, including
// declarations in files whose missing type prevents their admission to the index.
func ParseMetadata(block string) (Doc, error) {
	var fm frontmatter
	if err := DecodeFrontmatter(block, &fm); err != nil {
		return Doc{}, err
	}
	return fm.document()
}

func (fm *frontmatter) document() (Doc, error) {
	refs, err := parseExternalReferences(&fm.ExternalRefs)
	if err != nil {
		return Doc{}, err
	}
	links, err := parseRelationships(&fm.Relationships)
	if err != nil {
		return Doc{}, err
	}
	return Doc{
		Relationships: links,
		Title:         fm.Title,
		Description:   fm.Description,
		Type:          fm.Type,
		Tags:          fm.Tags,
		ExternalRefs:  refs,
	}, nil
}

// DecodeFrontmatter consumes the entire YAML block. yaml.Unmarshal alone can
// stop at an explicit document-end marker and silently ignore trailing invalid
// content. Frontmatter contains one document; unknown metadata keys remain
// allowed because repositories may extend their document metadata.
func DecodeFrontmatter(block string, out any) error {
	decoder := yaml.NewDecoder(strings.NewReader(block))
	if err := decoder.Decode(out); err != nil {
		if err == io.EOF {
			return nil // Preserve the missing-type gate for empty frontmatter.
		}
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return fmt.Errorf("frontmatter must contain exactly one YAML document")
	}
	return nil
}

// findClosingDelimiter returns the byte offset of the start of the closing "---"
// line within s (where s is everything after the opening "---\n").
// It returns -1 if no such line exists.
func findClosingDelimiter(s string) int {
	offset := 0
	for {
		// Find next newline
		idx := strings.Index(s[offset:], "\n")
		var line string
		if idx < 0 {
			// Last line, no trailing newline
			line = s[offset:]
		} else {
			line = s[offset : offset+idx]
		}

		if line == "---" {
			return offset
		}

		if idx < 0 {
			break
		}
		offset += idx + 1
	}
	return -1
}
