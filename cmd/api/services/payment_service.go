package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/payment"
	"simple-arq-golang/cmd/api/infrastructure/crypto"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/restclients/mercadopagoclient"
	"simple-arq-golang/cmd/api/utils"
)

type PaymentServiceInterface interface {
	CreatePreference(ctx *gin.Context, req payment.CreatePreferenceRequest) (*payment.CreatePreferenceResponse, error)
	ProcessPayment(ctx *gin.Context, req payment.ProcessPaymentRequest) (*payment.PaymentResponse, error)
	GetPaymentStatus(ctx *gin.Context, paymentID int64) (*payment.PaymentResponse, error)
	GetPaymentStatusFromMP(ctx *gin.Context, mpPaymentID string) (*payment.MPPaymentStatusResponse, error)
	HandleWebhook(ctx *gin.Context, notification payment.WebhookNotification) error
	// ValidateWebhookSignature valida la firma HMAC del webhook contra el secret
	// configurado. Si no hay secret configurado el rollout gradual sigue el
	// comportamiento previo: nil sin llamar al validador.
	ValidateWebhookSignature(xSignature, xRequestID, dataID string) error
	GenerateTestCardToken(ctx *gin.Context, req payment.TestCardTokenRequest) (*payment.TestCardTokenResponse, error)
}

type paymentService struct {
	paymentDao    daos.PaymentDaoInterface
	mpClient      mercadopagoclient.MercadoPagoClientInterface
	accessToken   string
	publicKey     string
	clientID      string
	webhookSecret string
	currencyID    string
	db            *gorm.DB
	// split team subscriptions
	sellerConnDao daos.SellerConnectionDaoInterface
	teamDao       daos.TeamDaoInterface
	teamUserDao   daos.TeamUserDaoInterface
	settingDao    daos.PlatformSettingDaoInterface
	installDao    daos.InstallmentDaoInterface
	encryptor     crypto.EncryptorInterface
	// rollout gradual del webhook secret: el warning "sin secret" se emite una
	// sola vez por proceso, no por request.
	warnNoWebhookSecretOnce sync.Once
}

func NewPaymentService(
	paymentDao daos.PaymentDaoInterface,
	mpClient mercadopagoclient.MercadoPagoClientInterface,
	db *gorm.DB,
	sellerConnDao daos.SellerConnectionDaoInterface,
	teamDao daos.TeamDaoInterface,
	teamUserDao daos.TeamUserDaoInterface,
	settingDao daos.PlatformSettingDaoInterface,
	installDao daos.InstallmentDaoInterface,
	encryptor crypto.EncryptorInterface,
) PaymentServiceInterface {
	return &paymentService{
		paymentDao:    paymentDao,
		mpClient:      mpClient,
		accessToken:   config.MyMP.AccessToken,
		publicKey:     config.MyMP.PublicKey,
		clientID:      config.MyMP.OAuthClientID,
		webhookSecret: config.MyMP.WebhookSecret,
		currencyID:    config.MyMP.CurrencyID,
		db:            db,
		sellerConnDao: sellerConnDao,
		teamDao:       teamDao,
		teamUserDao:   teamUserDao,
		settingDao:    settingDao,
		installDao:    installDao,
		encryptor:     encryptor,
	}
}

// Sentinels del flujo CreatePreference (design D4, Gap 16). El controller los
// matchea con errors.Is para mapear status/code sin que el service conozca HTTP.
var (
	ErrPaymentInvalid             = errors.New("petición de pago inválida")
	ErrPaymentInstallmentNotFound = errors.New("cuota no encontrada")
	ErrPaymentTeamNotFound        = errors.New("equipo no encontrado")
	ErrPaymentSellerNotConnected  = errors.New("el entrenador debe conectar su cuenta de Mercado Pago")
	ErrPaymentAmountMismatch      = errors.New("el monto del pago no coincide con el de la cuota")
)

// paymentTypedError envuelve un sentinel preservando el mensaje de dominio
// original para el usuario (Unwrap equivale a %w).
type paymentTypedError struct {
	kind error
	msg  string
}

func (e *paymentTypedError) Error() string { return e.msg }
func (e *paymentTypedError) Unwrap() error { return e.kind }

// ownership del pago: UserID NO es el pagador (quedan pagos nil/nil del flujo
// real, y en CreatePreference contiene el seller_id del cliente); el pagador
// real de una cuota vive en installments.user_id. SellerUserID sí es el
// vendedor (dueño del team). La cuota se carga solo si el match directo falló,
// para que el path feliz no pague la query.
func (s *paymentService) paymentOwnedBy(ctx *gin.Context, p *dbs.Payment, callerID int64) bool {
	if p.UserID != nil && *p.UserID == callerID {
		return true
	}
	if p.SellerUserID != nil && *p.SellerUserID == callerID {
		return true
	}
	if p.InstallmentID == nil {
		return false
	}
	installment, err := s.installDao.FindByID(ctx, *p.InstallmentID)
	if err != nil || installment == nil {
		return false
	}
	return installment.UserID == callerID
}

