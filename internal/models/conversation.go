package models

import "time"

type Conversation struct {
	ID            uint `gorm:"primaryKey"`
	SubjectID     uint `gorm:"uniqueIndex:idx_conv_subject_student;not null"`
	StudentID     uint `gorm:"uniqueIndex:idx_conv_subject_student;not null"`
	LastMessageAt time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time

	Subject  Subject   `gorm:"foreignKey:SubjectID"`
	Student  Student   `gorm:"foreignKey:StudentID"`
	Messages []Message `gorm:"foreignKey:ConversationID"`
}

func (Conversation) TableName() string { return "conversations" }
