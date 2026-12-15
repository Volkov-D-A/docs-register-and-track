package dto

type LogQuery struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Level  string `json:"level"`
	Source string `json:"source"`
	UserID string `json:"userId"`
	Text   string `json:"text"`
}

type LogEntry struct {
	ID         string            `json:"id"`
	Timestamp  string            `json:"timestamp"`
	Level      string            `json:"level"`
	Source     string            `json:"source"`
	UserID     string            `json:"userId"`
	Message    string            `json:"message"`
	Exception  string            `json:"exception"`
	Properties map[string]string `json:"properties"`
}
