package config

import (
	"os"
	"strings"
	"testing"
)

var envKeys = []string{
	"APP_ENV", "PORT", "BASE_PATH", "PUBLIC_ORIGIN", "SYSTEM_NAME", "TRUSTED_PROXIES",
	"SESSION_SECRET", "SESSION_COOKIE_NAME", "SESSION_COOKIE_SECURE",
	"SESSION_TTL_DAYS", "SESSION_TOUCH_INTERVAL_SECONDS",
	"REGISTER_ENABLED", "INITIAL_ADMIN_USERNAME", "INITIAL_ADMIN_PASSWORD", "INITIAL_ADMIN_EMAIL",
	"SQL_DSN", "SQLITE_PATH", "DB_MAX_OPEN_CONNS",
	"EMAIL_VERIFICATION_ENABLED", "EMAIL_DEBUG_MODE", "ALLOW_EMAIL_DEBUG_IN_PRODUCTION",
	"SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM", "SMTP_TLS_MODE",
	"SMTP_TIMEOUT_SECONDS",
	"VERIFICATION_CODE_TTL_SECONDS", "VERIFICATION_MAX_ATTEMPTS",
	"VERIFICATION_RESEND_COOLDOWN_SECONDS", "VERIFICATION_IP_HOURLY_LIMIT",
	"SMS_VERIFICATION_ENABLED", "SMS_DEBUG_MODE", "ALLOW_SMS_DEBUG_IN_PRODUCTION",
	"USMS_ENDPOINT", "USMS_PUBLIC_KEY", "USMS_PRIVATE_KEY", "USMS_PROJECT_ID",
	"USMS_TEMPLATE_ID", "USMS_SIGNATURE", "USMS_TIMEOUT_SECONDS",
	"GITHUB_CLIENT_ID", "GITHUB_CLIENT_SECRET",
	"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET",
	"OIDC_ISSUER_URL", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_DISPLAY_NAME", "OIDC_SCOPES",
	"OAUTH_REDIRECT_BASE",
	"LOGIN_RATE_LIMIT_PER_MINUTE", "REGISTER_RATE_LIMIT_PER_HOUR",
	"MODEL_LIBRARY_ENABLED", "MODEL_LIBRARY_API_URL",
	"MODEL_LIBRARY_CACHE_TTL_SECONDS", "MODEL_LIBRARY_REQUEST_TIMEOUT_SECONDS",
	"MODEL_LIBRARY_OVERVIEW_NAMESPACE",
	"DATASET_LIBRARY_ENABLED", "DATASET_LIBRARY_API_URL",
	"DATASET_LIBRARY_CACHE_TTL_SECONDS", "DATASET_LIBRARY_REQUEST_TIMEOUT_SECONDS",
	"S3_ENABLED", "S3_ENDPOINT", "S3_REGION", "S3_PATH_STYLE",
	"S3_CREDENTIALS_FILE", "S3_CREDENTIALS_PROFILE",
	"S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "S3_SESSION_TOKEN",
	"S3_PRESIGN_TTL_SECONDS", "S3_LIST_CACHE_TTL_SECONDS", "S3_REQUEST_TIMEOUT_SECONDS",
	"S3_PUBLIC_ENDPOINT", "S3_HEAD_CACHE_TTL_SECONDS", "S3_STREAM_TIMEOUT_SECONDS",
	"S3_DOWNLOAD_MODE", "S3_PREVIEW_ENABLED",
	"S3_PREVIEW_TEXT_WINDOW_BYTES", "S3_PREVIEW_IMAGE_MAX_BYTES", "S3_PREVIEW_PDF_MAX_BYTES",
	"S3_PREVIEW_CONCURRENCY", "S3_DOWNLOAD_MAX_BYTES", "S3_DOWNLOAD_DAILY_QUOTA_BYTES",
	"S3_DOWNLOAD_LARGE_THRESHOLD_BYTES", "S3_DOWNLOAD_LARGE_TTL_SECONDS",
	"AWS_REGION", "AWS_DEFAULT_REGION", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
	"AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_SHARED_CREDENTIALS_FILE",
	"DSH_ENABLED", "DSH_BASE_URL", "DSH_HEADLESS_HOST", "DSH_API_KEY",
	"DSH_REQUEST_TIMEOUT_SECONDS", "DSH_DEFAULT_PRESET", "DSH_MAX_PROMPT_CHARS",
	"DSH_UPLOAD_ROOT", "DSH_UPLOAD_MOUNT", "DSH_UPLOAD_MAX_BYTES", "DSH_UPLOAD_MAX_FILES",
	"DSH_UPLOAD_RETENTION_DAYS", "DSH_UPLOAD_MAX_FILES_PER_USER",
	"DSH_PROVIDER_PREFIX", "DSH_DEPLOYMENT_NAME", "DSH_DEPLOYMENT_NAMESPACE",
	"DSH_EXTERNAL_MODELS_FILE", "DSH_EXTERNAL_PROVIDER_PREFIX",
	"ASSISTANT_ENABLED", "ASSISTANT_BASE_URL", "ASSISTANT_API_KEY", "ASSISTANT_MODEL",
	"ASSISTANT_TIMEOUT_SECONDS", "ASSISTANT_MAX_TOKENS", "ASSISTANT_HOURLY_LIMIT",
	"ASSISTANT_DAILY_LIMIT", "ASSISTANT_GUEST_DAILY_LIMIT", "ASSISTANT_DAILY_MODEL_CALLS",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range envKeys {
		t.Setenv(key, "")
	}
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AppEnv != "development" || cfg.SessionSecret != DefaultDevSessionSecret {
		t.Fatalf("unexpected development config: %+v", cfg)
	}
	// Phone/SMS is the default verification channel; email is opt-in.
	if !cfg.SMSVerificationEnabled || !cfg.SMSDebugMode {
		t.Fatalf("development defaults should enable SMS verification in debug mode")
	}
	if cfg.EmailVerificationEnabled || !cfg.EmailDebugMode {
		t.Fatalf("development defaults should leave email verification off")
	}
	if cfg.PublicOrigin != "http://localhost:5173" {
		t.Fatalf("public origin = %q", cfg.PublicOrigin)
	}
	if cfg.OAuthRedirectBase != cfg.PublicOrigin {
		t.Fatalf("redirect base = %q", cfg.OAuthRedirectBase)
	}
	if cfg.APIPrefix != "/medrouter" {
		t.Fatalf("api prefix = %q", cfg.APIPrefix)
	}
	if cfg.APIPath() != "/medrouter/api" {
		t.Fatalf("api path = %q", cfg.APIPath())
	}
	if got := cfg.CallbackURL("github"); got != "http://localhost:5173/medrouter/api/oauth/github/callback" {
		t.Fatalf("callback = %q", got)
	}
	if got := cfg.FrontendPath("/dashboard"); got != "/dashboard" {
		t.Fatalf("frontend path = %q", got)
	}
}