func (s *paymentService) CreatePreference(ctx *gin.Context, req payment.CreatePreferenceRequest) (*payment.CreatePreferenceResponse, error) {
	customlogger.Info(ctx, "creating MP preference", customlogger.TagMethod("CreatePreference"))

	amount := 0.0
	for _, item := range req.Items {
		amount += item.UnitPrice * float64(item.Quantity)
	}

	// Con cuota vinculada, el monto cobrado debe ser el de la cuota: si el
	// cliente manda items adulterados no se crea la preferencia ni el pago.
	var validatedInstallment *dbs.Installment
	if req.InstallmentID != nil {
		ins, err := s.installDao.FindByID(ctx, *req.InstallmentID)
		if err != nil {
			customlogger.Error(ctx, "error finding installment for preference", err,
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *req.InstallmentID)),
				customlogger.TagMethod("CreatePreference"))
			return nil, fmt.Errorf("error consultando cuota")
		}
		if ins == nil {
			return nil, ErrPaymentInstallmentNotFound
		}
		if math.Abs(amount-ins.Amount) > 0.01 {
			return nil, &paymentTypedError{kind: ErrPaymentAmountMismatch, msg: ErrPaymentAmountMismatch.Error()}
		}
		validatedInstallment = ins
	}

	var mpAccessToken string
	var marketplaceFee float64
	var sellerUserID int64
	var sellerPublicKey string

	// Si es suscripción de equipo (team_subscription), usar token del dueño y aplicar split
	if req.Concept == string(constants.PaymentConceptTeamSubscription) {
		var err error
		mpAccessToken, marketplaceFee, sellerUserID, sellerPublicKey, err = s.resolveTeamSplitConfig(ctx, req.InstallmentID, validatedInstallment)
		if err != nil {
			return nil, err
		}
	} else {
		mpAccessToken = s.accessToken
		marketplaceFee = 0
		sellerUserID = 0
		sellerPublicKey = s.publicKey
	}

	var sellerUserIDPtr *int64
	var marketplaceFeePtr *float64
	if sellerUserID != 0 {
		sellerUserIDPtr = &sellerUserID
	}
	// Todo cobro de equipo guarda su comisión, también cuando redondea a 0:
	// NULL queda solo para los pagos sin split (change
	// cobros-pendientes-y-vencimientos, design D1).
	if req.Concept == string(constants.PaymentConceptTeamSubscription) {
		marketplaceFeePtr = &marketplaceFee
	}

	paymentRecord := &dbs.Payment{
		UserID:         req.SellerID,
		Concept:        req.Concept,
		Description:    req.Description,
		Amount:         amount,
		CurrencyID:     s.currencyID,
		Status:         "pending",
		PayerEmail:     "",
		InstallmentID:  req.InstallmentID,
		SellerUserID:   sellerUserIDPtr,
		MarketplaceFee: marketplaceFeePtr,
	}

	if err := s.paymentDao.Create(ctx, paymentRecord); err != nil {
		customlogger.Error(ctx, "error creating payment record", err)
		return nil, fmt.Errorf("error creating payment record: %w", err)
	}

	externalRef := fmt.Sprintf("%d", paymentRecord.ID)
	if err := s.paymentDao.UpdateExternalRef(ctx, paymentRecord.ID, externalRef); err != nil {
		customlogger.Warn(ctx, "error updating external ref", customlogger.Tag("payment_id", fmt.Sprintf("%d", paymentRecord.ID)))
	}

	var items []mercadopagoclient.PreferenceItem
	for _, item := range req.Items {
		items = append(items, mercadopagoclient.PreferenceItem{
			Title:     item.Title,
			Quantity:  item.Quantity,
			UnitPrice: item.UnitPrice,
		})
	}

	notificationURL := config.MyMP.WebhookURL
	preferenceID, err := s.mpClient.CreatePreference(ctx, mpAccessToken, items, externalRef, notificationURL, fmt.Sprintf("%.2f", marketplaceFee), s.currencyID)
	if err != nil {
		customlogger.Error(ctx, "error creating MP preference", err)
		return nil, fmt.Errorf("error creating MP preference: %w", err)
	}

	if err := s.paymentDao.UpdateRawResponse(ctx, paymentRecord.ID, fmt.Sprintf(`{"preference_id":"%s"}`, preferenceID)); err != nil {
		customlogger.Warn(ctx, "error updating raw response", customlogger.Tag("payment_id", fmt.Sprintf("%d", paymentRecord.ID)))
	}

	return &payment.CreatePreferenceResponse{
		PreferenceID: preferenceID,
		PublicKey:    sellerPublicKey,
	}, nil
}

