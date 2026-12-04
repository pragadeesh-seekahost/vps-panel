package agentproto

// FSRequest is one file operation inside a site's home. Paths are relative
// to the home (e.g. "public/index.php").
type FSRequest struct {
	Slug        string   `json:"slug,omitempty"`
	Op          string   `json:"op"`
	Path        string   `json:"path,omitempty"`
	To          string   `json:"to,omitempty"`
	Paths       []string `json:"paths,omitempty"`
	Mode        uint32   `json:"mode,omitempty"`
	Overwrite   bool     `json:"overwrite,omitempty"`
	MaxBytes    int64    `json:"max_bytes,omitempty"`
	ExpectMtime int64    `json:"expect_mtime,omitempty,string"` // unix nanoseconds; 0 = don't check
	// Size is an upload's size when the panel knows it (checked against free space).
	Size int64 `json:"size,omitempty"`
}

type FSEntry struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // file, dir, symlink, other
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`         // octal permissions, e.g. "0644"
	ModTime int64  `json:"mtime,string"` // unix nanoseconds, as a string: too large for a JavaScript number
	Target  string `json:"target,omitempty"`
}

type FSResponse struct {
	OK        bool      `json:"ok"`
	Code      string    `json:"code,omitempty"` // not_found, exists, conflict, too_large, invalid, denied, error
	Error     string    `json:"error,omitempty"`
	Entries   []FSEntry `json:"entries,omitempty"`
	Entry     *FSEntry  `json:"entry,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	Count     int       `json:"count,omitempty"`
	Usage     *FSUsage  `json:"usage,omitempty"`
}

// FSUsage is the disk space a site's home takes, measured by the file
// worker as the site's user.
type FSUsage struct {
	Bytes     int64         `json:"bytes"` // on disk, each hard-linked file once
	Files     int64         `json:"files"`
	Folders   []FSUsageItem `json:"folders"` // the largest folders, most explaining first
	Largest   []FSUsageItem `json:"largest"` // the largest files
	Skipped   int64         `json:"skipped"` // folders the site's user cannot read
	Truncated bool          `json:"truncated,omitempty"`
}

type FSUsageItem struct {
	Path  string `json:"path"` // relative to the site's home
	Bytes int64  `json:"bytes"`
}

// SiteUsageParams asks for the disk space of a site's home.
type SiteUsageParams struct {
	Slug string `json:"slug"`
}

// WPRunParams runs one allow-listed WP-CLI command in the site's public
// folder with the site's PHP version. Stdin feeds --prompt values
// (passwords), so secrets never appear in a process list.
type WPRunParams struct {
	Slug    string   `json:"slug"`
	PHP     string   `json:"php"`
	Args    []string `json:"args"`
	Stdin   string   `json:"stdin,omitempty"`
	Timeout int      `json:"timeout,omitempty"` // seconds; default 300, at most 1800
}

type WPRunResult struct {
	Output   string `json:"output"` // stdout
	Errors   string `json:"errors"` // stderr (tail)
	ExitCode int    `json:"exit_code"`
}
