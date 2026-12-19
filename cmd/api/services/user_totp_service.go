package services

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	totpdomain "simple-arq-golang/cmd/api/domains/totp"
	"simple-arq-golang/cmd/api/infrastructure/crypto"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// totpIssuer es el nombre que cualquier app autenticadora (Google
// Authenticator, Authy, 1Password, etc.) muestra junto a la cuenta del
// usuario -- mismo nombre en toda la plataforma.
const totpIssuer = "Paceron"

// UserTotpServiceInterface implementa el segundo factor (TOTP, RFC 6238)
// para el modo admin (D9, modulo-administrador-sistema) -- self-only en las
// dos operaciones mutables, el chequeo de "actuás sobre vos mismo" vive en
// el controller (mismo patrón que ChangeStatus/ChangePassword de
// user_controller.go).
type UserTotpServiceInterface interface {
	// Enroll genera un secreto nuevo y lo deja pendiente -- no se activa
	// hasta la primera verificación exitosa (D9). Pisa cualquier secreto
	// previo (pendiente o activo): re-enrollar es la forma de cambiar de
	// dispositivo, y el nuevo secreto vuelve a exigir Verify.
	Enroll(ctx *gin.Context, userID int64) (*totpdomain.EnrollResponse, error)
	// Verify valida el código contra el secreto del usuario. Si estaba
	// pendiente y el código es válido, lo activa. Si ya estaba activo, solo
	// valida (gating de entrada al modo admin). Código inválido: error, sin
	// activar ni autorizar nada en ningún caso.
	Verify(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error)
	// Status indica si el usuario ya tiene el segundo factor activo -- lo
	// usa el frontend para decidir si interpone la pantalla de verificación
	// antes de enterAdminMode(), o si todavía tiene que dar de alta.
	Status(ctx *gin.Context, userID int64) (*totpdomain.StatusResponse, error)
}

type userTotpService struct {
	totpSecretDao daos.UserTotpSecretDaoInterface
	userDao       daos.UserDaoInterface
	encryptor     crypto.EncryptorInterface
}

func NewUserTotpService(
	totpSecretDao daos.UserTotpSecretDaoInterface,
	userDao daos.UserDaoInterface,
	encryptor crypto.EncryptorInterface,
) UserTotpServiceInterface {
	return &userTotpService{
		totpSecretDao: totpSecretDao,
		userDao:       userDao,
		encryptor:     encryptor,
	}
}

func (s *userTotpService) Enroll(ctx *gin.Context, userID int64) (*totpdomain.EnrollResponse, error) {
	user, err := s.userDao.FindByID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding user for totp enroll", err, customlogger.TagMethod("Enroll"))
		return nil, fmt.Errorf("error al generar el segundo factor")
	}
	if user == nil {
		return nil, fmt.Errorf("usuario no encontrado")
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      totpIssuer,
		AccountName: user.Email,
	})
	if err != nil {
		customlogger.Error(ctx, "error generating totp secret", err, customlogger.TagMethod("Enroll"))
		return nil, fmt.Errorf("error al generar el segundo factor")
	}

	encryptedSecret, err := s.encryptor.Encrypt(key.Secret())
	if err != nil {
		customlogger.Error(ctx, "error encrypting totp secret", err, customlogger.TagMethod("Enroll"))
		return nil, fmt.Errorf("error al generar el segundo factor")
	}

	if err := s.totpSecretDao.Upsert(ctx, &dbs.UserTotpSecret{UserID: userID, SecretEncrypted: encryptedSecret}); err != nil {
		customlogger.Error(ctx, "error saving totp secret", err, customlogger.TagMethod("Enroll"))
		return nil, fmt.Errorf("error al generar el segundo factor")
	}

	return &totpdomain.EnrollResponse{Secret: key.Secret(), OtpAuthURL: key.URL()}, nil
}

func (s *userTotpService) Verify(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error) {
	secretRow, err := s.totpSecretDao.FindByUserID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding totp secret for verify", err, customlogger.TagMethod("Verify"))
		return nil, fmt.Errorf("error al verificar el código")
	}
	if secretRow == nil {
		return nil, fmt.Errorf("todavía no configuraste el segundo factor")
	}

	plainSecret, err := s.encryptor.Decrypt(secretRow.SecretEncrypted)
	if err != nil {
		customlogger.Error(ctx, "error decrypting totp secret", err, customlogger.TagMethod("Verify"))
		return nil, fmt.Errorf("error al verificar el código")
	}

	if !totp.Validate(code, plainSecret) {
		return nil, fmt.Errorf("código inválido")
	}

	if !secretRow.Active {
		if err := s.totpSecretDao.Activate(ctx, userID); err != nil {
			customlogger.Error(ctx, "error activating totp secret", err, customlogger.TagMethod("Verify"))
			return nil, fmt.Errorf("error al verificar el código")
		}
	}

	return &totpdomain.VerifyResponse{Active: true}, nil
}

func (s *userTotpService) Status(ctx *gin.Context, userID int64) (*totpdomain.StatusResponse, error) {
	secretRow, err := s.totpSecretDao.FindByUserID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding totp secret for status", err, customlogger.TagMethod("Status"))
		return nil, fmt.Errorf("error al consultar el segundo factor")
	}
	return &totpdomain.StatusResponse{Active: secretRow != nil && secretRow.Active}, nil
}