func (s *paymentService) ProcessPayment(ctx *gin.Context, req payment.ProcessPaymentRequest) (*payment.PaymentResponse, error) {
	customlogger.Info(ctx, "processing MP payment", customlogger.TagMethod("ProcessPayment"))

	// Validación de propiedad de la cuota (D6): si el pago está vinculado a una
	// cuota de suscripción (tier o equipo), la cuota debe existir y pertenecer
	// al usuario autenticado ANTES de contactar a Mercado Pago.
	var validatedInstallment *dbs.Installment
	if req.InstallmentID != nil {
		ins, err := s.validateOwnedInstallment(ctx, *req.InstallmentID)
		if err != nil {
			return nil, err
		}
		if math.Abs(req.TransactionAmount-ins.Amount) > 0.01 {
			return nil, &paymentTypedError{kind: ErrPaymentAmountMismatch, msg: ErrPaymentAmountMismatch.Error()}
		}
		validatedInstallment = ins
	}

	var mpAccessToken string
	var marketplaceFee float64
	var sellerUserID int64

	// Resolver configuración de split si es team_subscription. Sin installment_id,
	// resolveTeamSplitConfig devuelve 400: antes el pago salía sin split, sin
	// comisión y con el token de Paceron.
	if req.Concept == string(constants.PaymentConceptTeamSubscription) {
		var err error
		mpAccessToken, marketplaceFee, sellerUserID, _, err = s.resolveTeamSplitConfig(ctx, req.InstallmentID, validatedInstallment)
		if err != nil {
			return nil, err
		}
	} else {
		mpAccessToken = s.accessToken
		marketplaceFee = 0
		sellerUserID = 0
	}

	if req.PreferenceID != "" {
		existing, err := s.paymentDao.FindByExternalReference(ctx, req.PreferenceID)
		if err != nil {
			customlogger.Error(ctx, "error finding payment by preference ID", err)
			return nil, fmt.Errorf("error finding payment: %w", err)
		}
		if existing != nil {
			callerID, ok := utils.GetAuthUserID(ctx)
			if !ok || !s.paymentOwnedBy(ctx, existing, callerID) {
				return nil, fmt.Errorf("payment not found")
			}
			existing.Status = "in_process"
			if err := s.paymentDao.UpdateStatus(ctx, existing.ID, "in_process", ""); err != nil {
				customlogger.Error(ctx, "error updating payment status", err)
			}
			return s.mapPaymentResponse(existing), nil
		}
	}

	concept := req.Concept
	if concept == "" {
		concept = "order"
	}

	installmentIDStr := "nil"
	if req.InstallmentID != nil {
		installmentIDStr = fmt.Sprintf("%d", *req.InstallmentID)
	}
	customlogger.Info(ctx, "ProcessPayment start",
		customlogger.Tag("concept", concept),
		customlogger.Tag("installment_id", installmentIDStr),
		customlogger.Tag("preference_id", req.PreferenceID),
		customlogger.Tag("amount", fmt.Sprintf("%.2f", req.TransactionAmount)),
		customlogger.TagMethod("ProcessPayment"))

	var sellerUserIDPtr *int64
	var marketplaceFeePtr *float64
	if sellerUserID != 0 {
		sellerUserIDPtr = &sellerUserID
	}
	// Todo cobro de equipo guarda su comisión, también cuando redondea a 0:
	// NULL queda solo para los pagos sin split (change
	// cobros-pendientes-y-vencimientos, design D1).
	if req.Concept == string(constants.PaymentConceptTeamSubscription) {
		marketplaceFeePtr = &marketplaceFee
	}

	paymentRecord := &dbs.Payment{
		Concept:         concept,
		Description:     req.Description,
		Amount:          req.TransactionAmount,
		CurrencyID:      s.currencyID,
		Status:          "in_process",
		PayerEmail:      req.PayerEmail,
		PreferenceID:    req.PreferenceID,
		PaymentMethodID: req.PaymentMethodID,
		Installments:    req.Installments,
		InstallmentID:   req.InstallmentID,
		SellerUserID:    sellerUserIDPtr,
		MarketplaceFee:  marketplaceFeePtr,
	}

	if err := s.paymentDao.Create(ctx, paymentRecord); err != nil {
		customlogger.Error(ctx, "error creating payment record", err)
		return nil, fmt.Errorf("error creating payment record: %w", err)
	}

	externalRef := fmt.Sprintf("%d", paymentRecord.ID)

	mpReq := mercadopagoclient.CreatePaymentRequest{
		Token:             req.Token,
		TransactionAmount: req.TransactionAmount,
		PaymentMethodID:   req.PaymentMethodID,
		Installments:      req.Installments,
		PayerEmail:        req.PayerEmail,
		Description:       paymentRecord.Description,
		ExternalReference: externalRef,
		NotificationURL:   config.MyMP.WebhookURL,
		ThreeDSecureMode:  "optional",
		// marketplaceFee ya es 0 para pagos sin split (resuelto arriba) — ver
		// CreatePaymentRequest.ApplicationFee para el porqué de este campo.
		ApplicationFee: marketplaceFee,
	}

	result, err := s.mpClient.CreatePayment(ctx, mpAccessToken, mpReq)
	if err != nil {
		customlogger.Error(ctx, "error creating MP payment", err)
		return nil, fmt.Errorf("error creating MP payment: %w", err)
	}

	mpPaymentID := fmt.Sprintf("%d", result.ID)
	// Persistir el payment_id de MP: el registro se insertó antes de crear el
	// pago en MP (Create en línea previa), así que el id vuelto por MP hay que
	// grabarlo explícitamente. Sin esto, el webhook no puede vincular la
	// notificación al pago local y la cuota nunca se confirma (bug detectado en
	// la prueba end-to-end del CU cambio de tier).
	if err := s.paymentDao.UpdatePaymentID(ctx, paymentRecord.ID, mpPaymentID); err != nil {
		customlogger.Error(ctx, "error updating payment id", err)
		return nil, fmt.Errorf("error updating payment id: %w", err)
	}

	if err := s.paymentDao.UpdateStatus(ctx, paymentRecord.ID, result.Status, result.StatusDetail); err != nil {
		customlogger.Error(ctx, "error updating payment status", err)
	}

	rawResp, _ := json.Marshal(result)
	if err := s.paymentDao.UpdateRawResponse(ctx, paymentRecord.ID, string(rawResp)); err != nil {
		customlogger.Warn(ctx, "error updating raw response")
	}

	paymentRecord.PaymentID = mpPaymentID
	paymentRecord.Status = result.Status
	paymentRecord.StatusDetail = result.StatusDetail

	return s.mapPaymentResponse(paymentRecord), nil
}

func (s *paymentService) GetPaymentStatus(ctx *gin.Context, paymentID int64) (*payment.PaymentResponse, error) {
	customlogger.Info(ctx, "getting payment status", customlogger.TagMethod("GetPaymentStatus"))

	paymentRecord, err := s.paymentDao.FindByID(ctx, paymentID)
	if err != nil {
		customlogger.Error(ctx, "error finding payment", err)
		return nil, fmt.Errorf("error finding payment: %w", err)
	}
	if paymentRecord == nil {
		return nil, fmt.Errorf("payment not found")
	}

	// Ownership guard (D10, S5): 404 (no 403) para no confirmar existencia a un
	// usuario ajeno.
	if callerID, ok := utils.GetAuthUserID(ctx); !ok || !s.paymentOwnedBy(ctx, paymentRecord, callerID) {
		return nil, fmt.Errorf("payment not found")
	}

	if paymentRecord.PaymentID != "" {
		mpID, _ := strconv.Atoi(paymentRecord.PaymentID)
		result, err := s.mpClient.GetPayment(ctx, s.accessToken, mpID)
		if err != nil {
			customlogger.Warn(ctx, "error fetching payment from MP", customlogger.Tag("mp_payment_id", paymentRecord.PaymentID))
		} else {
			if result.Status != paymentRecord.Status {
				if err := s.paymentDao.UpdateStatus(ctx, paymentRecord.ID, result.Status, result.StatusDetail); err != nil {
					customlogger.Error(ctx, "error updating payment status", err)
				}
				paymentRecord.Status = result.Status
				paymentRecord.StatusDetail = result.StatusDetail
			}
		}
	}

	return s.mapPaymentResponse(paymentRecord), nil
}

