package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultUploadMultipartSize = 8 << 20
	minUploadMultipartSize     = 5 << 20
	maxUploadMultipartThreads  = 8

	// DefaultDevSessionSecret is only used when APP_ENV is not production.
	// It keeps sessions valid across restarts during development.
	DefaultDevSessionSecret = "medrouter-dev-only-session-secret-change-me"
	Version                 = "0.1.0"
)

type Config struct {
	AppEnv string
	Port   string
	// BasePath is the site prefix ("" at the root). APIPrefix is the prefix the
	// API lives under; the API is mounted at APIPrefix + "/api", so the default
	// "/medrouter" exposes it at /medrouter/api. "/" (normalized to "") puts it
	// at /api.
	BasePath       string
	APIPrefix      string
	PublicOrigin   string
	SystemName     string
	Version        string
	TrustedProxies []string

	SessionSecret        string
	SessionCookieName    string
	SessionCookieSecure  bool
	SessionTTL           time.Duration
	SessionTouchInterval time.Duration

	RegisterEnabled   bool
	InitialAdminUser  string
	InitialAdminPass  string
	InitialAdminEmail string

	SQLDSN         string
	SQLitePath     string
	DBMaxOpenConns int

	EmailVerificationEnabled bool
	EmailDebugMode           bool
	AllowEmailDebugInProd    bool
	SMTPHost                 string
	SMTPPort                 int
	SMTPUsername             string
	SMTPPassword             string
	SMTPFrom                 string
	SMTPTLSMode              string
	SMTPTimeout              time.Duration

	VerificationCodeTTL     time.Duration
	VerificationMaxAttempts int
	VerificationResend      time.Duration
	VerificationIPHourly    int

	// SMS verification is a second channel for the same codes. The vendor
	// sends template messages and the approved template fixes its variables,
	// so USMSTemplateParams names them and cannot be reworded here.
	SMSVerificationEnabled bool
	SMSDebugMode           bool
	AllowSMSDebugInProd    bool
	USMSEndpoint           string
	USMSPublicKey          string
	USMSPrivateKey         string
	USMSProjectID          string
	USMSTemplateID         string
	USMSTemplateParams     []string
	USMSSignature          string
	USMSTimeout            time.Duration

	GitHubClientID     string
	GitHubClientSecret string

	GoogleClientID     string
	GoogleClientSecret string

	OIDCIssuerURL    string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCDisplayName  string
	OIDCScopes       string

	OAuthRedirectBase string

	LoginRatePerMinute  int
	RegisterRatePerHour int

	ModelLibraryEnabled  bool
	ModelLibraryAPIURL   string
	ModelLibraryCacheTTL time.Duration
	ModelLibraryTimeout  time.Duration
	// ModelLibraryOverviewNamespace is where model overview ConfigMaps live
	// (default cubestack-system). It is read-only data for the overview tab.
	ModelLibraryOverviewNamespace string

	DatasetLibraryEnabled  bool
	DatasetLibraryAPIURL   string
	DatasetLibraryCacheTTL time.Duration
	DatasetLibraryTimeout  time.Duration

	// S3 powers the dataset and model file browser. Data itself stays in the
	// object store; MedRouter only lists keys and signs download URLs.
	S3Enabled            bool
	S3Endpoint           string
	S3PublicEndpoint     string
	S3Region             string
	S3PathStyle          bool
	S3CredentialsFile    string
	S3CredentialsProfile string
	S3AccessKeyID        string
	S3SecretAccessKey    string
	S3SessionToken       string
	S3PresignTTL         time.Duration
	S3ListCacheTTL       time.Duration
	S3HeadCacheTTL       time.Duration
	S3Timeout            time.Duration
	// S3StreamTimeout bounds one streaming response (preview content or a
	// proxied download). It is a write deadline, not a read timeout.
	S3StreamTimeout time.Duration
	// S3DownloadMode is "presign" (browser talks to the object store) or
	// "proxy" (bytes stream through MedRouter).
	S3DownloadMode string

	// S3Preview* control the in-browser preview of a single file.
	S3PreviewEnabled     bool
	S3PreviewTextWindow  int64
	S3PreviewImageMax    int64
	S3PreviewPDFMax      int64
	S3PreviewConcurrency int

	// S3Download* bound downloads. A zero limit means unlimited.
	S3DownloadMax            int64
	S3DownloadDailyQuota     int64
	S3DownloadLargeThreshold int64
	S3DownloadLargeTTL       time.Duration

	// S3Bucket is the bucket model and dataset uploads are written to. The
	// layout is fixed: models/<name>/..., models/private/<userId>/<name>/...,
	// datasets/<name>/... and datasets/private/<userId>/<name>/...
	S3Bucket string
	// Uploads are streamed through MedRouter into S3 multipart uploads.
	// MC_UPLOAD_MULTIPART_SIZE / MC_UPLOAD_MULTIPART_THREADS follow the
	// MinIO Client names and are capped at 8 MiB and 8 threads.
	UploadMultipartSize    int64
	UploadMultipartThreads int
	UploadMaxBytes         int64

	// Studio launches one-click workspaces from favorites. DryRun computes and
	// returns the plan without creating a Custom Resource, which lets the
	// resource matching be validated before write access is granted.
	StudioEnabled       bool
	StudioDryRun        bool
	StudioNamespace     string
	StudioNotebookImage string
	// StudioNotebookBaseURL replaces the scheme and host of the endpoint the
	// operator publishes. The operator reports the node address it listens on;
	// users reach the same path through the public site instead. Empty keeps
	// the operator's address.
	StudioNotebookBaseURL string
	// StudioNotebookEgress lifts the platform's outbound restriction on
	// notebooks. A notebook that installs a package or downloads a dataset does
	// so on its own behalf, and the restricted default both fails silently at
	// the network and misreports the failure as a missing import.
	StudioNotebookEgress bool
	// StudioDatasetPVC names one claim that holds every dataset as a
	// subdirectory <dataset>. Workspaces mount only their own directory via
	// subPath, so a new dataset needs a directory copy and no cluster object.
	// When empty, each dataset is expected in its own claim named by
	// StudioDatasetPVCPattern.
	StudioDatasetPVC        string
	StudioDatasetPVCPattern string
	StudioMaxWorkspaces     int
	StudioReconcileInterval time.Duration
	StudioTimeout           time.Duration

	// Fine-tuning runs a batch Job from a fixed recipe: one accelerator, a
	// baked image, and the adapter written under OutputPath.
	StudioFinetuneImage    string
	StudioFinetuneOutput   string
	StudioFinetuneDeadline time.Duration
	// StudioFinetuneMaxSamples caps the training rows. A single MXC550 runs
	// about 2 samples/s, so the full 182k-row MedMCQA set would need ~50h.
	StudioFinetuneMaxSamples int
	// StudioGatewayRouter is the AI gateway router an InferenceService
	// publishes through.
	StudioGatewayRouter string
	// StudioGPUType is the GPU product type (the node's gpu.product label,
	// e.g. MXC550) written into spec.gpuTypes for every role the platform
	// treats as a GPU role: podTemplate.resources.gpuPerPod set, or an
	// accelerator resource such as metax-tech.com/sgpu named in
	// extendedResources. CPU-only profiles do not need it.
	StudioGPUType string
	// StudioInvokeMaxBytes caps the JSON body of one Studio model run. Image
	// and NIfTI inputs are base64-encoded, so this is larger than the API body
	// limit.
	StudioInvokeMaxBytes int64

	// AuditLogEnabled records request-level usage: page views and clicks
	// reported by the browser, downloads and API calls observed server-side.
	AuditLogEnabled bool

	// Assistant is the in-app help widget: it explains how MedRouter works and
	// where to click, and refuses everything else. Answers come from a curated
	// knowledge base in internal/assistant; the model below only rewrites them,
	// so the widget still works (and costs nothing) when no model is set.
	AssistantEnabled bool
	// AssistantBaseURL is an OpenAI-compatible API root, for example
	// https://api.deepseek.com/v1. A full .../chat/completions URL also works.
	AssistantBaseURL string
	AssistantAPIKey  string
	AssistantModel   string
	AssistantTimeout time.Duration
	// AssistantMaxTokens caps one answer; the assistant answers in a few
	// sentences, so a small ceiling is enough.
	AssistantMaxTokens int
	// AssistantHourlyLimit/AssistantDailyLimit apply per signed-in account,
	// AssistantGuestDailyLimit per client IP for signed-out visitors, and
	// AssistantDailyModelCalls caps paid calls for the whole process.
	AssistantHourlyLimit     int
	AssistantDailyLimit      int
	AssistantGuestDailyLimit int
	AssistantDailyModelCalls int

	// LicenseInquiryNotifyEmail receives commercial-licence inquiries from
	// model detail pages. Empty keeps the inquiry stored and logged without
	// sending email.
	LicenseInquiryNotifyEmail string

	// DSH is the DeepSeek Harness agent runtime behind the 对话 (Chat) page.
	// MedRouter authenticates the browser session and forwards each turn to
	// dsh-api with the user id, so one dsh deployment serves every account
	// while keeping workspaces and sessions separate.
	DshEnabled        bool
	DshBaseURL        string
	DshHeadlessHost   string
	DshAPIKey         string
	DshRequestTimeout time.Duration
	DshDefaultPreset  string
	DshMaxPromptChars int
	// DshProviderPrefix is the pi-ai provider id prefix the dsh runtime uses
	// for each deployed inference service (provider = prefix + workspace name).
	DshProviderPrefix string
	// DshExternalModelsFile is a JSON document (mounted from a Secret) listing
	// OpenAI-compatible models outside the platform's own deployments. Empty
	// disables external models.
	DshExternalModelsFile string
	// DshExternalProviderPrefix namespaces those routes so an external id can
	// never collide with a deployed service name.
	DshExternalProviderPrefix string
	// DshDeploymentName/Namespace identify the dsh Deployment MedRouter rolls
	// when the set of running inference services changes, so the runtime
	// regenerates its model catalog. Empty disables the sync.
	DshDeploymentName      string
	DshDeploymentNamespace string

	// Uploads are written into a volume shared with the dsh pod. The root is
	// the gateway-side mount point; Mount is the same directory as the dsh
	// container sees it and is what the agent reads.
	DshUploadRoot            string
	DshUploadMount           string
	DshUploadMaxBytes        int64
	DshUploadMaxFiles        int
	DshUploadRetention       time.Duration
	DshUploadMaxFilesPerUser int

	// Science is the separate DeepSeek Harness runtime behind the 科研
	// (Science) page. It mounts dsh-science and keeps its own data volume,
	// workspace and upload directory so research data cannot fill or read the
	// chat volume. It shares DshAPIKey and the model catalog with Chat.
	ScienceEnabled               bool
	ScienceBaseURL               string
	ScienceHeadlessHost          string
	ScienceDefaultPreset         string
	ScienceMaxPromptChars        int
	ScienceDeploymentName        string
	ScienceDeploymentNamespace   string
	ScienceUploadRoot            string
	ScienceUploadMount           string
	ScienceUploadMaxBytes        int64
	ScienceUploadMaxFiles        int
	ScienceUploadRetention       time.Duration
	ScienceUploadMaxFilesPerUser int
}

