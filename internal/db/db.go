package db

import (
	"log"

	"github.com/marketmx/whatsapp-edu/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	log.Println("running auto-migrate")
	return db.AutoMigrate(
		&models.School{},
		&models.User{},
		&models.Subject{},
		&models.SubjectTeacher{},
		&models.Student{},
		&models.SubjectStudent{},
		&models.Conversation{},
		&models.Message{},
	)
}