func (s *paymentService) GetPaymentStatusFromMP(ctx *gin.Context, mpPaymentID string) (*payment.MPPaymentStatusResponse, error) {
	customlogger.Info(ctx, "getting payment status from MP", customlogger.TagMethod("GetPaymentStatusFromMP"), customlogger.Tag("mp_payment_id", mpPaymentID))

	mpID, err := strconv.Atoi(mpPaymentID)
	if err != nil {
		return nil, fmt.Errorf("invalid payment ID: %w", err)
	}

	// Resolver el pago local ANTES de llamar a MP (D10, S5): mismo patrón de
	// resolución que el webhook (payment_id, con fallback a external_reference
	// por pagos legacy). Sin pago local o ajeno → 404, cero llamadas a MP.
	localPayment, err := s.paymentDao.FindByPaymentID(ctx, mpPaymentID)
	if err != nil {
		return nil, fmt.Errorf("error finding local payment: %w", err)
	}
	if localPayment == nil {
		localPayment, err = s.paymentDao.FindByExternalReference(ctx, mpPaymentID)
		if err != nil {
			return nil, fmt.Errorf("error finding local payment: %w", err)
		}
		// external_reference también puede ser un id local por casualidad o un
		// preference_id: solo cuenta si es exactamente ese pago de MP.
		if localPayment != nil && localPayment.PaymentID != mpPaymentID {
			return nil, fmt.Errorf("payment not found")
		}
	}
	if localPayment == nil {
		return nil, fmt.Errorf("payment not found")
	}
	if callerID, ok := utils.GetAuthUserID(ctx); !ok || !s.paymentOwnedBy(ctx, localPayment, callerID) {
		return nil, fmt.Errorf("payment not found")
	}

	result, err := s.mpClient.GetPayment(ctx, s.accessToken, mpID)
	if err != nil {
		return nil, fmt.Errorf("error fetching payment from MP: %w", err)
	}

	card := payment.MPPaymentStatusCard{}
	if result.Card.ID != "" {
		card = payment.MPPaymentStatusCard{
			ID:             result.Card.ID,
			LastFourDigits: result.Card.LastFourDigits,
			FirstSixDigits: result.Card.FirstSixDigits,
			CardholderName: result.Card.Cardholder.Name,
		}
		if v := result.Card.ExpirationMonth.Value; v != nil {
			card.ExpirationMonth = strconv.Itoa(*v)
		}
		if v := result.Card.ExpirationYear.Value; v != nil {
			card.ExpirationYear = strconv.Itoa(*v)
		}
	}

	feeDetails := make([]payment.MPPaymentStatusFeeDetail, 0, len(result.FeeDetails))
	for _, f := range result.FeeDetails {
		feeDetails = append(feeDetails, payment.MPPaymentStatusFeeDetail{
			Type:     f.Type,
			FeePayer: f.FeePayer,
			Amount:   f.Amount,
		})
	}

	return &payment.MPPaymentStatusResponse{
		ID:                        result.ID,
		Status:                    result.Status,
		StatusDetail:              result.StatusDetail,
		OperationType:             result.OperationType,
		Description:               result.Description,
		ExternalReference:         result.ExternalReference,
		TransactionAmount:         result.TransactionAmount,
		TransactionAmountRefunded: result.TransactionAmountRefunded,
		NetAmount:                 result.NetAmount,
		CouponAmount:              result.CouponAmount,
		CurrencyID:                result.CurrencyID,
		PaymentMethodID:           result.PaymentMethodID,
		PaymentTypeID:             result.PaymentTypeID,
		Installments:              result.Installments,
		IssuerID:                  result.IssuerID,
		LiveMode:                  result.LiveMode,
		Captured:                  result.Captured,
		DateCreated:               result.DateCreated.Format(time.RFC3339),
		DateApproved:              result.DateApproved.Format(time.RFC3339),
		DateLastUpdated:           result.DateLastUpdated.Format(time.RFC3339),
		Payer: payment.MPPaymentStatusPayer{
			ID:        result.Payer.ID,
			Email:     result.Payer.Email,
			FirstName: result.Payer.FirstName,
			LastName:  result.Payer.LastName,
			Type:      result.Payer.Type,
			Identification: payment.MPPaymentStatusIdentif{
				Type:   result.Payer.Identification.Type,
				Number: result.Payer.Identification.Number,
			},
			Phone: payment.MPPaymentStatusPhone{
				AreaCode: result.Payer.Phone.AreaCode,
				Number:   result.Payer.Phone.Number,
			},
		},
		Card:       card,
		FeeDetails: feeDetails,
		TransactionDetails: payment.MPPaymentStatusTransaction{
			NetReceivedAmount: result.TransactionDetails.NetReceivedAmount,
			TotalPaidAmount:   result.TransactionDetails.TotalPaidAmount,
			InstallmentAmount: result.TransactionDetails.InstallmentAmount,
			OverpaidAmount:    result.TransactionDetails.OverpaidAmount,
		},
	}, nil
}

func (s *paymentService) ValidateWebhookSignature(xSignature, xRequestID, dataID string) error {
	if s.webhookSecret == "" {
		s.warnNoWebhookSecretOnce.Do(func() {
			customlogger.Warn(nil, "MERCADOPAGO_WEBHOOK_SECRET sin configurar, webhook de pagos aceptando notificaciones sin validar firma",
				customlogger.TagMethod("ValidateWebhookSignature"))
		})
		return nil
	}
	return s.mpClient.ValidateWebhookSignature(xSignature, xRequestID, dataID, s.webhookSecret)
}

