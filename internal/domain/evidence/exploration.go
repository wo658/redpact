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
