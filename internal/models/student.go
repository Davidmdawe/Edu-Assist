package models

import "time"

type Student struct {
	ID          uint   `gorm:"primaryKey"`
	SchoolID    uint   `gorm:"index;not null"`
	Name        string `gorm:"not null;size:128"`
	PhoneNumber string `gorm:"size:32;not null;index"` // WhatsApp E.164, e.g. +27821234567
	Grade       string `gorm:"size:32"`
	CreatedAt   time.Time
	UpdatedAt   time.Time

	School   School    `gorm:"foreignKey:SchoolID"`
	Subjects []Subject `gorm:"many2many:subject_students;joinForeignKey:StudentID;joinReferences:SubjectID"`
}

func (Student) TableName() string { return "students" }
