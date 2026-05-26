package models

import "time"

const (
	DirectionIn  = "in"  // from student → bot
	DirectionOut = "out" // from bot → student
)

type Message struct {
	ID             uint   `gorm:"primaryKey"`
	ConversationID uint   `gorm:"index;not null"`
	Direction      string `gorm:"size:8;not null"`
	Body           string `gorm:"type:text;not null"`
	WAMessageID    string `gorm:"size:128;index"` // WhatsApp's wamid for de-duping
	CreatedAt      time.Time

	Conversation Conversation `gorm:"foreignKey:ConversationID"`
}

func (Message) TableName() string { return "messages" }
