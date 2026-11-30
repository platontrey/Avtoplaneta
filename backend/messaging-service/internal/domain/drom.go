package domain

// DromDialog представляет диалог из Drom
type DromDialog struct {
	ID            int64   `json:"id"`
	DialogID      string  `json:"dialog_id"`
	Interlocutor  string  `json:"interlocutor"`
	CreatedAt     string  `json:"created_at"`
	LastMessageAt string  `json:"last_message_at"`
	LastMessage   *string `json:"last_message,omitempty"`
	IsUnread      bool    `json:"is_unread"`
	PartTitle     string  `json:"part_title,omitempty"`
	PartPrice     string  `json:"part_price,omitempty"`
	PartURL       string  `json:"part_url,omitempty"`
	PartPhotoURL  string  `json:"part_photo_url,omitempty"`
	BulletinID    string  `json:"bulletin_id,omitempty"`
	UserRating    string  `json:"user_rating,omitempty"`
	UserStatus    string  `json:"user_status,omitempty"`
}

// DromMessage представляет сообщение диалога Drom
type DromMessage struct {
	ID        int64  `json:"id"`
	DialogID  string `json:"dialog_id"`
	MessageID string `json:"message_id"`
	Author    string `json:"author"`
	Direction string `json:"direction"`
	Time      string `json:"time"`
	Text      string `json:"text"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
}
