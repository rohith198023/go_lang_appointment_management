package database

import (
	"log"
	"os"
	"project/models"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

func DBconnect() {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not loaded, using environment variables")
	}

	dsn := os.Getenv("dns")
	if dsn == "" {
		dsn = os.Getenv("DSN")
	}
	if dsn == "" {
		log.Fatal("Database connection string (dns/DSN) is not set")
	}

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  dsn,
		PreferSimpleProtocol: true, // disables implicit prepared statement usage
	}), &gorm.Config{})
	if err != nil {
		log.Fatalf("Unable to connect to database: %v\n", err)
	}
	DB = db

	err = DB.AutoMigrate(
		&models.Appointment{},
		&models.Doctor{},
		&models.Notification{},
		&models.Patient{},
		&models.Queue{},
		&models.Schedule{},
		&models.Admin{},
	)
	if err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	// Seed default admin idempotently
	var existingAdmin models.Admin
	if err := DB.Where("email = ?", "chavapavankumar1234@gmail.com").First(&existingAdmin).Error; err == gorm.ErrRecordNotFound {
		hashedPassword, hashErr := bcrypt.GenerateFromPassword([]byte("pavango"), bcrypt.DefaultCost)
		if hashErr != nil {
			log.Fatalf("Failed to hash default admin password: %v", hashErr)
		}
		if err := DB.Create(&models.Admin{
			Name:     "Pavan",
			Email:    "chavapavankumar1234@gmail.com",
			Password: string(hashedPassword),
			Role:     "admin",
		}).Error; err != nil {
			log.Fatalf("Failed to seed default admin: %v", err)
		}
	}
}







