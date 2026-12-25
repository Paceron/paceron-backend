package dbs

import "time"

type User struct {
	ID                   int64      `gorm:"column:id;primaryKey"`
	Name                 string     `gorm:"column:name;not null"`
	Surname              string     `gorm:"column:surname;not null"`
	Email                string     `gorm:"column:email;uniqueIndex;not null"`
	Phone                string     `gorm:"column:phone"`
	PhoneContact         string     `gorm:"column:phone_contact"`
	Country              string     `gorm:"column:country"`
	Province             string     `gorm:"column:province"`
	City                 string     `gorm:"column:city"`
	Street               string     `gorm:"column:street"`
	Number               string     `gorm:"column:number"`
	Lat                  *float64   `gorm:"column:lat"`
	Lng                  *float64   `gorm:"column:lng"`
	DNI                  string     `gorm:"column:dni;uniqueIndex;not null"`
	BirthDate            time.Time  `gorm:"column:birth_date;not null"`
	Password             string     `gorm:"column:password;not null"`
	Status               string     `gorm:"column:status;not null;default:active"`
	BankAlias            *string    `gorm:"column:bank_alias"`
	PasswordChangedAt    *time.Time `gorm:"column:password_changed_at"`
	PhotoKey             *string    `gorm:"column:photo_key"`
	PhotoUpdatedAt       *time.Time `gorm:"column:photo_updated_at"`
	DefaultTheme         string     `gorm:"column:default_theme;not null;default:dark"`
	AllowTeamInvitations bool       `gorm:"column:allow_team_invitations;not null;default:true"`
	// LastSeenAt: D4, modulo-administrador-sistema (Supervisión operativa).
	// nil = nunca tocado por TouchLastSeenMiddleware (usuario viejo que
	// nunca hizo un request autenticado desde que se agregó esta columna, o
	// usuario que nunca inició sesión). Actualizado con throttle en
	// memoria, no en cada request -- ver app/middleware.go.
	LastSeenAt *time.Time `gorm:"column:last_seen_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

// UserName es la proyección mínima para resolver nombres en batch sin traer el
// resto de columnas pesadas del perfil.
type UserName struct {
	ID      int64  `gorm:"column:id"`
	Name    string `gorm:"column:name"`
	Surname string `gorm:"column:surname"`
	Email   string `gorm:"column:email"`
}

// UserCard es la identidad mínima con avatar: leaderboards y previews públicos
// que no exponen email.
type UserCard struct {
	ID             int64      `gorm:"column:id"`
	Name           string     `gorm:"column:name"`
	Surname        string     `gorm:"column:surname"`
	PhotoKey       *string    `gorm:"column:photo_key"`
	PhotoUpdatedAt *time.Time `gorm:"column:photo_updated_at"`
}

// UserContact es UserCard + email: respuestas que exponen el email pero nunca
// el password ni el resto del perfil.
type UserContact struct {
	ID             int64      `gorm:"column:id"`
	Name           string     `gorm:"column:name"`
	Surname        string     `gorm:"column:surname"`
	Email          string     `gorm:"column:email"`
	PhotoKey       *string    `gorm:"column:photo_key"`
	PhotoUpdatedAt *time.Time `gorm:"column:photo_updated_at"`
}
