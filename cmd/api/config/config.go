package config

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

const (
	warmupBaseURLDefault         = "https://paceron-backend-as9c.onrender.com"
	warmupIntervalMinutesDefault = 13
	defaultDBPoolSize            = 5
	defaultDBConnMaxLifetime     = 3 * time.Minute
)

// WarmupConfig contiene los parámetros del worker que consulta el endpoint de
// salud del backend.
type WarmupConfig struct {
	BaseURL  string
	Interval time.Duration
	Warning  string
}

// LoadWarmupConfig resuelve la configuración del warmup desde el entorno. Una
// URL inválida deshabilita únicamente el worker; un intervalo inválido vuelve
// al default para que la API pueda seguir arrancando.
func LoadWarmupConfig() WarmupConfig {
	return parseWarmupConfig(os.Getenv("WARMUP_BASE_URL"), os.Getenv("WARMUP_INTERVAL_MINUTES"))
}

func parseWarmupConfig(baseURL, intervalMinutes string) WarmupConfig {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = warmupBaseURLDefault
	}

	cfg := WarmupConfig{}
	parsedURL, err := url.Parse(baseURL)
	if err != nil || !isValidWarmupOrigin(parsedURL) {
		cfg.Warning = fmt.Sprintf("WARMUP_BASE_URL %q no es un origen HTTP(S) válido; warmup deshabilitado", baseURL)
	} else {
		cfg.BaseURL = strings.TrimRight(baseURL, "/")
	}

	minutes := int64(warmupIntervalMinutesDefault)
	if strings.TrimSpace(intervalMinutes) != "" {
		parsedMinutes, parseErr := strconv.ParseInt(strings.TrimSpace(intervalMinutes), 10, 64)
		if parseErr != nil || parsedMinutes <= 0 || parsedMinutes > int64(^uint64(0)>>1)/int64(time.Minute) {
			cfg.Warning = appendWarmupWarning(cfg.Warning, fmt.Sprintf("WARMUP_INTERVAL_MINUTES %q inválido; se usarán %d minutos", intervalMinutes, warmupIntervalMinutesDefault))
		} else {
			minutes = parsedMinutes
		}
	}
	cfg.Interval = time.Duration(minutes) * time.Minute
	return cfg
}

func isValidWarmupOrigin(parsedURL *url.URL) bool {
	if parsedURL == nil || parsedURL.Hostname() == "" || parsedURL.User != nil || parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		return false
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return false
	}
	return parsedURL.Path == "" || parsedURL.Path == "/"
}

func appendWarmupWarning(current, next string) string {
	if current == "" {
		return next
	}
	return current + "; " + next
}

type Environment int

const (
	Development Environment = iota
	Stage
	Production

	_production    = "production"
	_goEnvironment = "GO_ENVIRONMENT"
	_prod          = "prod"
	_test          = "test"
	_env           = "environment"
	_localScope    = "LOCAL"
)

// stageFlag es el mecanismo explícito para pegarle a la base/storage de producción
// de Supabase. Todo lo demás (nada, cualquier otro valor, CI, go test) usa testing
// stage por default — a propósito, para que un Render mal configurado o un `go run`
// suelto nunca toquen producción por accidente. No es lo mismo que Environment/
// GetEnvironment(): eso gobierna cómo se carga la config (local/test/prod), esto
// gobierna A CUÁL proyecto de Supabase apunta.
const stageFlag = "--stage=production"

// localStageFlag habilita el entorno 100% local del docker-compose (Postgres +
// storage S3-compatible) en vez de Supabase. Opt-in explícito y no default por la
// misma razón que stageFlag: invertirlos cambiaría el comportamiento de los dos
// servicios de Render, que resuelven a testing/producción por el default.
//
// Si un dev se olvida del flag, cae en testing cloud a propósito (no se toca
// producción) y el log de arranque dice "stage resolved: testing", que es la
// señal visible de que faltaba el flag. Ver IsLocalStage.
const localStageFlag = "--stage=local"

// IsProductionStage indica si el proceso arrancó explícitamente con --stage=production.
// Sin ese flag exacto, siempre es testing stage.
func IsProductionStage() bool {
	for _, arg := range os.Args[1:] {
		if arg == stageFlag {
			return true
		}
	}
	return false
}

