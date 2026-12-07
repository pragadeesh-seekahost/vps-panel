package agentproto

type FSRequest struct {
	Slug        string   `json:"slug,omitempty"`
	Op          string   `json:"op"`
	Path        string   `json:"path,omitempty"`
	To          string   `json:"to,omitempty"`
	Paths       []string `json:"paths,omitempty"`
	Mode        uint32   `json:"mode,omitempty"`
	Overwrite   bool     `json:"overwrite,omitempty"`
	MaxBytes    int64    `json:"max_bytes,omitempty"`
	ExpectMtime int64    `json:"expect_mtime,omitempty,string"`
	Size        int64    `json:"size,omitempty"`
}

type FSEntry struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime int64  `json:"mtime,string"`
	Target  string `json:"target,omitempty"`
}

type FSResponse struct {
	OK        bool      `json:"ok"`
	Code      string    `json:"code,omitempty"`
	Error     string    `json:"error,omitempty"`
	Entries   []FSEntry `json:"entries,omitempty"`
	Entry     *FSEntry  `json:"entry,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	Count     int       `json:"count,omitempty"`
	Usage     *FSUsage  `json:"usage,omitempty"`
}

type FSUsage struct {
	Bytes     int64         `json:"bytes"`
	Files     int64         `json:"files"`
	Folders   []FSUsageItem `json:"folders"`
	Largest   []FSUsageItem `json:"largest"`
	Skipped   int64         `json:"skipped"`
	Truncated bool          `json:"truncated,omitempty"`
}

type FSUsageItem struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type SiteUsageParams struct {
	Slug string `json:"slug"`
}

type WPRunParams struct {
	Slug    string   `json:"slug"`
	PHP     string   `json:"php"`
	Args    []string `json:"args"`
	Stdin   string   `json:"stdin,omitempty"`
	Timeout int      `json:"timeout,omitempty"`
}

type WPRunResult struct {
	Output   string `json:"output"`
	Errors   string `json:"errors"`
	ExitCode int    `json:"exit_code"`
}
