package models

import "time"

const (
	RoleAdmin   = "admin"   // principal / school admin: sees everything
	RoleTeacher = "teacher" // only their assigned subjects
)

type User struct {
	ID           uint   `gorm:"primaryKey"`
	SchoolID     uint   `gorm:"index;not null"`
	Email        string `gorm:"uniqueIndex;not null;size:255"`
	PasswordHash string `gorm:"not null"`
	Name         string `gorm:"not null"`
	Role         string `gorm:"size:16;not null;default:'teacher'"`
	CreatedAt    time.Time
	UpdatedAt    time.Time

	School   School    `gorm:"foreignKey:SchoolID"`
	Subjects []Subject `gorm:"many2many:subject_teachers;joinForeignKey:UserID;joinReferences:SubjectID"`
}

func (User) TableName() string { return "users" }

func (u User) IsAdmin() bool { return u.Role == RoleAdmin }