// IsLocalStage indica si el proceso arrancó con --stage=local, es decir, si debe
// resolver base y storage contra el entorno local del docker-compose.
//
// Precedencia sobre --stage=production si vienen los dos: local gana porque es el
// ambiente con menos consecuencias si la resolución queda mal. Conectarse a la base
// local es reversible (make local-reset); haber tocado producción, no.
func IsLocalStage() bool {
	for _, arg := range os.Args[1:] {
		if arg == localStageFlag {
			return true
		}
	}
	return false
}

type DB struct {
	Username string
	Password string
	Host     string
	Port     string
	Name     string
	// SSLMode explícito (DB_SSLMODE o ?sslmode= en la URL). Vacío = lo decide el
	// host, ver postgresdb.ConnString.
	SSLMode            string
	MaxIdleConnections int
	MaxOpenConnections int
	ConnMaxLifetime    time.Duration
}

type MailerConfig struct {
	APIKey string
	From   string
}

type MercadoPago struct {
	AccessToken       string
	PublicKey         string
	WebhookSecret     string
	WebhookURL        string
	CurrencyID        string
	OAuthClientID     string
	OAuthClientSecret string
	OAuthRedirectURI  string
	OAuthTestToken    bool
	// A dónde vuelve el navegador tras el callback de OAuth. Dos valores
	// porque los destinos son de naturaleza distinta (origen HTTPS vs. deep
	// link de la app) y cambian por separado entre entornos. Cuál se usa lo
	// decide el target codificado en el state — ver domains/mpconnect/state.go.
	OAuthWebReturnURL string
	OAuthAppReturnURL string
}

type StorageConfig struct {
	Endpoint        string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	// ForcePathStyle hace que el SDK S3 direccione como
	// host/bucket/key en vez de bucket.host/key. Supabase Storage lo exige
	// siempre; el storage local también (RustFS solo soporta path-style
	// salvo que se le configuren dominios). Queda configurable igual para no
	// dejar el comportamiento clavado en el código. Default true.
	ForcePathStyle bool
	// PublicBaseURL es la base de las URLs públicas de los objetos (avatar,
	// ícono de equipo). Vacío = se deriva del endpoint, que es lo correcto
	// para Supabase pero no para un S3 local (ver storageclient.PublicBaseURL).
	// Solo el stage local la setea.
	PublicBaseURL string
}

var (
	MyDB                 DB
	JWTSecret            string
	JWTIssuer            string
	JWTAudience          string
	AccessTokenDuration  time.Duration
	RefreshTokenDuration time.Duration
	MyMailer             MailerConfig
	MyMP                 MercadoPago
	TokenEncryptionKey   string
	MyStorage            StorageConfig
	AttendanceBaseURL    string
)

func (d Environment) String() string {
	return [...]string{"dev", "stage", "prod"}[d]
}

func GetFromString(s string) Environment {
	switch s {
	case "prod":
		return Production
	case "stage":
		return Stage
	default:
		return Development
	}
}

func GetEnvironment() string {
	return os.Getenv(_env)
}

func IsProduction() bool {
	return strings.Contains(GetEnvironment(), _prod)
}

func IsTest() bool {
	return strings.Contains(GetEnvironment(), _test)
}