// defaultFinetuneImage is pinned by digest: a fine-tune must run the exact
// stack it was validated against, not whatever a floating tag points at now.
const defaultFinetuneImage = "harbor.isuanova.com/clyang/medrouter-lora@sha256:88ebff1ee999637a2da0efaf893de03418d8fe7fca0e40f134c35198d6fa2f78"

// Load reads configuration from the environment. A .env file in the working
// directory is loaded when present (development convenience).
func Load() (*Config, error) {
	_ = godotenv.Load()

	appEnv := strings.ToLower(getenv("APP_ENV", "development"))

	basePath := normalizeBasePath(os.Getenv("BASE_PATH"))
	apiPrefix, err := normalizeAPIPrefix(os.Getenv("API_PREFIX"))
	if err != nil {
		return nil, err
	}

	// An empty S3 endpoint means the standard AWS S3 endpoint for the region.
	// Custom endpoints (Ceph RGW, MinIO) default to path-style addressing;
	// real AWS prefers virtual-hosted addressing.
	s3Endpoint := strings.TrimRight(strings.TrimSpace(os.Getenv("S3_ENDPOINT")), "/")
	s3PathStyleDefault := s3Endpoint != ""

	// The assistant is on by default only when an endpoint and a model are
	// configured: an enabled widget with no model still works, but a fresh
	// deployment should not advertise a feature the operator never set up.
	assistantBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ASSISTANT_BASE_URL")), "/")
	assistantModel := strings.TrimSpace(os.Getenv("ASSISTANT_MODEL"))

	cfg := &Config{
		AppEnv:         appEnv,
		Port:           getenv("PORT", "3000"),
		BasePath:       basePath,
		APIPrefix:      apiPrefix,
		PublicOrigin:   strings.TrimRight(getenv("PUBLIC_ORIGIN", "http://localhost:5173"), "/"),
		SystemName:     getenv("SYSTEM_NAME", "MedRouter"),
		Version:        Version,
		TrustedProxies: splitCSV(os.Getenv("TRUSTED_PROXIES")),

		SessionSecret:        os.Getenv("SESSION_SECRET"),
		SessionCookieName:    getenv("SESSION_COOKIE_NAME", "medrouter_session"),
		SessionCookieSecure:  boolEnv("SESSION_COOKIE_SECURE", appEnv == "production"),
		SessionTTL:           daysEnv("SESSION_TTL_DAYS", 30),
		SessionTouchInterval: secondsEnv("SESSION_TOUCH_INTERVAL_SECONDS", 3600),

		RegisterEnabled:   boolEnv("REGISTER_ENABLED", true),
		InitialAdminUser:  os.Getenv("INITIAL_ADMIN_USERNAME"),
		InitialAdminPass:  os.Getenv("INITIAL_ADMIN_PASSWORD"),
		InitialAdminEmail: os.Getenv("INITIAL_ADMIN_EMAIL"),

		SQLDSN:         strings.TrimSpace(os.Getenv("SQL_DSN")),
		SQLitePath:     getenv("SQLITE_PATH", "data/medrouter.db"),
		DBMaxOpenConns: intEnv("DB_MAX_OPEN_CONNS", 10),

		// Phone/SMS is the default sign-up verification channel; email codes stay
		// available but are opt-in.
		EmailVerificationEnabled: boolEnv("EMAIL_VERIFICATION_ENABLED", false),
		EmailDebugMode:           boolEnv("EMAIL_DEBUG_MODE", appEnv != "production"),
		AllowEmailDebugInProd:    boolEnv("ALLOW_EMAIL_DEBUG_IN_PRODUCTION", false),
		SMTPHost:                 os.Getenv("SMTP_HOST"),
		SMTPPort:                 intEnv("SMTP_PORT", 465),
		SMTPUsername:             os.Getenv("SMTP_USERNAME"),
		SMTPPassword:             os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                 getenv("SMTP_FROM", "MedRouter <no-reply@medrouter.local>"),
		SMTPTLSMode:              strings.ToLower(getenv("SMTP_TLS_MODE", "implicit")),
		SMTPTimeout:              secondsEnv("SMTP_TIMEOUT_SECONDS", 10),

		VerificationCodeTTL:     secondsEnv("VERIFICATION_CODE_TTL_SECONDS", 600),
		VerificationMaxAttempts: intEnv("VERIFICATION_MAX_ATTEMPTS", 5),
		VerificationResend:      secondsEnv("VERIFICATION_RESEND_COOLDOWN_SECONDS", 60),
		VerificationIPHourly:    intEnv("VERIFICATION_IP_HOURLY_LIMIT", 10),

		// On by default outside production, where debug mode logs the code
		// instead of sending it. Production must opt in together with the USMS
		// credentials (see the guard below), so an upgrade never turns into an
		// outage on a host that has no SMS gateway configured.
		SMSVerificationEnabled: boolEnv("SMS_VERIFICATION_ENABLED", appEnv != "production"),
		SMSDebugMode:           boolEnv("SMS_DEBUG_MODE", appEnv != "production"),
		AllowSMSDebugInProd:    boolEnv("ALLOW_SMS_DEBUG_IN_PRODUCTION", false),
		// Empty keeps the SDK's default gateway (api.ucloud.cn). Set it only
		// when a deployment publishes its own host: a brand domain can resolve
		// to the same IP yet route to a tenant partition that does not contain
		// this account, which the gateway reports as RetCode 172.
		USMSEndpoint: strings.TrimSpace(os.Getenv("USMS_ENDPOINT")),
		// Trimmed: a Secret created with --from-file keeps the trailing
		// newline, and one stray byte changes the signature (RetCode 171).
		USMSPublicKey:      strings.TrimSpace(os.Getenv("USMS_PUBLIC_KEY")),
		USMSPrivateKey:     strings.TrimSpace(os.Getenv("USMS_PRIVATE_KEY")),
		USMSProjectID:      strings.TrimSpace(os.Getenv("USMS_PROJECT_ID")),
		USMSTemplateID:     strings.TrimSpace(os.Getenv("USMS_TEMPLATE_ID")),
		USMSTemplateParams: listEnv("USMS_TEMPLATE_PARAMS", "{code}"),
		USMSSignature:      strings.TrimSpace(os.Getenv("USMS_SIGNATURE")),
		USMSTimeout:        secondsEnv("USMS_TIMEOUT_SECONDS", 8),

		GitHubClientID:     os.Getenv("GITHUB_CLIENT_ID"),
		GitHubClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),

		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),

		OIDCIssuerURL:    strings.TrimRight(os.Getenv("OIDC_ISSUER_URL"), "/"),
		OIDCClientID:     os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCDisplayName:  getenv("OIDC_DISPLAY_NAME", "SSO"),
		OIDCScopes:       getenv("OIDC_SCOPES", "openid email profile"),

		OAuthRedirectBase: strings.TrimRight(os.Getenv("OAUTH_REDIRECT_BASE"), "/"),

		LoginRatePerMinute:  intEnv("LOGIN_RATE_LIMIT_PER_MINUTE", 10),
		RegisterRatePerHour: intEnv("REGISTER_RATE_LIMIT_PER_HOUR", 5),

		ModelLibraryEnabled:           boolEnv("MODEL_LIBRARY_ENABLED", true),
		ModelLibraryAPIURL:            strings.TrimRight(strings.TrimSpace(os.Getenv("MODEL_LIBRARY_API_URL")), "/"),
		ModelLibraryCacheTTL:          secondsEnv("MODEL_LIBRARY_CACHE_TTL_SECONDS", 30),
		ModelLibraryOverviewNamespace: overviewNamespace(os.Getenv("MODEL_LIBRARY_OVERVIEW_NAMESPACE")),
		ModelLibraryTimeout:           secondsEnv("MODEL_LIBRARY_REQUEST_TIMEOUT_SECONDS", 5),

		DatasetLibraryEnabled:  boolEnv("DATASET_LIBRARY_ENABLED", true),
		DatasetLibraryAPIURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("DATASET_LIBRARY_API_URL")), "/"),
		DatasetLibraryCacheTTL: secondsEnv("DATASET_LIBRARY_CACHE_TTL_SECONDS", 30),
		DatasetLibraryTimeout:  secondsEnv("DATASET_LIBRARY_REQUEST_TIMEOUT_SECONDS", 5),

		S3Enabled:            boolEnv("S3_ENABLED", false),
		S3Endpoint:           s3Endpoint,
		S3PublicEndpoint:     strings.TrimRight(strings.TrimSpace(os.Getenv("S3_PUBLIC_ENDPOINT")), "/"),
		S3Region:             firstNonEmpty(os.Getenv("S3_REGION"), os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1"),
		S3PathStyle:          boolEnv("S3_PATH_STYLE", s3PathStyleDefault),
		S3CredentialsFile:    firstNonEmpty(os.Getenv("S3_CREDENTIALS_FILE"), os.Getenv("AWS_SHARED_CREDENTIALS_FILE")),
		S3CredentialsProfile: firstNonEmpty(os.Getenv("S3_CREDENTIALS_PROFILE"), os.Getenv("AWS_PROFILE"), "default"),
		S3AccessKeyID:        firstNonEmpty(os.Getenv("S3_ACCESS_KEY_ID"), os.Getenv("AWS_ACCESS_KEY_ID")),
		S3SecretAccessKey:    firstNonEmpty(os.Getenv("S3_SECRET_ACCESS_KEY"), os.Getenv("AWS_SECRET_ACCESS_KEY")),
		S3SessionToken:       firstNonEmpty(os.Getenv("S3_SESSION_TOKEN"), os.Getenv("AWS_SESSION_TOKEN")),
		S3PresignTTL:         secondsEnv("S3_PRESIGN_TTL_SECONDS", 600),
		S3ListCacheTTL:       secondsEnv("S3_LIST_CACHE_TTL_SECONDS", 20),
		S3HeadCacheTTL:       secondsEnv("S3_HEAD_CACHE_TTL_SECONDS", 30),
		S3Timeout:            secondsEnv("S3_REQUEST_TIMEOUT_SECONDS", 5),
		S3StreamTimeout:      secondsEnv("S3_STREAM_TIMEOUT_SECONDS", 300),
		S3DownloadMode:       downloadModeEnv(os.Getenv("S3_DOWNLOAD_MODE")),

		S3PreviewEnabled:     boolEnv("S3_PREVIEW_ENABLED", true),
		S3PreviewTextWindow:  bytesEnv("S3_PREVIEW_TEXT_WINDOW_BYTES", 256<<10),
		S3PreviewImageMax:    bytesEnv("S3_PREVIEW_IMAGE_MAX_BYTES", 10<<20),
		S3PreviewPDFMax:      bytesEnv("S3_PREVIEW_PDF_MAX_BYTES", 32<<20),
		S3PreviewConcurrency: intEnv("S3_PREVIEW_CONCURRENCY", 16),

		S3DownloadMax:            bytesEnv("S3_DOWNLOAD_MAX_BYTES", 50<<30),
		S3DownloadDailyQuota:     bytesEnv("S3_DOWNLOAD_DAILY_QUOTA_BYTES", 100<<30),
		S3DownloadLargeThreshold: bytesEnv("S3_DOWNLOAD_LARGE_THRESHOLD_BYTES", 2<<30),
		S3DownloadLargeTTL:       secondsEnv("S3_DOWNLOAD_LARGE_TTL_SECONDS", 3600),

		S3Bucket:               getenv("S3_BUCKET", "medrouter"),
		UploadMultipartSize:    sizeEnv("MC_UPLOAD_MULTIPART_SIZE", defaultUploadMultipartSize),
		UploadMultipartThreads: intEnv("MC_UPLOAD_MULTIPART_THREADS", maxUploadMultipartThreads),
		UploadMaxBytes:         sizeEnv("MC_UPLOAD_MAX_BYTES", 0),

		StudioEnabled:            boolEnv("STUDIO_ENABLED", false),
		StudioDryRun:             boolEnv("STUDIO_DRY_RUN", true),
		StudioNamespace:          getenv("STUDIO_NAMESPACE", "medrouter-workspace"),
		StudioNotebookImage:      getenv("STUDIO_NOTEBOOK_IMAGE", "harbor.isuanova.com/suanova/jupyter-minimal:latest"),
		StudioNotebookEgress:     boolEnv("STUDIO_NOTEBOOK_EGRESS", true),
		StudioDatasetPVC:         strings.TrimSpace(os.Getenv("STUDIO_DATASET_PVC")),
		StudioDatasetPVCPattern:  getenv("STUDIO_DATASET_PVC_PATTERN", "%s-data"),
		StudioMaxWorkspaces:      intEnv("STUDIO_MAX_WORKSPACES", 3),
		StudioReconcileInterval:  secondsEnv("STUDIO_RECONCILE_INTERVAL_SECONDS", 3),
		StudioTimeout:            secondsEnv("STUDIO_REQUEST_TIMEOUT_SECONDS", 10),
		StudioFinetuneImage:      getenv("STUDIO_FINETUNE_IMAGE", defaultFinetuneImage),
		StudioFinetuneDeadline:   secondsEnv("STUDIO_FINETUNE_DEADLINE_SECONDS", 43200),
		StudioFinetuneMaxSamples: intEnv("STUDIO_FINETUNE_MAX_SAMPLES", 20000),
		StudioGatewayRouter:      getenv("STUDIO_AI_GATEWAY_ROUTER", "cubestack-ai-gateway-private"),
		StudioGPUType:            strings.TrimSpace(os.Getenv("STUDIO_GPU_TYPE")),
		StudioInvokeMaxBytes:     bytesEnv("STUDIO_INVOKE_MAX_BYTES", 64<<20),

		AuditLogEnabled: boolEnv("AUDIT_LOG_ENABLED", true),

		AssistantEnabled:         boolEnv("ASSISTANT_ENABLED", assistantBaseURL != "" && assistantModel != ""),
		AssistantBaseURL:         assistantBaseURL,
		AssistantAPIKey:          strings.TrimSpace(os.Getenv("ASSISTANT_API_KEY")),
		AssistantModel:           assistantModel,
		AssistantTimeout:         secondsEnv("ASSISTANT_TIMEOUT_SECONDS", 20),
		AssistantMaxTokens:       intEnv("ASSISTANT_MAX_TOKENS", 700),
		AssistantHourlyLimit:     intEnv("ASSISTANT_HOURLY_LIMIT", 20),
		AssistantDailyLimit:      intEnv("ASSISTANT_DAILY_LIMIT", 100),
		AssistantGuestDailyLimit: intEnv("ASSISTANT_GUEST_DAILY_LIMIT", 5),
		AssistantDailyModelCalls: intEnv("ASSISTANT_DAILY_MODEL_CALLS", 2000),

		LicenseInquiryNotifyEmail: strings.TrimSpace(os.Getenv("LICENSE_INQUIRY_NOTIFY_EMAIL")),

		DshEnabled:        boolEnv("DSH_ENABLED", false),
		DshBaseURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("DSH_BASE_URL")), "/"),
		DshHeadlessHost:   strings.TrimRight(strings.TrimSpace(os.Getenv("DSH_HEADLESS_HOST")), "/"),
		DshAPIKey:         os.Getenv("DSH_API_KEY"),
		DshRequestTimeout: secondsEnv("DSH_REQUEST_TIMEOUT_SECONDS", 15),
		DshDefaultPreset:  getenv("DSH_DEFAULT_PRESET", "chat"),
		DshMaxPromptChars: intEnv("DSH_MAX_PROMPT_CHARS", 100000),
		DshProviderPrefix: getenv("DSH_PROVIDER_PREFIX", "mr-"),

		DshExternalModelsFile:     strings.TrimSpace(os.Getenv("DSH_EXTERNAL_MODELS_FILE")),
		DshExternalProviderPrefix: getenv("DSH_EXTERNAL_PROVIDER_PREFIX", "mr-ext-"),

		DshDeploymentName:      strings.TrimSpace(os.Getenv("DSH_DEPLOYMENT_NAME")),
		DshDeploymentNamespace: strings.TrimSpace(os.Getenv("DSH_DEPLOYMENT_NAMESPACE")),

		DshUploadRoot:            strings.TrimSpace(os.Getenv("DSH_UPLOAD_ROOT")),
		DshUploadMount:           strings.TrimRight(strings.TrimSpace(os.Getenv("DSH_UPLOAD_MOUNT")), "/"),
		DshUploadMaxBytes:        bytesEnv("DSH_UPLOAD_MAX_BYTES", 25<<20),
		DshUploadMaxFiles:        intEnv("DSH_UPLOAD_MAX_FILES", 10),
		DshUploadRetention:       daysOrDisabledEnv("DSH_UPLOAD_RETENTION_DAYS", 7),
		DshUploadMaxFilesPerUser: zeroOKIntEnv("DSH_UPLOAD_MAX_FILES_PER_USER", 200),

		ScienceEnabled:               boolEnv("SCIENCE_ENABLED", false),
		ScienceBaseURL:               strings.TrimRight(strings.TrimSpace(os.Getenv("SCIENCE_BASE_URL")), "/"),
		ScienceHeadlessHost:          strings.TrimRight(strings.TrimSpace(os.Getenv("SCIENCE_HEADLESS_HOST")), "/"),
		ScienceDefaultPreset:         getenv("SCIENCE_DEFAULT_PRESET", "science"),
		ScienceMaxPromptChars:        intEnv("SCIENCE_MAX_PROMPT_CHARS", 0),
		ScienceDeploymentName:        strings.TrimSpace(os.Getenv("SCIENCE_DEPLOYMENT_NAME")),
		ScienceDeploymentNamespace:   strings.TrimSpace(os.Getenv("SCIENCE_DEPLOYMENT_NAMESPACE")),
		ScienceUploadRoot:            strings.TrimSpace(os.Getenv("SCIENCE_UPLOAD_ROOT")),
		ScienceUploadMount:           strings.TrimRight(strings.TrimSpace(os.Getenv("SCIENCE_UPLOAD_MOUNT")), "/"),
		ScienceUploadMaxBytes:        bytesEnv("SCIENCE_UPLOAD_MAX_BYTES", 100<<20),
		ScienceUploadMaxFiles:        intEnv("SCIENCE_UPLOAD_MAX_FILES", 10),
		ScienceUploadRetention:       daysOrDisabledEnv("SCIENCE_UPLOAD_RETENTION_DAYS", 30),
		ScienceUploadMaxFilesPerUser: zeroOKIntEnv("SCIENCE_UPLOAD_MAX_FILES_PER_USER", 1000),
	}

	if cfg.SessionSecret == "" {
		if appEnv == "production" {
			return nil, fmt.Errorf("SESSION_SECRET is required in production")
		}
		cfg.SessionSecret = DefaultDevSessionSecret
	}
	if appEnv == "production" && len(cfg.SessionSecret) < 32 {
		return nil, fmt.Errorf("SESSION_SECRET must be at least 32 characters in production")
	}
	if appEnv == "production" && cfg.EmailDebugMode && !cfg.AllowEmailDebugInProd {
		return nil, fmt.Errorf("EMAIL_DEBUG_MODE must be false in production (set ALLOW_EMAIL_DEBUG_IN_PRODUCTION=true to override)")
	}
	if appEnv == "production" && cfg.EmailVerificationEnabled && !cfg.EmailDebugMode && cfg.SMTPHost == "" {
		return nil, fmt.Errorf("SMTP_HOST is required when EMAIL_VERIFICATION_ENABLED=true in production")
	}
	// Same guard as email: a debug flag that swallows codes must not be able
	// to reach production unnoticed, and a real send needs credentials.
	if appEnv == "production" && cfg.SMSDebugMode && !cfg.AllowSMSDebugInProd {
		return nil, fmt.Errorf("SMS_DEBUG_MODE must be false in production (set ALLOW_SMS_DEBUG_IN_PRODUCTION=true to override)")
	}
	if appEnv == "production" && cfg.SMSVerificationEnabled && !cfg.SMSDebugMode {
		if cfg.USMSPublicKey == "" || cfg.USMSPrivateKey == "" || cfg.USMSTemplateID == "" {
			return nil, fmt.Errorf("USMS_PUBLIC_KEY, USMS_PRIVATE_KEY and USMS_TEMPLATE_ID are required when SMS_VERIFICATION_ENABLED=true in production")
		}
	}
	if cfg.OAuthRedirectBase == "" {
		cfg.OAuthRedirectBase = cfg.PublicOrigin + cfg.BasePath
	}
	// A text preview window above 1 MiB stops being a preview: it is then a
	// partial download, and the response would carry that much JSON.
	if cfg.S3PreviewTextWindow > 1<<20 {
		cfg.S3PreviewTextWindow = 1 << 20
	}
	if cfg.UploadMultipartSize < minUploadMultipartSize {
		cfg.UploadMultipartSize = minUploadMultipartSize
	}
	if cfg.UploadMultipartSize > defaultUploadMultipartSize {
		cfg.UploadMultipartSize = defaultUploadMultipartSize
	}
	if cfg.UploadMultipartThreads < 1 {
		cfg.UploadMultipartThreads = 1
	}
	if cfg.UploadMultipartThreads > maxUploadMultipartThreads {
		cfg.UploadMultipartThreads = maxUploadMultipartThreads
	}
	if cfg.S3Bucket == "" {
		cfg.S3Bucket = "medrouter"
	}

	if cfg.DshEnabled && cfg.DshBaseURL == "" {
		return nil, fmt.Errorf("DSH_BASE_URL is required when DSH_ENABLED=true")
	}
	// Uploads need both paths: the gateway writes to Root, the agent reads the
	// same files at Mount. One without the other would produce a prompt
	// pointing at a path the agent cannot open, so reject it instead.
	if (cfg.DshUploadRoot == "") != (cfg.DshUploadMount == "") {
		return nil, fmt.Errorf("DSH_UPLOAD_ROOT and DSH_UPLOAD_MOUNT must be set together")
	}
	if cfg.DshUploadRoot != "" {
		if !filepath.IsAbs(cfg.DshUploadRoot) {
			return nil, fmt.Errorf("DSH_UPLOAD_ROOT must be an absolute path")
		}
		if !filepath.IsAbs(cfg.DshUploadMount) {
			return nil, fmt.Errorf("DSH_UPLOAD_MOUNT must be an absolute path")
		}
	}
	if cfg.DshEnabled && cfg.DshDefaultPreset == "" {
		cfg.DshDefaultPreset = "chat"
	}
	// The external model catalog is mounted from a Secret at a fixed path; a
	// relative one would resolve against the working directory instead.
	if cfg.DshExternalModelsFile != "" && !filepath.IsAbs(cfg.DshExternalModelsFile) {
		return nil, fmt.Errorf("DSH_EXTERNAL_MODELS_FILE must be an absolute path")
	}
	if cfg.DshExternalProviderPrefix == "" {
		cfg.DshExternalProviderPrefix = "mr-ext-"
	}
	// The catalog sync needs both identifiers; half a configuration would
	// silently stop refreshing the runtime's model list.
	if (cfg.DshDeploymentName == "") != (cfg.DshDeploymentNamespace == "") {
		return nil, fmt.Errorf("DSH_DEPLOYMENT_NAME and DSH_DEPLOYMENT_NAMESPACE must be set together")
	}

	if cfg.ScienceEnabled && cfg.ScienceBaseURL == "" {
		return nil, fmt.Errorf("SCIENCE_BASE_URL is required when SCIENCE_ENABLED=true")
	}
	if (cfg.ScienceUploadRoot == "") != (cfg.ScienceUploadMount == "") {
		return nil, fmt.Errorf("SCIENCE_UPLOAD_ROOT and SCIENCE_UPLOAD_MOUNT must be set together")
	}
	if cfg.ScienceUploadRoot != "" {
		if !filepath.IsAbs(cfg.ScienceUploadRoot) {
			return nil, fmt.Errorf("SCIENCE_UPLOAD_ROOT must be an absolute path")
		}
		if !filepath.IsAbs(cfg.ScienceUploadMount) {
			return nil, fmt.Errorf("SCIENCE_UPLOAD_MOUNT must be an absolute path")
		}
		if cfg.DshUploadRoot != "" && filepath.Clean(cfg.ScienceUploadRoot) == filepath.Clean(cfg.DshUploadRoot) {
			return nil, fmt.Errorf("SCIENCE_UPLOAD_ROOT must differ from DSH_UPLOAD_ROOT")
		}
	}
	if cfg.ScienceEnabled && cfg.ScienceDefaultPreset == "" {
		cfg.ScienceDefaultPreset = "science"
	}
	if cfg.ScienceMaxPromptChars <= 0 {
		cfg.ScienceMaxPromptChars = cfg.DshMaxPromptChars
	}
	if (cfg.ScienceDeploymentName == "") != (cfg.ScienceDeploymentNamespace == "") {
		return nil, fmt.Errorf("SCIENCE_DEPLOYMENT_NAME and SCIENCE_DEPLOYMENT_NAMESPACE must be set together")
	}

	return cfg, nil
}

