package reports

type CreateReportRequest struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Reason     string `json:"reason"`
}

type PostTarget struct {
	AuthorID  string
	Generated bool
}

type Report struct {
	ReporterID string
	TargetType string
	TargetID   string
	Reason     string
}
