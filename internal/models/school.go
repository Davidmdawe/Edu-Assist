package models

import "time"

type School struct {
	ID        uint      `gorm:"primaryKey"`
	Name      string    `gorm:"not null"`
	Slug      string    `gorm:"uniqueIndex;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time

	// AI provider config (per school).
	// AIProvider is "claude" or "openai".
	AIProvider     string `gorm:"size:32;default:'claude'"`
	AIModel        string `gorm:"type:text"`
	AIAPIKeyCipher string `gorm:"type:text"` // encrypted at rest

	Users    []User    `gorm:"foreignKey:SchoolID"`
	Subjects []Subject `gorm:"foreignKey:SchoolID"`
	Students []Student `gorm:"foreignKey:SchoolID"`
}

func (School) TableName() string { return "schools" }