// DshUploadsEnabled reports whether the shared upload volume is configured.
func (c *Config) DshUploadsEnabled() bool {
	return c.DshEnabled && c.DshUploadRoot != "" && c.DshUploadMount != ""
}

// ScienceUploadsEnabled reports whether the science upload volume is configured.
func (c *Config) ScienceUploadsEnabled() bool {
	return c.ScienceEnabled && c.ScienceUploadRoot != "" && c.ScienceUploadMount != ""
}

func (c *Config) IsProduction() bool { return c.AppEnv == "production" }

// CallbackURL returns the OAuth callback registered with the provider.
//
// OAuthRedirectBase is the origin plus site prefix (it defaults to
// PublicOrigin + BasePath). The API path is expressed relative to that base,
// so with the default API_PREFIX=/medrouter and BasePath="" the callback is
// <origin>/medrouter/api/oauth/...; when the site itself is at /medrouter the
// relative API path is /api and the result stays <origin>/medrouter/api/....
func (c *Config) CallbackURL(provider string) string {
	return fmt.Sprintf("%s%s/oauth/%s/callback", c.OAuthRedirectBase, c.apiPath(), provider)
}

// APIPath is the absolute path the API routes are mounted at.
func (c *Config) APIPath() string {
	return c.APIPrefix + "/api"
}

