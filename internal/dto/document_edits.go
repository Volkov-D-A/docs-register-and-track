package dto

type DocumentEditRequest struct {
	Action string   `json:"action"`
	IDs    []string `json:"ids"`
	Token  string   `json:"token"`
}

type DocumentEditStatus struct {
	ID          string `json:"id"`
	Owner       string `json:"owner"`
	StartedAt   string `json:"startedAt"`
	RemainingMS int64  `json:"remainingMs"`
}

type DocumentEditResult struct {
	Version int64                `json:"version"`
	Locks   []DocumentEditStatus `json:"locks"`
}