func TestDatasetLibraryConfig(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.DatasetLibraryEnabled || cfg.DatasetLibraryAPIURL != "" {
		t.Fatalf("dataset defaults = %+v", cfg)
	}
	if cfg.DatasetLibraryCacheTTL.Seconds() != 30 || cfg.DatasetLibraryTimeout.Seconds() != 5 {
		t.Fatalf("dataset durations = %s/%s", cfg.DatasetLibraryCacheTTL, cfg.DatasetLibraryTimeout)
	}

	t.Setenv("DATASET_LIBRARY_ENABLED", "false")
	t.Setenv("DATASET_LIBRARY_API_URL", "http://127.0.0.1:8001/")
	t.Setenv("DATASET_LIBRARY_CACHE_TTL_SECONDS", "45")
	t.Setenv("DATASET_LIBRARY_REQUEST_TIMEOUT_SECONDS", "8")

	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatasetLibraryEnabled {
		t.Fatal("DATASET_LIBRARY_ENABLED=false was ignored")
	}
	if cfg.DatasetLibraryAPIURL != "http://127.0.0.1:8001" {
		t.Fatalf("dataset API URL = %q", cfg.DatasetLibraryAPIURL)
	}
	if cfg.DatasetLibraryCacheTTL.Seconds() != 45 || cfg.DatasetLibraryTimeout.Seconds() != 8 {
		t.Fatalf("dataset durations = %s/%s", cfg.DatasetLibraryCacheTTL, cfg.DatasetLibraryTimeout)
	}
}

