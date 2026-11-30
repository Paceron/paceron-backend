package daos

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

type UserDaoInterface interface {
	GetByID(ctx *gin.Context, userID int64) (*dbs.User, error)
	FindByID(ctx *gin.Context, userID int64) (*dbs.User, error)
	FindByEmail(ctx *gin.Context, email string) (*dbs.User, error)
	Update(ctx *gin.Context, user *dbs.User) error
	UpdateStatus(ctx *gin.Context, userID int64, status string) error
	SearchActive(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error)
	FindByIDs(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error)
	// FindNamesByIDs resuelve solo id/name/surname/email en batch, para
	// resoluciones de nombres que no necesitan el perfil completo.
	FindNamesByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserName, error)
	// FindCardsByIDs resuelve id/name/surname/avatar para respuestas que no
	// exponen email (leaderboards, previews públicos).
	FindCardsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserCard, error)
	// FindContactsByIDs resuelve id/name/surname/email/avatar para respuestas
	// que exponen el email pero nunca el password.
	FindContactsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserContact, error)
	UpdatePhoto(ctx *gin.Context, userID int64, key string, updatedAt time.Time) error
	ClearPhoto(ctx *gin.Context, userID int64) error
}

type userDao struct {
	DB *gorm.DB
}

func NewUserDao(database *gorm.DB) UserDaoInterface {
	return &userDao{
		DB: database,
	}
}

func (ud *userDao) GetByID(ctx *gin.Context, userID int64) (*dbs.User, error) {
	var user dbs.User
	err := contextDB(ctx, ud.DB).First(&user, userID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error retrieving user: %w", err)
	}
	return &user, nil
}

func (ud *userDao) FindByID(ctx *gin.Context, userID int64) (*dbs.User, error) {
	var user dbs.User
	err := contextDB(ctx, ud.DB).First(&user, userID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding user by id: %w", err)
	}
	return &user, nil
}

func (ud *userDao) FindByEmail(ctx *gin.Context, email string) (*dbs.User, error) {
	var user dbs.User
	err := contextDB(ctx, ud.DB).Where("email = ?", email).First(&user).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding user by email: %w", err)
	}
	return &user, nil
}

func (ud *userDao) Update(ctx *gin.Context, user *dbs.User) error {
	err := contextDB(ctx, ud.DB).Save(user).Error
	if err != nil {
		return fmt.Errorf("error updating user: %w", err)
	}
	return nil
}

func (ud *userDao) UpdateStatus(ctx *gin.Context, userID int64, status string) error {
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).Where("id = ?", userID).Update("status", status).Error
	if err != nil {
		return fmt.Errorf("error updating user status: %w", err)
	}
	return nil
}

func (ud *userDao) UpdatePhoto(ctx *gin.Context, userID int64, key string, updatedAt time.Time) error {
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"photo_key":        key,
		"photo_updated_at": updatedAt,
	}).Error
	if err != nil {
		return fmt.Errorf("error updating user photo: %w", err)
	}
	return nil
}

func (ud *userDao) ClearPhoto(ctx *gin.Context, userID int64) error {
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"photo_key":        nil,
		"photo_updated_at": nil,
	}).Error
	if err != nil {
		return fmt.Errorf("error clearing user photo: %w", err)
	}
	return nil
}

// SearchActive busca usuarios activos por coincidencia parcial (case-insensitive) en
// nombre, apellido o email — pensado para autocompletar al invitar a un equipo.
// Proyecta solo la identidad pública (UserContact): el password no tiene por qué
// salir de la base para un autocompletar.
func (ud *userDao) SearchActive(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
	var users []dbs.UserContact
	pattern := "%" + query + "%"
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).
		Select("id, name, surname, email, photo_key, photo_updated_at").
		Where("status = ?", "active").
		Where("name ILIKE ? OR surname ILIKE ? OR email ILIKE ?", pattern, pattern, pattern).
		Order("name ASC").
		Limit(limit).
		Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("error searching users: %w", err)
	}
	return users, nil
}

// FindByIDs trae varios usuarios de una sola consulta — pensado para resolver nombre/email
// del roster de un equipo/grupo (que solo trae user_id) sin un fan-out N+1 por cliente.
func (ud *userDao) FindByIDs(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
	var users []*dbs.User
	err := contextDB(ctx, ud.DB).Where("id IN ?", userIDs).Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("error finding users by ids: %w", err)
	}
	return users, nil
}

// FindNamesByIDs es la variante ligera de FindByIDs: solo las columnas que
// necesitan los batches de nombres (id, nombre, apellido, email).
func (ud *userDao) FindNamesByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserName, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var users []dbs.UserName
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).
		Select("id, name, surname, email").
		Where("id IN ?", userIDs).
		Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("error finding user names by ids: %w", err)
	}
	return users, nil
}

// FindCardsByIDs es la proyección de identidad + avatar en batch, sin email ni
// password.
func (ud *userDao) FindCardsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserCard, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var users []dbs.UserCard
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).
		Select("id, name, surname, photo_key, photo_updated_at").
		Where("id IN ?", userIDs).
		Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("error finding user cards by ids: %w", err)
	}
	return users, nil
}

// FindContactsByIDs es la proyección de identidad + email + avatar en batch,
// sin password.
func (ud *userDao) FindContactsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserContact, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var users []dbs.UserContact
	err := contextDB(ctx, ud.DB).Model(&dbs.User{}).
		Select("id, name, surname, email, photo_key, photo_updated_at").
		Where("id IN ?", userIDs).
		Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("error finding user contacts by ids: %w", err)
	}
	return users, nil
}
