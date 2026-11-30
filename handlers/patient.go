package handlers

import (
	"fmt"
	"math/rand"
	"project/database"
	"project/models"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"project/utils"
)


func PatientsignUp(c *fiber.Ctx) error {
	var User models.Patient
	if err := c.BodyParser(&User); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	User.Email = strings.TrimSpace(strings.ToLower(User.Email))
	User.Password = strings.TrimSpace(User.Password)
	if User.Name == "" || User.Email == "" || User.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "name, email and password are required",
		})
	}

	var existing models.Patient
	if err := database.DB.Where("email = ?", User.Email).First(&existing).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"message": "email already exists",
		})
	}

	hashed, err := utils.HashPassword(User.Password)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "failed to hash password",
		})
	}
	User.Password = hashed
	User.Role = "patient"

	if err := database.DB.Create(&User).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "failed to register user",
			"details": err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Patient created successfully",
		"Patient": User,
	})
}

func PatientLogin(c *fiber.Ctx) error {
	var credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := c.BodyParser(&credentials); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Invalid request Body",
			"details": err.Error(),
		})
	}

	credentials.Email = strings.TrimSpace(strings.ToLower(credentials.Email))
	credentials.Password = strings.TrimSpace(credentials.Password)
	if credentials.Email == "" || credentials.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "email and password required",
		})
	}

	var user models.Patient
	if err := database.DB.Where("email = ?", credentials.Email).First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid email and password",
		})
	}

	if !utils.CheckPassword(user.Password, credentials.Password) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid email and password",
		})
	}

	otp := fmt.Sprintf("%05d", rand.Intn(90000)+10000)
	expiry := time.Now().Add(5 * time.Minute)
	user.OTP = otp
	user.OTPExpiry = expiry
	database.DB.Save(&user)

	if err := utils.SendOtp(user.Email, otp); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to send the otp",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Otp is sented to your Email",
	})
}

func VerifyOTPPatient(c *fiber.Ctx) error {
	var payload struct {
		Email string `json:"email"`
		OTP   string `json:"otp"`
	}

	if err := c.BodyParser(&payload); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request",
		})
	}

	payload.Email = strings.TrimSpace(strings.ToLower(payload.Email))
	payload.OTP = strings.TrimSpace(payload.OTP)
	if payload.Email == "" || payload.OTP == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "email and otp are required",
		})
	}

	var user models.Patient
	if err := database.DB.Where("email = ?", payload.Email).First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid email",
		})
	}

	if user.OTP == "" || user.OTP != payload.OTP || time.Now().After(user.OTPExpiry) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid or expired otp",
		})
	}

	user.OTP = ""
	user.OTPExpiry = time.Time{}
	database.DB.Save(&user)

	token, err := utils.GenrateToken(user.ID, user.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to generate token",
		})
	}

	return c.JSON(fiber.Map{
		"message": "login successful",
		"token":   token,
	})
}

func GetMyProfile(c *fiber.Ctx)error{
	id:=c.Locals("user_id")
	patientByid:=&models.Patient{}
	if id ==""{
		c.Status(404).JSON(fiber.Map{
			"Message":"id cannot be empty",
		})
		return nil
	}
	fmt.Println("the Id is",id)

	err:=database.DB.Where("id=?",id).First(patientByid).Error
	if err!=nil{         
		c.Status(404).JSON(fiber.Map{
			"message":"could not get the Patients",
		})
		return err
	}

	c.Status(200).JSON(fiber.Map{
		"message":"Patient id fetched successfuly",
		"Name":patientByid.Name,
		"Phone":patientByid.Phone,
		"Email":patientByid.Email,
	})
	return nil
}

func UpdateMyProfile(c *fiber.Ctx) error {
	id := c.Locals("user_id")
	var patient models.Patient

	if err := database.DB.First(&patient, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"message": "Patient not found",
		})
	}

	var input struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Email string `json:"email"`
	}
	if err := c.BodyParser(&input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if input.Name != "" {
		patient.Name = input.Name
	}
	if input.Phone != "" {
		patient.Phone = input.Phone
	}
	if input.Email != "" {
		patient.Email = strings.TrimSpace(strings.ToLower(input.Email))
	}

	if err := database.DB.Save(&patient).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status": "Could not update",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "patient updated successfully",
		"data":    patient,
	})
}

func DeleteMyAccount(c *fiber.Ctx)error{
	id:=c.Locals("user_id")

	if id==""{
		c.Status(404).JSON(fiber.Map{
			"Message":"id can't be empty",
		})
		return nil
	}

	result:=database.DB.Delete(&models.Patient{},id)
	if result.Error!=nil{
		c.Status(404).JSON(fiber.Map{
			"error":"Patient could not be deleted",
		})
		return result.Error
	}

	c.Status(200).JSON(fiber.Map{
		"message":"Patient has been deleted successfully",
	})

	return nil
} 