func TestDSHConfig(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DshEnabled || cfg.DshUploadsEnabled() {
		t.Fatalf("dsh defaults = %+v", cfg)
	}
	if cfg.DshDefaultPreset != "chat" || cfg.DshUploadMaxBytes != 25<<20 || cfg.DshUploadMaxFiles != 10 {
		t.Fatalf("dsh defaults = %+v", cfg)
	}
	if cfg.DshProviderPrefix != "mr-" {
		t.Fatalf("provider prefix = %q", cfg.DshProviderPrefix)
	}
	if cfg.DshExternalModelsFile != "" || cfg.DshExternalProviderPrefix != "mr-ext-" {
		t.Fatalf("external model defaults = %q / %q", cfg.DshExternalModelsFile, cfg.DshExternalProviderPrefix)
	}
	if cfg.DshDeploymentName != "" || cfg.DshDeploymentNamespace != "" {
		t.Fatalf("catalog sync should be off by default: %+v", cfg)
	}

	// The chart passes both identifiers, and the prefix both pods must agree on.
	t.Setenv("DSH_PROVIDER_PREFIX", "svc-")
	t.Setenv("DSH_DEPLOYMENT_NAME", "medrouter-dsh")
	t.Setenv("DSH_DEPLOYMENT_NAMESPACE", "medrouter")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DshProviderPrefix != "svc-" || cfg.DshDeploymentName != "medrouter-dsh" || cfg.DshDeploymentNamespace != "medrouter" {
		t.Fatalf("dsh runtime config = %+v", cfg)
	}

	// Half a catalog-sync configuration would silently stop rolling the runtime.
	t.Setenv("DSH_DEPLOYMENT_NAMESPACE", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected DSH_DEPLOYMENT_NAME/NAMESPACE to be required together")
	}
	t.Setenv("DSH_DEPLOYMENT_NAME", "")
	t.Setenv("DSH_DEPLOYMENT_NAMESPACE", "")

	// Enabled without an address is a misconfiguration, not a disabled page.
	t.Setenv("DSH_ENABLED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected DSH_BASE_URL to be required")
	}

	t.Setenv("DSH_BASE_URL", "http://dsh.example:3080/")
	t.Setenv("DSH_HEADLESS_HOST", "dsh-headless.example.svc:3080")
	t.Setenv("DSH_DEFAULT_PRESET", "")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DshBaseURL != "http://dsh.example:3080" || cfg.DshHeadlessHost != "dsh-headless.example.svc:3080" {
		t.Fatalf("dsh endpoints = %q / %q", cfg.DshBaseURL, cfg.DshHeadlessHost)
	}
	if cfg.DshDefaultPreset != "chat" {
		t.Fatalf("empty preset should fall back to chat, got %q", cfg.DshDefaultPreset)
	}

	// Half an upload configuration would point the agent at a path it cannot
	// read, so it is rejected rather than silently disabling uploads.
	t.Setenv("DSH_UPLOAD_ROOT", "/data/dsh")
	if _, err := Load(); err == nil {
		t.Fatal("expected DSH_UPLOAD_MOUNT to be required with DSH_UPLOAD_ROOT")
	}
	t.Setenv("DSH_UPLOAD_ROOT", "")
	t.Setenv("DSH_UPLOAD_MOUNT", "/data/uploads")
	if _, err := Load(); err == nil {
		t.Fatal("expected DSH_UPLOAD_ROOT to be required with DSH_UPLOAD_MOUNT")
	}

	t.Setenv("DSH_UPLOAD_ROOT", "relative/dsh")
	if _, err := Load(); err == nil {
		t.Fatal("expected a relative DSH_UPLOAD_ROOT to be rejected")
	}

	t.Setenv("DSH_UPLOAD_ROOT", "/data/dsh")
	t.Setenv("DSH_UPLOAD_MOUNT", "/data/uploads")
	t.Setenv("DSH_UPLOAD_RETENTION_DAYS", "0")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.DshUploadsEnabled() {
		t.Fatal("uploads should be enabled with both paths set")
	}
	if cfg.DshUploadRetention != 0 {
		t.Fatalf("retention = %s, want disabled", cfg.DshUploadRetention)
	}

	// The external catalog is mounted from a Secret; a relative path would
	// resolve against the process working directory.
	t.Setenv("DSH_EXTERNAL_MODELS_FILE", "models.json")
	if _, err := Load(); err == nil {
		t.Fatal("expected a relative DSH_EXTERNAL_MODELS_FILE to be rejected")
	}
	t.Setenv("DSH_EXTERNAL_MODELS_FILE", "/etc/medrouter/dsh-external-models/models.json")
	t.Setenv("DSH_EXTERNAL_PROVIDER_PREFIX", "ext-")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DshExternalModelsFile != "/etc/medrouter/dsh-external-models/models.json" || cfg.DshExternalProviderPrefix != "ext-" {
		t.Fatalf("external model config = %+v", cfg)
	}
}

