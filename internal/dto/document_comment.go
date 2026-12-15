package dto

type DocumentComment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

type AddDocumentCommentRequest struct {
	Text string `json:"text"`
}

type DocumentCommentPage struct {
	Items      []DocumentComment `json:"items"`
	NextCursor string            `json:"nextCursor"`
}