// apiPath is the API path relative to OAuthRedirectBase, which already carries
// BASE_PATH.
func (c *Config) apiPath() string {
	return strings.TrimPrefix(c.APIPath(), c.BasePath)
}

// FrontendPath prefixes an absolute frontend path with BASE_PATH.
func (c *Config) FrontendPath(path string) string {
	if path == "" {
		return c.BasePath + "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return c.BasePath + path
}

func normalizeBasePath(raw string) string {
	raw = strings.Trim(strings.TrimSpace(raw), "/")
	if raw == "" {
		return ""
	}
	return "/" + raw
}

// normalizeAPIPrefix resolves API_PREFIX, defaulting to "/medrouter" so the
// API lives at /medrouter/api. The result is a prefix with no trailing slash
// ("/medrouter"), or "" for the root, where the API is at /api.
func normalizeAPIPrefix(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/medrouter", nil
	}
	clean := strings.Trim(raw, "/")
	if clean == "" {
		// "/" means the API sits directly under /api.
		return "", nil
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("API_PREFIX must not contain empty, . or .. path segments, got %q", raw)
		}
	}
	return "/" + clean, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// firstNonEmpty returns the first non-blank value. It is used for settings
// that accept both the MedRouter name and the conventional AWS name.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func boolEnv(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return v
}