func GetAllDoctorBYpatient(c *fiber.Ctx)error{
	doctors:=&[]models.Doctor{}

	err:=database.DB.Find(doctors).Error
	if err!=nil{
		c.Status(404).JSON(fiber.Map{
			"Message":"Can't retrive the doctors",
		})
		return nil
	}

	c.Status(200).JSON(fiber.Map{
 		"Message":"Doctors fetched successfully",
		"Doctors":doctors,
	})
	return nil
}

func GetDoctorByIdbypatient(c *fiber.Ctx) error {
	id := c.Params("doctorId")
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"message": "Id can't be empty",
		})
	}

	var doctorbyid models.Doctor
	if err := database.DB.First(&doctorbyid, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"message": "Doctor not found",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Doctor fetched successfully",
		"Doctor":  doctorbyid,
	})
}

func GetDoctorSchedules(c *fiber.Ctx) error {
	id := c.Params("doctorId")
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Id can't be empty",
		})
	}

	var doctor models.Doctor
	if err := database.DB.First(&doctor, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"message": "Could not find doctor",
		})
	}

	var schedules []models.Schedule
	if err := database.DB.Where("doctor_id = ?", id).Find(&schedules).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"message": "Failed to fetch the schedule",
		})
	}

	return c.JSON(fiber.Map{
		"doctor":    doctor.Name,
		"Schedules": schedules,
	})
}

func CreateAppointment(c *fiber.Ctx) error {
	idStr := fmt.Sprintf("%v", c.Locals("user_id"))
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user_id in token",
		})
	}

	var appointment models.Appointment
	if err := c.BodyParser(&appointment); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if appointment.DoctorId == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "doctorID is required",
		})
	}

	var doctor models.Doctor
	if err := database.DB.First(&doctor, appointment.DoctorId).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Doctor not found",
		})
	}

	appointment.PatientId = uint(id)

	var lastQueue models.Queue
	position := 1
	if err := database.DB.
		Where("doctor_id = ? AND status NOT IN ?", appointment.DoctorId, []string{"completed", "cancelled"}).
		Order("position DESC").
		First(&lastQueue).Error; err == nil {
		position = lastQueue.Position + 1
	}

	if position == 1 {
		appointment.Status = models.Statusactive
	} else {
		appointment.Status = models.Statusinactive
	}

	if err := database.DB.Create(&appointment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":   "Failed to create appointment",
			"details": err.Error(),
		})
	}

	queue := models.Queue{
		AppointmentId:     int(appointment.ID),
		Position:          position,
		Status:            string(appointment.Status),
		DoctorId:          int(appointment.DoctorId),
		PatientId:         id,
		EstimatedStartUtc: time.Now().Add(time.Duration(position-1) * 10 * time.Minute),
	}

	if err := database.DB.Create(&queue).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to add to queue",
		})
	}

	_ = Sendnotification(uint(id), appointment.DoctorId,
		"Appointment Booked",
		fmt.Sprintf("Your appointment is booked. Queue number: %d", position),
	)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message":     "Appointment created & added to queue",
		"appointment": appointment,
		"queue":       queue,
	})
}

func GetMyAppointments(c *fiber.Ctx) error {
	idStr := fmt.Sprintf("%v", c.Locals("user_id"))
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user_id in token",
		})
	}

	var appointments []models.Appointment
	if err := database.DB.Preload("Doctor").Preload("Queue").Where("patient_id = ?", id).Find(&appointments).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":   "failed to fetch appointments",
			"details": err.Error(),
		})
	}
	return c.JSON(appointments)
}

func CancelMyAppointment(c *fiber.Ctx) error {
	idStr := fmt.Sprintf("%v", c.Locals("user_id"))
	patientID, err := strconv.Atoi(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user_id in token",
		})
	}

	appointmentId := c.Params("appointmentId")
	var appointment models.Appointment
	if err := database.DB.First(&appointment, appointmentId).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Appointment not found",
		})
	}

	if appointment.PatientId != uint(patientID) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "You can only cancel your own appointments",
		})
	}

	var queue models.Queue
	if err := database.DB.Where("appointment_id = ?", appointment.ID).First(&queue).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Queue not found",
		})
	}

	if err := database.DB.Model(&models.Queue{}).
		Where("doctor_id = ? AND position > ? AND status NOT IN ?", queue.DoctorId, queue.Position, []string{"completed", "cancelled"}).
		Update("position", gorm.Expr("position - 1")).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":   "Failed to reorder the position",
			"details": err.Error(),
		})
	}

	if err := database.DB.Model(&queue).Update("status", "cancelled").Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update queue status",
		})
	}

	if err := database.DB.Model(&appointment).Update("status", "cancelled").Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to cancel the appointment",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Appointment cancelled and queue updated successfully",
	})
}

func GetMyQueueStatus(c *fiber.Ctx) error {
	patientId := c.Locals("user_id")
	var queue models.Queue
	if err := database.DB.
		Where("patient_id = ? AND status NOT IN ?", patientId, []string{"completed", "cancelled"}).
		Order("id DESC").
		First(&queue).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"message": "You are not in the queue currently",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"queue_id": queue.ID,
		"position": queue.Position,
		"status":   queue.Status,
	})
}

