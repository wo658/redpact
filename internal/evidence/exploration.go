package evidence

type Exploration struct {
	Title    string     `json:"title"`
	Commit   string     `json:"commit"`
	Started  string     `json:"started"`
	Result   string     `json:"result"`
	Note     string     `json:"note"`
	Requests []Exchange `json:"requests"`
}

type Exchange struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     string `json:"status"`
	Request    string `json:"request"`
	Response   string `json:"response"`
	DurationMS int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// PreviewLimit is how much of a request or response body an exchange
// keeps.
const PreviewLimit = 16 * 1024

// Preview is text cut to PreviewLimit, marked when it was cut.
func Preview(text string) string {
	if len(text) > PreviewLimit {
		return text[:PreviewLimit] + "\n[truncated]"
	}
	return text
}