func (s *paymentService) HandleWebhook(ctx *gin.Context, notification payment.WebhookNotification) error {
	customlogger.Info(ctx, "handling MP webhook", customlogger.TagMethod("HandleWebhook"), customlogger.Tag("type", notification.Type))

	if notification.Type != "payment" {
		customlogger.Info(ctx, "ignoring non-payment webhook", customlogger.Tag("type", notification.Type))
		return nil
	}

	mpPaymentID := notification.Data.ID
	if mpPaymentID == "" {
		customlogger.Warn(ctx, "webhook missing data.id")
		return fmt.Errorf("webhook missing data.id")
	}

	mpID, err := strconv.Atoi(mpPaymentID)
	if err != nil {
		customlogger.Warn(ctx, "webhook invalid data.id", customlogger.Tag("data_id", mpPaymentID))
		return fmt.Errorf("webhook invalid data.id: %w", err)
	}

	result, err := s.mpClient.GetPayment(ctx, s.accessToken, mpID)
	if err != nil {
		customlogger.Error(ctx, "error fetching payment from MP webhook", err)
		return fmt.Errorf("error fetching payment from MP: %w", err)
	}

	paymentRecord, err := s.paymentDao.FindByPaymentID(ctx, mpPaymentID)
	if err != nil {
		customlogger.Error(ctx, "error finding local payment", err)
		return fmt.Errorf("error finding local payment: %w", err)
	}

	if paymentRecord == nil {
		paymentRecord, err = s.paymentDao.FindByExternalReference(ctx, mpPaymentID)
		if err != nil {
			customlogger.Error(ctx, "error finding local payment by external ref", err)
			return fmt.Errorf("error finding local payment: %w", err)
		}
	}

	if paymentRecord == nil {
		customlogger.Warn(ctx, "payment not found locally", customlogger.Tag("mp_payment_id", mpPaymentID))
		return fmt.Errorf("payment not found locally")
	}

	installmentIDStr := "nil"
	if paymentRecord.InstallmentID != nil {
		installmentIDStr = fmt.Sprintf("%d", *paymentRecord.InstallmentID)
	}
	customlogger.Info(ctx, "webhook matched local payment",
		customlogger.Tag("mp_payment_id", mpPaymentID),
		customlogger.Tag("payment_id", fmt.Sprintf("%d", paymentRecord.ID)),
		customlogger.Tag("concept", paymentRecord.Concept),
		customlogger.Tag("installment_id", installmentIDStr),
		customlogger.Tag("status", result.Status),
		customlogger.TagMethod("HandleWebhook"))

	// Guard de monto ANTES de mutar el pago local: un mismatch no debe dejar el
	// payment como approved si la cuota no se aplica. Solo aplica a pagos de
	// cuota aprobados; el resto del flujo conserva su comportamiento.
	var approvedInstallment *dbs.Installment
	if result.Status == "approved" && paymentRecord.InstallmentID != nil {
		installment, err := s.installDao.FindByID(ctx, *paymentRecord.InstallmentID)
		if err != nil {
			customlogger.Error(ctx, "error finding installment for webhook", err,
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
				customlogger.TagMethod("HandleWebhook"))
			// Fail-closed: sin cuota no se puede conciliar el pago aprobado. Se
			// usa el mismo tratamiento que el mismatch de monto para que el
			// controller responda 5xx y MP reintente/alerte.
			return &paymentTypedError{kind: ErrPaymentAmountMismatch, msg: "error consultando cuota"}
		}
		if installment == nil {
			customlogger.Error(ctx, "installment not found for webhook", nil,
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
				customlogger.TagMethod("HandleWebhook"))
			return &paymentTypedError{kind: ErrPaymentAmountMismatch, msg: "cuota no encontrada"}
		}
		// El precio puede cambiar entre que se inicia el pago y que MP lo
		// confirma. El monto registrado ya se validó contra la cuota al crear el
		// pago, así que también es válido.
		if math.Abs(result.TransactionAmount-installment.Amount) > 0.01 &&
			math.Abs(result.TransactionAmount-paymentRecord.Amount) > 0.01 {
			customlogger.Error(ctx, "webhook payment amount does not match installment", nil,
				customlogger.Tag("installment_id", fmt.Sprintf("%d", installment.ID)),
				customlogger.Tag("expected_amount", fmt.Sprintf("%.2f", installment.Amount)),
				customlogger.Tag("received_amount", fmt.Sprintf("%.2f", result.TransactionAmount)),
				customlogger.TagMethod("HandleWebhook"))
			return &paymentTypedError{kind: ErrPaymentAmountMismatch, msg: ErrPaymentAmountMismatch.Error()}
		}
		approvedInstallment = installment
	}

	if err := s.paymentDao.UpdateStatus(ctx, paymentRecord.ID, result.Status, result.StatusDetail); err != nil {
		customlogger.Error(ctx, "error updating payment status from webhook", err)
		return fmt.Errorf("error updating payment status: %w", err)
	}

	rawResp, _ := json.Marshal(result)
	if err := s.paymentDao.UpdateRawResponse(ctx, paymentRecord.ID, string(rawResp)); err != nil {
		customlogger.Warn(ctx, "error updating raw response from webhook")
	}

	// Pago de cuota aprobado: confirmar la cuota y avanzar el ciclo mensual (D6/D7).
	if result.Status == "approved" && paymentRecord.InstallmentID != nil && approvedInstallment != nil {
		installment := approvedInstallment
		teamIDStr := "nil"
		if installment.TeamID != nil {
			teamIDStr = fmt.Sprintf("%d", *installment.TeamID)
		}
		subIDStr := "nil"
		if installment.SubscriptionID != nil {
			subIDStr = fmt.Sprintf("%d", *installment.SubscriptionID)
		}
		customlogger.Info(ctx, "webhook resolving installment",
			customlogger.Tag("installment_id", fmt.Sprintf("%d", installment.ID)),
			customlogger.Tag("installment_number", fmt.Sprintf("%d", installment.InstallmentNumber)),
			customlogger.Tag("subscription_id", subIDStr),
			customlogger.Tag("team_id", teamIDStr),
			customlogger.Tag("status", installment.Status),
			customlogger.TagMethod("HandleWebhook"))

		if installment.TeamID != nil {
			// Cuota de equipo (change suscripcion-teams-split D10)
			if err := s.applyApprovedTeamInstallment(ctx, paymentRecord, mpPaymentID); err != nil {
				return fmt.Errorf("error confirming team installment: %w", err)
			}
		} else {
			// Cuota de tier (D6/D7)
			if err := s.applyApprovedInstallment(ctx, paymentRecord, mpPaymentID); err != nil {
				return fmt.Errorf("error confirming installment: %w", err)
			}
		}
	}

	customlogger.Info(ctx, "webhook processed successfully",
		customlogger.Tag("payment_id", fmt.Sprintf("%d", paymentRecord.ID)),
		customlogger.Tag("status", result.Status),
	)

	return nil
}

