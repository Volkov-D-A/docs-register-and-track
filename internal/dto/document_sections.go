package dto

type SectionRow struct {
	UserID     string         `json:"userId"`
	Name       string         `json:"name"`
	Department string         `json:"department"`
	Counts     map[string]int `json:"counts"`
	Direct     []string       `json:"direct"`
	LastFull   string         `json:"lastFull"`
	Pending    bool           `json:"pending"`
	Failed     bool           `json:"failed"`
}
type SectionJob struct {
	ID     string `json:"id"`
	Total  int    `json:"total"`
	Done   int    `json:"done"`
	Failed int    `json:"failed"`
}
type SectionPage struct {
	Items            []SectionRow `json:"items"`
	Total            int          `json:"total"`
	Jobs             []SectionJob `json:"jobs"`
	DocumentsPending bool         `json:"documentsPending"`
	DocumentsFailed  bool         `json:"documentsFailed"`
}
type SectionRebuild struct {
	UserIDs      []string `json:"userIds"`
	DepartmentID string   `json:"departmentId"`
	All          bool     `json:"all"`
}