func GetTestContext() *gin.Context {
	gin.SetMode(gin.ReleaseMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	return ctx
}

func init() {
	LoadValues()
}

func LoadValues() {
	godotenv.Load()

	// --stage=local lee su configuracion de .env.local. Sin esto el archivo
	// seria inerte para el backend: `docker compose --env-file .env.local` si lo
	// leeria, pero las vars que carga el proceso (S3_*, DATABASE_URL) nunca
	// llegarian, y el unico modo de pasarlas seria exportandolas a mano.
	//
	// Overload y no Load a proposito: con Load, .env (que es el compartido con
	// las credenciales de Supabase) ya habria definido S3_* y ganaria, que es
	// justo lo contrario de lo que se quiere al pedir explicitamente --stage=local.
	//
	// Solo bajo el flag: sin el, .env.local se ignora por completo, asi que no
	// hay forma de que contaminar testing o produccion por accidente.
	if IsLocalStage() {
		godotenv.Overload(".env.local")
	}

	if IsProduction() {
		initProd()
		return
	}

	if IsTest() {
		initTest()
		return
	}

	initLocal()
}

func initLocal() {
	loadDBConfig()
	loadSeedingConfig()
	loadMailerConfig()
	loadMercadoPagoConfig()
	loadStorageConfig()
}

func initProd() {
	loadDBConfig()
	loadSeedingConfig()
	loadMailerConfig()
	loadMercadoPagoConfig()
	loadStorageConfig()
}

func initTest() {
	loadDBConfig()
	loadSeedingConfig()
	loadMailerConfig()
	loadMercadoPagoConfig()
	loadStorageConfig()
}

func loadDBConfig() {
	dbURL := stagedDatabaseURL()
	if dbURL != "" {
		MyDB = parseDatabaseURL(dbURL)
	} else {
		MyDB.Name = os.Getenv("db_name")
		MyDB.Host = os.Getenv("db_host")
		MyDB.Port = os.Getenv("db_port")
		MyDB.Username = os.Getenv("db_user")
		MyDB.Password = os.Getenv("db_password")
	}
	MyDB = LoadDBConfigDB(MyDB)
	JWTSecret = os.Getenv("JWT_SECRET")
	JWTIssuer = getEnvOrDefault("JWT_ISSUER", "paceron-backend")
	JWTAudience = getEnvOrDefault("JWT_AUDIENCE", "paceron-app")
	AccessTokenDuration = getDurationOrDefault("ACCESS_TOKEN_DURATION", 15*time.Minute)
	RefreshTokenDuration = getDurationOrDefault("REFRESH_TOKEN_DURATION", 30*24*time.Hour)
	// AttendanceBaseURL es la URL base del FRONTEND que se embebe en el QR de
	// asistencia —no la del backend, aunque el nombre histórico diga "base URL".
	// Cambia por ambiente porque el QR lo escanea el teléfono del corredor: si
	// apunta al backend, el link abre la API y responde 401 en crudo.
	//
	// El default es el servidor de desarrollo web de Expo (8081), que es contra
	// el que corre `npm run web`. OJO para probar con un teléfono físico: el
	// localhost del teléfono es el teléfono, así que hay que setear esta var con
	// la IP de la máquina en la red local (ej.
	// http://192.168.100.66:8081) o el QR no abre nada desde el celular.
	AttendanceBaseURL = getEnvOrDefault("ATTENDANCE_BASE_URL", "http://localhost:8081")
}

// stagedDatabaseURL resuelve a qué base apuntar según el stage. Default siempre
// testing — production y local exigen su flag explícito.
func stagedDatabaseURL() string {
	if IsLocalStage() {
		// El stage local lee DATABASE_URL "pelado" (no un SUPABASE_*_DATABASE_URL):
		// no hay proyecto de Supabase detrás, hay un Postgres del docker-compose.
		// El nombre viene de antes de la separación por stages, cuando esa era la
		// única variable; se revive acá con el sentido acotado al stage local.
		return os.Getenv("DATABASE_URL")
	}
	if IsProductionStage() {
		return os.Getenv("SUPABASE_PRODUCTION_DATABASE_URL")
	}
	return os.Getenv("SUPABASE_TESTING_DATABASE_URL")
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getPositiveIntOrDefault(key string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// getPositiveDurationOrDefault acepta el formato de time.ParseDuration ("3m",
// "90s", "1h"). Cualquier valor vacío, inválido o no positivo cae al default.
func getPositiveDurationOrDefault(key string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(key)))
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

// envBoolDefaultTrue lee una env var booleana con default true: solo un valor
// explícito false/0/no (case-insensitive) la desactiva; si falta o no es válido,
// queda true.
func envBoolDefaultTrue(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "false", "0", "no":
		return false
	default:
		return true
	}
}

func getDurationOrDefault(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func loadMailerConfig() {
	MyMailer.APIKey = os.Getenv("RESEND_API_KEY")
	MyMailer.From = os.Getenv("RESEND_FROM_ADDRESS")
}

const webhookSecretPlaceholder = "tu-webhook-secret-aqui"

func normalizeWebhookSecret(v string) string {
	if strings.TrimSpace(v) == webhookSecretPlaceholder {
		return ""
	}
	return strings.TrimSpace(v)
}

func loadMercadoPagoConfig() {
	MyMP.AccessToken = os.Getenv("MERCADOPAGO_ACCESS_TOKEN")
	MyMP.PublicKey = os.Getenv("MERCADOPAGO_PUBLIC_KEY")
	// placeholder de .env viejos se interpreta como vacío: activar enforcement
	// con un secret falso invalidaría TODAS las firmas de MP (401 fail-closed)
	MyMP.WebhookSecret = normalizeWebhookSecret(os.Getenv("MERCADOPAGO_WEBHOOK_SECRET"))
	MyMP.WebhookURL = getEnvOrDefault("MERCADOPAGO_WEBHOOK_URL", "")
	MyMP.CurrencyID = getEnvOrDefault("MERCADOPAGO_CURRENCY_ID", "ARS")
	MyMP.OAuthClientID = os.Getenv("MP_OAUTH_CLIENT_ID")
	MyMP.OAuthClientSecret = os.Getenv("MP_OAUTH_CLIENT_SECRET")
	MyMP.OAuthRedirectURI = os.Getenv("MP_OAUTH_REDIRECT_URI")
	MyMP.OAuthTestToken = envBoolDefaultTrue("MP_OAUTH_TEST_TOKEN")
	// Defaults pensados para correr local sin .env: 8081 es el puerto default
	// de Expo web, paceron-dev el scheme de la variante de desarrollo.
	MyMP.OAuthWebReturnURL = getEnvOrDefault("MP_OAUTH_WEB_RETURN_URL", "http://localhost:8081/mp-connect/callback")
	MyMP.OAuthAppReturnURL = getEnvOrDefault("MP_OAUTH_APP_RETURN_URL", "paceron-dev://mp-connect/callback")
	TokenEncryptionKey = os.Getenv("TOKEN_ENCRYPTION_KEY")
}

// stagedStorageEnvPrefix resuelve el prefijo de las variables de storage según el
// stage — mismo mecanismo que stagedDatabaseURL. Default siempre testing.
//
// Local usa el prefijo corto `S3_` (S3_ENDPOINT, S3_ACCESS_ID, …) porque no hay
// proyecto de Supabase detrás: son las variables que usaría cualquier S3 compatible.
func stagedStorageEnvPrefix() string {
	if IsLocalStage() {
		return "S3_"
	}
	if IsProductionStage() {
		return "SUPABASE_PRODUCTION_S3_"
	}
	return "SUPABASE_TESTING_S3_"
}

func loadStorageConfig() {
	prefix := stagedStorageEnvPrefix()
	MyStorage.Endpoint = os.Getenv(prefix + "ENDPOINT")
	MyStorage.Region = os.Getenv(prefix + "REGION")
	MyStorage.AccessKeyID = os.Getenv(prefix + "ACCESS_ID")
	MyStorage.SecretAccessKey = os.Getenv(prefix + "SECRET_KEY")
	MyStorage.Bucket = os.Getenv(prefix + "BUCKET")

	// Estas dos no van con prefijo de stage: son genéricas de S3 y su default
	// tiene que ser el mismo en los tres ambientes.
	//
	// ForcePathStyle: default true, que es lo que el código hardcodeaba antes de
	// este cambio y lo que exigen tanto Supabase Storage como el storage local.
	// S3_FORCE_PATH_STYLE=false lo desactiva para un S3 real con virtual-host-style.
	MyStorage.ForcePathStyle = envBoolDefaultTrue("S3_FORCE_PATH_STYLE")

	// PublicBaseURL: sin default a propósito. Vacío = se deriva del endpoint, el
	// comportamiento de siempre contra Supabase. El stage local la setea porque el
	// derivado es específico de Supabase y no aplica a otro S3.
	MyStorage.PublicBaseURL = os.Getenv("S3_PUBLIC_BASE_URL")
}

func parseDatabaseURL(dbURL string) DB {
	u, err := url.Parse(dbURL)
	if err != nil {
		return DB{}
	}

	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "5432"
	}

	password, _ := u.User.Password()

	return DB{
		Username: u.User.Username(),
		Password: password,
		Host:     host,
		Port:     port,
		Name:     strings.TrimPrefix(u.Path, "/"),
		SSLMode:  u.Query().Get("sslmode"),
	}
}

func LoadDBConfigDB(myDB DB) DB {
	if mode := strings.TrimSpace(os.Getenv("DB_SSLMODE")); mode != "" {
		myDB.SSLMode = mode
	}
	myDB.MaxIdleConnections = getPositiveIntOrDefault("DB_MAX_IDLE_CONNS", defaultDBPoolSize)
	myDB.MaxOpenConnections = getPositiveIntOrDefault("DB_MAX_OPEN_CONNS", defaultDBPoolSize)
	myDB.ConnMaxLifetime = getPositiveDurationOrDefault("DB_CONN_MAX_LIFETIME", defaultDBConnMaxLifetime)
	return myDB
}