// validateOwnedInstallment valida que la cuota a pagar exista y pertenezca al
// usuario autenticado. Aplica por igual a cuotas de suscripción de tier
// (`subscription_id`) y de membresía de equipo (`team_id`), ya que `Installment`
// guarda el dueño en `user_id` en ambos casos. Se ejecuta antes de contactar a
// Mercado Pago para evitar pagos de cuotas inexistentes o ajenas (IDOR).
func (s *paymentService) validateOwnedInstallment(ctx *gin.Context, installmentID int64) (*dbs.Installment, error) {
	installment, err := s.installDao.FindByID(ctx, installmentID)
	if err != nil {
		return nil, fmt.Errorf("error finding installment: %w", err)
	}
	if installment == nil {
		return nil, fmt.Errorf("cuota de suscripcion no encontrada")
	}

	authUserID, ok := utils.GetAuthUserID(ctx)
	if !ok {
		return nil, fmt.Errorf("usuario autenticado no encontrado en el contexto")
	}
	if installment.UserID != authUserID {
		return nil, fmt.Errorf("la cuota no pertenece al usuario autenticado")
	}

	return installment, nil
}

// applyApprovedInstallment confirma una cuota pagada y genera la siguiente (D6/D7),
// todo en una transacción GORM. El marcado es condicional (`WHERE status='pending'`,
// MarkPaidConditional): la doble notificación del webhook no tiene efectos (idempotencia).
// Solo se aplica a cuotas de suscripción de tier (`subscription_id`); las de equipo
// (change suscripcion-teams-split) quedan marcadas como paid y el resto del flujo
// lo completa ese change.
func (s *paymentService) applyApprovedInstallment(ctx *gin.Context, paymentRecord *dbs.Payment, mpPaymentID string) error {
	if s.db == nil {
		return fmt.Errorf("payment service sin db configurada")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		insDao := daos.NewInstallmentDao(tx)
		subDao := daos.NewTierSubscriptionDao(tx)
		urDao := daos.NewUserRoleDao(tx)

		marked, err := insDao.MarkPaidConditional(ctx, *paymentRecord.InstallmentID, &paymentRecord.ID, &mpPaymentID)
		if err != nil {
			return err
		}
		if !marked {
			customlogger.Warn(ctx, "installment already paid, webhook is a duplicate",
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
				customlogger.TagMethod("applyApprovedInstallment"))
			return nil
		}

		installment, err := insDao.FindByID(ctx, *paymentRecord.InstallmentID)
		if err != nil {
			return err
		}
		if installment == nil {
			return fmt.Errorf("installment %d not found after marking paid", *paymentRecord.InstallmentID)
		}
		if installment.SubscriptionID == nil {
			return nil // cuota de equipo: el flujo de split lo completa (change 2)
		}

		sub, err := subDao.FindByID(ctx, *installment.SubscriptionID)
		if err != nil {
			return err
		}
		if sub == nil {
			return fmt.Errorf("subscription %d not found", *installment.SubscriptionID)
		}

		customlogger.Info(ctx, "applyApprovedInstallment confirming",
			customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
			customlogger.Tag("installment_number", fmt.Sprintf("%d", installment.InstallmentNumber)),
			customlogger.Tag("sub_id", fmt.Sprintf("%d", sub.ID)),
			customlogger.Tag("sub_tier_id", fmt.Sprintf("%d", sub.TierID)),
			customlogger.Tag("sub_status", sub.Status),
			customlogger.Tag("paid_installments_before", fmt.Sprintf("%d", sub.PaidInstallments)),
			customlogger.TagMethod("applyApprovedInstallment"))

		if err := subDao.IncrementPaidInstallments(ctx, sub.ID); err != nil {
			return err
		}

		if installment.InstallmentNumber == 1 {
			// Confirmado el pago de la cuota #1: la sub del nuevo tier pasa a
			// active, y la sub activa del tier anterior se cierra (ended) en la
			// misma transacción. El orden es obligatorio en este orden: el índice
			// parcial uq_sub_ids_user_role_active exige una sola sub active por
			// (user_id, role_id), y se chequea por statement — la vieja debe quedar
			// ended ANTES de activar la nueva. ChangeTier no cierra la vieja al
			// crear el pendiente (la nueva queda first_payment_pending y la vieja
			// sigue active), así que el cierre vive acá.
			activeSub, err := subDao.FindActiveByUserRole(ctx, sub.UserID, sub.RoleID, string(constants.SubscriptionStatusActive))
			if err != nil {
				return err
			}
			if activeSub != nil && activeSub.ID != sub.ID {
				if err := subDao.SetEnded(ctx, activeSub.ID); err != nil {
					return err
				}
				customlogger.Info(ctx, "applyApprovedInstallment ended previous sub",
					customlogger.Tag("old_sub_id", fmt.Sprintf("%d", activeSub.ID)),
					customlogger.Tag("old_sub_tier_id", fmt.Sprintf("%d", activeSub.TierID)),
					customlogger.Tag("new_sub_id", fmt.Sprintf("%d", sub.ID)),
					customlogger.TagMethod("applyApprovedInstallment"))
			}
			if err := subDao.Activate(ctx, sub.ID); err != nil {
				return err
			}
			customlogger.Info(ctx, "applyApprovedInstallment updating tier",
				customlogger.Tag("user_id", fmt.Sprintf("%d", sub.UserID)),
				customlogger.Tag("role_id", fmt.Sprintf("%d", sub.RoleID)),
				customlogger.Tag("new_tier_id", fmt.Sprintf("%d", sub.TierID)),
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
				customlogger.TagMethod("applyApprovedInstallment"))
			if err := urDao.UpdateTier(ctx, sub.UserID, sub.RoleID, sub.TierID); err != nil {
				return err
			}
		}

		return insDao.Create(ctx, NextTierInstallment(sub, installment))
	})
}

