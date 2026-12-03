package dto

import "time"

// DocumentSearchRequest searches card text across all readable document kinds.
type DocumentSearchRequest struct {
	Query    string `json:"query"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

// DocumentSearchItem contains bounded previews of card text and related fields.
type DocumentSearchItem struct {
	ID                 string    `json:"id"`
	KindCode           string    `json:"kindCode"`
	RegistrationNumber string    `json:"registrationNumber"`
	RegistrationDate   time.Time `json:"registrationDate"`
	Content            string    `json:"content"`
	Resolution         string    `json:"resolution"`
	Correspondent      string    `json:"correspondent"`
	Person             string    `json:"person"`
}

type DocumentSearchResult struct {
	Items      []DocumentSearchItem `json:"items"`
	TotalCount int                  `json:"totalCount"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"pageSize"`
}