func TestS3Config(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.S3Enabled || cfg.S3Region != "us-east-1" || cfg.S3PathStyle {
		t.Fatalf("S3 defaults = %+v", cfg)
	}
	if cfg.S3PresignTTL.Seconds() != 600 || cfg.S3ListCacheTTL.Seconds() != 20 || cfg.S3Timeout.Seconds() != 5 {
		t.Fatalf("S3 durations = %s/%s/%s", cfg.S3PresignTTL, cfg.S3ListCacheTTL, cfg.S3Timeout)
	}
	if !cfg.S3PreviewEnabled || cfg.S3PreviewTextWindow != 256<<10 {
		t.Fatalf("preview defaults = %+v", cfg)
	}
	if cfg.S3PreviewImageMax != 10<<20 || cfg.S3PreviewPDFMax != 32<<20 || cfg.S3PreviewConcurrency != 16 {
		t.Fatalf("preview limits = %+v", cfg)
	}
	if cfg.S3DownloadMax != 50<<30 || cfg.S3DownloadDailyQuota != 100<<30 {
		t.Fatalf("download limits = %+v", cfg)
	}
	if cfg.S3DownloadMode != "presign" || cfg.S3PublicEndpoint != "" {
		t.Fatalf("download channel = %q/%q", cfg.S3DownloadMode, cfg.S3PublicEndpoint)
	}

	t.Setenv("S3_ENABLED", "true")
	t.Setenv("S3_ENDPOINT", "http://10.66.2.1:30880/")
	t.Setenv("S3_REGION", "cn-east-1")
	t.Setenv("S3_PATH_STYLE", "false")
	t.Setenv("S3_ACCESS_KEY_ID", "key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "secret")
	t.Setenv("S3_SESSION_TOKEN", "token")
	t.Setenv("S3_PRESIGN_TTL_SECONDS", "900")
	t.Setenv("S3_LIST_CACHE_TTL_SECONDS", "15")
	t.Setenv("S3_REQUEST_TIMEOUT_SECONDS", "7")
	t.Setenv("S3_PUBLIC_ENDPOINT", "https://s3-cn-sh2.example.com/")
	t.Setenv("S3_DOWNLOAD_MODE", "proxy")
	t.Setenv("S3_PREVIEW_TEXT_WINDOW_BYTES", "4096")
	t.Setenv("S3_PREVIEW_IMAGE_MAX_BYTES", "0")
	t.Setenv("S3_DOWNLOAD_MAX_BYTES", "0")

	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.S3Enabled || cfg.S3Endpoint != "http://10.66.2.1:30880" || cfg.S3Region != "cn-east-1" || cfg.S3PathStyle {
		t.Fatalf("S3 config = %+v", cfg)
	}
	if cfg.S3PublicEndpoint != "https://s3-cn-sh2.example.com" || cfg.S3DownloadMode != "proxy" {
		t.Fatalf("download channel = %q/%q", cfg.S3DownloadMode, cfg.S3PublicEndpoint)
	}
	if cfg.S3PreviewTextWindow != 4096 || cfg.S3PreviewImageMax != 0 || cfg.S3DownloadMax != 0 {
		t.Fatalf("explicit limits = %+v", cfg)
	}
	if cfg.S3PresignTTL.Seconds() != 900 || cfg.S3ListCacheTTL.Seconds() != 15 || cfg.S3Timeout.Seconds() != 7 {
		t.Fatalf("S3 durations = %s/%s/%s", cfg.S3PresignTTL, cfg.S3ListCacheTTL, cfg.S3Timeout)
	}

	credentials, err := cfg.LoadS3Credentials()
	if err != nil {
		t.Fatalf("LoadS3Credentials: %v", err)
	}
	if credentials.AccessKeyID != "key" || credentials.SecretAccessKey != "secret" || credentials.SessionToken != "token" {
		t.Fatalf("credentials = %+v", credentials)
	}
}

func TestS3AWSNativeConfig(t *testing.T) {
	clearEnv(t)

	// With no S3_ENDPOINT the client uses the standard AWS endpoint, so the
	// conventional AWS environment variables are accepted as fallbacks.
	t.Setenv("S3_ENABLED", "true")
	t.Setenv("AWS_REGION", "ap-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "aws-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-secret")
	t.Setenv("AWS_SESSION_TOKEN", "aws-token")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.S3Endpoint != "" || cfg.S3Region != "ap-east-1" || cfg.S3PathStyle {
		t.Fatalf("AWS config = %+v", cfg)
	}
	credentials, err := cfg.LoadS3Credentials()
	if err != nil {
		t.Fatalf("LoadS3Credentials: %v", err)
	}
	if credentials.AccessKeyID != "aws-key" || credentials.SecretAccessKey != "aws-secret" || credentials.SessionToken != "aws-token" {
		t.Fatalf("credentials = %+v", credentials)
	}

	// S3_* takes precedence over AWS_*.
	t.Setenv("S3_REGION", "eu-west-1")
	t.Setenv("S3_ACCESS_KEY_ID", "s3-key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "s3-secret")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.S3Region != "eu-west-1" || cfg.S3AccessKeyID != "s3-key" {
		t.Fatalf("S3_* should win: %+v", cfg)
	}
}

func TestLoadS3CredentialsFile(t *testing.T) {
	clearEnv(t)

	dir := t.TempDir()
	filename := dir + "/credentials"
	content := `# AWS shared credentials
[default]
aws_access_key_id = default-key
aws_secret_access_key = default-secret

[platform]
aws_access_key_id = platform-key
aws_secret_access_key = platform-secret
aws_session_token = platform-token
`
	if err := os.WriteFile(filename, []byte(content), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	t.Setenv("S3_CREDENTIALS_FILE", filename)
	t.Setenv("S3_CREDENTIALS_PROFILE", "platform")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	credentials, err := cfg.LoadS3Credentials()
	if err != nil {
		t.Fatalf("LoadS3Credentials: %v", err)
	}
	if credentials.AccessKeyID != "platform-key" || credentials.SecretAccessKey != "platform-secret" || credentials.SessionToken != "platform-token" {
		t.Fatalf("credentials = %+v", credentials)
	}

	t.Setenv("S3_CREDENTIALS_PROFILE", "missing")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, err := cfg.LoadS3Credentials(); err == nil {
		t.Fatal("a missing profile should fail")
	}

	// Anonymous access when neither env nor a file is configured.
	clearEnv(t)
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if credentials, err := cfg.LoadS3Credentials(); err != nil || credentials.AccessKeyID != "" {
		t.Fatalf("anonymous credentials = %+v err=%v", credentials, err)
	}
}

func TestLoadBasePath(t *testing.T) {
	clearEnv(t)
	t.Setenv("BASE_PATH", "/medrouter/")
	t.Setenv("PUBLIC_ORIGIN", "https://example.com/")
	t.Setenv("OAUTH_REDIRECT_BASE", "https://auth.example.com/prefix/")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BasePath != "/medrouter" {
		t.Fatalf("base path = %q", cfg.BasePath)
	}
	if cfg.PublicOrigin != "https://example.com" {
		t.Fatalf("public origin = %q", cfg.PublicOrigin)
	}
	if got := cfg.FrontendPath("sign-in"); got != "/medrouter/sign-in" {
		t.Fatalf("frontend path = %q", got)
	}
	if got := cfg.FrontendPath(""); got != "/medrouter/" {
		t.Fatalf("frontend root = %q", got)
	}
	if got := cfg.CallbackURL("google"); got != "https://auth.example.com/prefix/api/oauth/google/callback" {
		t.Fatalf("callback = %q", got)
	}
}

func TestLoadAPIPrefix(t *testing.T) {
	clearEnv(t)
	t.Setenv("API_PREFIX", "/medrouter/")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.APIPrefix != "/medrouter" {
		t.Fatalf("api prefix = %q", cfg.APIPrefix)
	}
	if cfg.APIPath() != "/medrouter/api" {
		t.Fatalf("api path = %q", cfg.APIPath())
	}
	if got := cfg.CallbackURL("google"); got != "http://localhost:5173/medrouter/api/oauth/google/callback" {
		t.Fatalf("callback = %q", got)
	}

	// "/" puts the API directly under /api; the default is /medrouter even
	// when the site itself is served from another prefix.
	t.Setenv("API_PREFIX", "/")
	t.Setenv("BASE_PATH", "/site")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.APIPrefix != "" || cfg.APIPath() != "/api" {
		t.Fatalf("root api prefix = %q path = %q", cfg.APIPrefix, cfg.APIPath())
	}

	t.Setenv("API_PREFIX", "")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.APIPath() != "/medrouter/api" {
		t.Fatalf("default api path = %q", cfg.APIPath())
	}

	for _, bad := range []string{"/med/../api", "/med//api", "/med/./api"} {
		t.Setenv("API_PREFIX", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("API_PREFIX=%q should be rejected", bad)
		}
	}
}

func TestProductionValidation(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"

	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "missing secret",
			env:     map[string]string{"APP_ENV": "production"},
			wantErr: "SESSION_SECRET is required",
		},
		{
			name:    "short secret",
			env:     map[string]string{"APP_ENV": "production", "SESSION_SECRET": "short"},
			wantErr: "at least 32 characters",
		},
		{
			name: "debug email in production",
			env: map[string]string{
				"APP_ENV": "production", "SESSION_SECRET": secret,
				"EMAIL_DEBUG_MODE": "true",
			},
			wantErr: "EMAIL_DEBUG_MODE must be false",
		},
		{
			name: "missing smtp host",
			env: map[string]string{
				"APP_ENV": "production", "SESSION_SECRET": secret,
				"EMAIL_DEBUG_MODE": "false", "EMAIL_VERIFICATION_ENABLED": "true",
			},
			wantErr: "SMTP_HOST is required",
		},
		{
			name: "valid with smtp",
			env: map[string]string{
				"APP_ENV": "production", "SESSION_SECRET": secret,
				"EMAIL_DEBUG_MODE": "false", "EMAIL_VERIFICATION_ENABLED": "true",
				"SMTP_HOST": "smtp.example.com",
			},
		},
		{
			name: "debug explicitly allowed",
			env: map[string]string{
				"APP_ENV": "production", "SESSION_SECRET": secret,
				"EMAIL_DEBUG_MODE": "true", "ALLOW_EMAIL_DEBUG_IN_PRODUCTION": "true",
			},
		},
		{
			name: "verification disabled needs no smtp",
			env: map[string]string{
				"APP_ENV": "production", "SESSION_SECRET": secret,
				"EMAIL_DEBUG_MODE": "false", "EMAIL_VERIFICATION_ENABLED": "false",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			cfg, err := Load()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if !cfg.IsProduction() {
					t.Fatalf("IsProduction() = false")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestAssistantDefaultsFollowConfiguration(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// Nothing configured: the widget stays hidden rather than opening an empty
	// chat with no knowledge of the site.
	if cfg.AssistantEnabled {
		t.Fatal("assistant should stay off until an endpoint and model are set")
	}
	if cfg.AssistantMaxTokens != 700 || cfg.AssistantTimeout.Seconds() != 20 {
		t.Fatalf("assistant defaults = %d tokens / %s", cfg.AssistantMaxTokens, cfg.AssistantTimeout)
	}

	t.Setenv("ASSISTANT_BASE_URL", "https://api.example.com/v1/")
	t.Setenv("ASSISTANT_MODEL", "qwen-plus")

	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.AssistantEnabled {
		t.Fatal("an endpoint and model should enable the assistant by default")
	}
	if cfg.AssistantBaseURL != "https://api.example.com/v1" {
		t.Fatalf("base url = %q, the trailing slash should be trimmed", cfg.AssistantBaseURL)
	}

	t.Setenv("ASSISTANT_ENABLED", "false")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AssistantEnabled {
		t.Fatal("ASSISTANT_ENABLED=false was ignored")
	}
}

func TestUploadMultipartEnvAndCaps(t *testing.T) {
	t.Setenv("MC_UPLOAD_MULTIPART_SIZE", "6MiB")
	t.Setenv("MC_UPLOAD_MULTIPART_THREADS", "4")
	t.Setenv("S3_BUCKET", "my-bucket")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.UploadMultipartSize != 6<<20 || cfg.UploadMultipartThreads != 4 || cfg.S3Bucket != "my-bucket" {
		t.Fatalf("upload config = size %d threads %d bucket %q", cfg.UploadMultipartSize, cfg.UploadMultipartThreads, cfg.S3Bucket)
	}

	t.Setenv("MC_UPLOAD_MULTIPART_SIZE", "64MiB")
	t.Setenv("MC_UPLOAD_MULTIPART_THREADS", "32")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.UploadMultipartSize != 8<<20 || cfg.UploadMultipartThreads != 8 {
		t.Fatalf("caps not applied: size %d threads %d", cfg.UploadMultipartSize, cfg.UploadMultipartThreads)
	}

	t.Setenv("MC_UPLOAD_MULTIPART_SIZE", "1MiB")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.UploadMultipartSize != 5<<20 {
		t.Fatalf("minimum not applied: %d", cfg.UploadMultipartSize)
	}
}