// applyApprovedTeamInstallment confirma una cuota de equipo pagada (D10):
// - Marca la cuota paid idempotentemente
// - Incrementa paid_installments del team_user
// - Si era la cuota #1, activa la membresía (subscription_status = active)
// - Genera la siguiente cuota con NextTeamInstallment
func (s *paymentService) applyApprovedTeamInstallment(ctx *gin.Context, paymentRecord *dbs.Payment, mpPaymentID string) error {
	if s.db == nil {
		return fmt.Errorf("payment service sin db configurada")
	}

	var paid *dbs.Installment
	err := s.db.Transaction(func(tx *gorm.DB) error {
		insDao := daos.NewInstallmentDao(tx)
		tuDao := daos.NewTeamUserDao(tx)

		marked, err := insDao.MarkPaidConditional(ctx, *paymentRecord.InstallmentID, &paymentRecord.ID, &mpPaymentID)
		if err != nil {
			return err
		}
		if !marked {
			customlogger.Warn(ctx, "team installment already paid, webhook is a duplicate",
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *paymentRecord.InstallmentID)),
				customlogger.TagMethod("applyApprovedTeamInstallment"))
			return nil
		}

		installment, err := insDao.FindByID(ctx, *paymentRecord.InstallmentID)
		if err != nil {
			return err
		}
		if installment == nil {
			return fmt.Errorf("installment %d not found after marking paid", *paymentRecord.InstallmentID)
		}
		if installment.TeamID == nil || installment.UserID == 0 {
			return fmt.Errorf("installment %d missing team_id or user_id", *paymentRecord.InstallmentID)
		}

		// Buscar el team_user para obtener su ID
		teamUser, err := tuDao.FindByTeamAndUser(ctx, *installment.TeamID, installment.UserID)
		if err != nil {
			return err
		}
		if teamUser == nil {
			return fmt.Errorf("team_user not found for team_id=%d user_id=%d", *installment.TeamID, installment.UserID)
		}

		// Incrementar paid_installments del team_user
		if err := tuDao.IncrementPaidInstallments(ctx, teamUser.ID); err != nil {
			return err
		}

		// Si era la cuota #1, activar membresía
		if installment.InstallmentNumber == 1 {
			if err := tuDao.ActivateSubscription(ctx, teamUser.ID); err != nil {
				return err
			}
		}

		paid = installment
		// Generar siguiente cuota de equipo
		nextIns := NextTeamInstallment(teamUser, installment)
		if nextIns == nil {
			return nil
		}
		return insDao.Create(ctx, nextIns)
	})
	// Un webhook repetido no llega a marcar la cuota, así que no avisa dos veces.
	if err == nil && paid != nil {
		s.notifyTeamPayment(paid)
	}
	return err
}

// notifyTeamPayment le avisa al entrenador que un corredor pagó.
func (s *paymentService) notifyTeamPayment(installment *dbs.Installment) {
	appNotifier.Run("PaymentReceived", func() {
		team, err := s.teamDao.FindByID(nil, *installment.TeamID)
		if err != nil || team == nil {
			return
		}
		name := "Un corredor"
		if users, err := daos.NewUserDao(s.db).FindNamesByIDs(nil, []int64{installment.UserID}); err == nil && len(users) > 0 {
			name = strings.TrimSpace(users[0].Name + " " + users[0].Surname)
		}
		appNotifier.Send([]int64{team.OwnerID}, Notice{
			Type: "payment_received", Title: "Recibiste un pago",
			Body:  fmt.Sprintf("%s pagó la cuota %d de %s.", name, installment.InstallmentNumber, team.Name),
			Route: "/profile/payments",
		})
	})
}

