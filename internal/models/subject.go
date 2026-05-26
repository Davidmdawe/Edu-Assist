package models

import "time"

type Subject struct {
	ID        uint   `gorm:"primaryKey"`
	SchoolID  uint   `gorm:"index;not null"`
	Name      string `gorm:"not null;size:128"` // e.g. "Maths"
	Code      string `gorm:"size:32"`           // e.g. "MAT-10"
	CreatedAt time.Time
	UpdatedAt time.Time

	// WhatsApp Cloud API credentials (each subject = its own WA line).
	// Inbound is delivered via the upstream messaging service's callback;
	// outbound replies still POST directly to graph.facebook.com using WAAccessToken.
	WAPhoneNumberID     string `gorm:"size:64;index"` // primary routing key for inbound callbacks
	WAAccessTokenCipher string `gorm:"type:text"`     // encrypted; used for direct outbound to Meta
	WAVerifyToken       string `gorm:"type:text"`     // legacy: only needed if you also expose a direct Meta webhook
	WABusinessAcctID    string `gorm:"size:64"`
	MessagingClientID   string `gorm:"size:64;index"` // upstream messaging-service client_id (optional cross-check)

	// AI system prompt for this subject, e.g. "You are a patient Grade 10 maths tutor..."
	SystemPrompt string `gorm:"type:text"`

	School   School    `gorm:"foreignKey:SchoolID"`
	Teachers []User    `gorm:"many2many:subject_teachers;joinForeignKey:SubjectID;joinReferences:UserID"`
	Students []Student `gorm:"many2many:subject_students;joinForeignKey:SubjectID;joinReferences:StudentID"`
}

func (Subject) TableName() string { return "subjects" }

// Join tables (explicit so we can add constraints/indexes)
type SubjectTeacher struct {
	SubjectID uint `gorm:"primaryKey"`
	UserID    uint `gorm:"primaryKey"`
	CreatedAt time.Time
}

func (SubjectTeacher) TableName() string { return "subject_teachers" }

type SubjectStudent struct {
	SubjectID uint `gorm:"primaryKey"`
	StudentID uint `gorm:"primaryKey"`
	CreatedAt time.Time
}

func (SubjectStudent) TableName() string { return "subject_students" }