// listEnv reads a comma-separated list. An unset or blank value is replaced by
// the fallback, which is parsed the same way.
func listEnv(key, fallback string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		raw = fallback
	}
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if v := strings.TrimSpace(part); v != "" {
			values = append(values, v)
		}
	}
	return values
}

func intEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func secondsEnv(key string, fallback int) time.Duration {
	return time.Duration(intEnv(key, fallback)) * time.Second
}

// bytesEnv reads a byte count. Zero is a meaningful value (unlimited), so it
// is accepted instead of being replaced by the fallback the way intEnv does.
func bytesEnv(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

// sizeEnv reads a byte size that may carry a unit ("8MiB", "512KiB", "1GiB").
// A bare number is bytes, matching bytesEnv.
func sizeEnv(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := parseSize(raw)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func parseSize(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("empty size")
	}
	upper := strings.ToUpper(raw)
	multiplier := int64(1)
	units := []struct {
		suffix string
		mult   int64
	}{
		{"TIB", 1 << 40}, {"GIB", 1 << 30}, {"MIB", 1 << 20}, {"KIB", 1 << 10},
		{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10},
		{"T", 1 << 40}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10},
		{"B", 1},
	}
	for _, unit := range units {
		if strings.HasSuffix(upper, unit.suffix) {
			multiplier = unit.mult
			upper = strings.TrimSpace(strings.TrimSuffix(upper, unit.suffix))
			break
		}
	}
	number, err := strconv.ParseFloat(upper, 64)
	if err != nil || number < 0 {
		return 0, fmt.Errorf("invalid size %q", raw)
	}
	return int64(number * float64(multiplier)), nil
}

// downloadModeEnv normalizes S3_DOWNLOAD_MODE. Anything that is not "proxy"
// falls back to presigned direct downloads.
func downloadModeEnv(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "proxy") {
		return "proxy"
	}
	return "presign"
}

func daysEnv(key string, fallback int) time.Duration {
	return time.Duration(intEnv(key, fallback)) * 24 * time.Hour
}

// daysOrDisabledEnv reads a day count where an explicit 0 disables the rule
// instead of falling back to the default.
func daysOrDisabledEnv(key string, fallback int) time.Duration {
	days := zeroOKIntEnv(key, fallback)
	if days == 0 {
		return 0
	}
	return time.Duration(days) * 24 * time.Hour
}

// zeroOKIntEnv is intEnv with zero accepted as a meaningful "disabled" value.
func zeroOKIntEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

// overviewNamespace returns the namespace holding model overview ConfigMaps.
// It defaults to cubestack-system; an empty value falls back to the default.
func overviewNamespace(raw string) string {
	v := strings.TrimSpace(strings.TrimRight(raw, "/"))
	if v == "" {
		return "cubestack-system"
	}
	return v
}