func (s *paymentService) mapPaymentResponse(p *dbs.Payment) *payment.PaymentResponse {
	var externalRef string
	if p.ExternalRef != nil {
		externalRef = *p.ExternalRef
	}
	return &payment.PaymentResponse{
		ID:              p.ID,
		PreferenceID:    p.PreferenceID,
		PaymentID:       p.PaymentID,
		ExternalRef:     externalRef,
		Concept:         p.Concept,
		Description:     p.Description,
		Amount:          p.Amount,
		CurrencyID:      p.CurrencyID,
		Status:          p.Status,
		StatusDetail:    p.StatusDetail,
		PaymentMethodID: p.PaymentMethodID,
		Installments:    p.Installments,
		PayerEmail:      p.PayerEmail,
		CreatedAt:       p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// resolveTeamSplitConfig obtiene el token del dueño del equipo, su public_key y
// calcula la comisión marketplace_fee. Debe llamarse con un installment_id válido
// de tipo team_subscription.
func (s *paymentService) resolveTeamSplitConfig(ctx *gin.Context, installmentID *int64, preloaded *dbs.Installment) (accessToken string, marketplaceFee float64, sellerUserID int64, sellerPublicKey string, err error) {
	if installmentID == nil {
		return "", 0, 0, "", &paymentTypedError{kind: ErrPaymentInvalid, msg: "installment_id requerido para team_subscription"}
	}

	installment := preloaded
	if installment == nil {
		installment, err = s.installDao.FindByID(ctx, *installmentID)
		if err != nil {
			customlogger.Error(ctx, "error finding installment for split", err,
				customlogger.Tag("installment_id", fmt.Sprintf("%d", *installmentID)),
				customlogger.TagMethod("resolveTeamSplitConfig"))
			return "", 0, 0, "", fmt.Errorf("error consultando cuota")
		}
	}
	if installment == nil {
		return "", 0, 0, "", ErrPaymentInstallmentNotFound
	}
	if installment.TeamID == nil {
		return "", 0, 0, "", &paymentTypedError{kind: ErrPaymentInvalid, msg: "la cuota no pertenece a un equipo"}
	}

	team, err := s.teamDao.FindByID(ctx, *installment.TeamID)
	if err != nil {
		customlogger.Error(ctx, "error finding team for split", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", *installment.TeamID)),
			customlogger.TagMethod("resolveTeamSplitConfig"))
		return "", 0, 0, "", fmt.Errorf("error consultando equipo")
	}
	if team == nil {
		return "", 0, 0, "", ErrPaymentTeamNotFound
	}

	ownerID := team.OwnerID
	conn, err := s.sellerConnDao.FindByUserAndClient(ctx, ownerID, s.clientID)
	if err != nil {
		customlogger.Error(ctx, "error finding seller connection", err,
			customlogger.Tag("owner_id", fmt.Sprintf("%d", ownerID)),
			customlogger.TagMethod("resolveTeamSplitConfig"))
		return "", 0, 0, "", fmt.Errorf("error consultando conexión del entrenador")
	}
	if conn == nil || conn.Status != string(constants.SellerConnectionStatusAuthorized) {
		customlogger.Warn(ctx, "team owner not connected to MP",
			customlogger.Tag("team_id", fmt.Sprintf("%d", team.ID)),
			customlogger.Tag("owner_id", fmt.Sprintf("%d", ownerID)),
			customlogger.TagMethod("resolveTeamSplitConfig"))
		return "", 0, 0, "", ErrPaymentSellerNotConnected
	}

	// La public_key se guarda al conectar la cuenta (OAuth). Sin ella no se puede
	// tokenizar la tarjeta de forma coherente con el access token del vendedor.
	if conn.PublicKey == "" {
		customlogger.Warn(ctx, "team owner connected before public_key was stored",
			customlogger.Tag("team_id", fmt.Sprintf("%d", team.ID)),
			customlogger.Tag("owner_id", fmt.Sprintf("%d", ownerID)),
			customlogger.TagMethod("resolveTeamSplitConfig"))
		return "", 0, 0, "", &paymentTypedError{kind: ErrPaymentSellerNotConnected, msg: "el entrenador debe reconectar su cuenta de Mercado Pago"}
	}

	// Descifrar access_token
	decrypted, err := s.encryptor.Decrypt(conn.AccessToken)
	if err != nil {
		customlogger.Error(ctx, "error decrypting access token", err,
			customlogger.Tag("owner_id", fmt.Sprintf("%d", ownerID)),
			customlogger.TagMethod("resolveTeamSplitConfig"))
		return "", 0, 0, "", fmt.Errorf("error descifrando token del entrenador")
	}

	// Obtener marketplace_fee_percent (default 5%)
	feePercent, setting, err := s.settingDao.Get(ctx, "marketplace_fee_percent", 5.0)
	if err != nil {
		customlogger.Error(ctx, "error getting marketplace fee", err,
			customlogger.TagMethod("resolveTeamSplitConfig"))
		feePercent = 5.0
	}
	if setting == nil {
		feePercent = 5.0
	}

	// Calcular fee redondeado (moneda local, 2 decimales)
	marketplaceFee = float64(int(installment.Amount*feePercent/100*100+0.5)) / 100

	return decrypted, marketplaceFee, ownerID, conn.PublicKey, nil
}

func (s *paymentService) GenerateTestCardToken(ctx *gin.Context, req payment.TestCardTokenRequest) (*payment.TestCardTokenResponse, error) {
	customlogger.Info(ctx, "generating test card token", customlogger.TagMethod("GenerateTestCardToken"))

	// La public_key debe ser coherente con el access token con el que se creará el
	// pago: la del vendedor (dueño del equipo) en team_subscription, la del
	// integrador en el resto. Mezclarlas produce "Invalid users involved".
	publicKey := s.publicKey
	if req.Concept == string(constants.PaymentConceptTeamSubscription) {
		_, _, _, sellerPublicKey, err := s.resolveTeamSplitConfig(ctx, req.InstallmentID, nil)
		if err != nil {
			return nil, err
		}
		publicKey = sellerPublicKey
	}

	token, err := s.mpClient.GenerateCardToken(ctx, publicKey,
		req.CardNumber,
		req.ExpirationMonth,
		req.ExpirationYear,
		req.SecurityCode,
		req.CardholderName,
		req.IdentificationType,
		req.IdentificationNumber,
		"MLA",
	)
	if err != nil {
		customlogger.Error(ctx, "error generating card token", err)
		return nil, fmt.Errorf("error generating card token: %w", err)
	}

	return &payment.TestCardTokenResponse{
		Token: token,
	}, nil
}
