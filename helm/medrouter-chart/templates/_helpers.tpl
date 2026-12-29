{{/*
Chart name. Kept independent of .Chart.Name because it is used in immutable
Deployment selectors.
*/}}
{{- define "medrouter.name" -}}
{{- default "medrouter" .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Fully qualified app name, used as the base for every resource name.
*/}}
{{- define "medrouter.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else if .Values.nameOverride -}}
{{- .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{/*
Common labels.
*/}}
{{- define "medrouter.labels" -}}
app.kubernetes.io/name: {{ include "medrouter.name" . }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
{{- end -}}

{{/*
Selector labels for a component.
Usage: {{ include "medrouter.selectorLabels" (dict "root" . "component" "app") }}
*/}}
{{- define "medrouter.selectorLabels" -}}
app.kubernetes.io/name: {{ include "medrouter.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end -}}

{{/*
Normalized BASE_PATH: "", or "/foo" without a trailing slash.
*/}}
{{- define "medrouter.basePath" -}}
{{- $raw := trim (toString .Values.config.BASE_PATH) -}}
{{- $clean := trimAll "/" $raw -}}
{{- if $clean -}}
{{- if not (regexMatch "^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$" $clean) -}}
{{- fail (printf "config.BASE_PATH must be a path prefix such as /medrouter, got %q" $raw) -}}
{{- end -}}
{{- range $segment := splitList "/" $clean -}}
{{- if or (eq $segment ".") (eq $segment "..") -}}
{{- fail (printf "config.BASE_PATH must not contain . or .. path segments, got %q" $raw) -}}
{{- end -}}
{{- end -}}
{{- printf "/%s" $clean -}}
{{- end -}}
{{- end -}}

{{/*
Normalized API_PREFIX: the prefix the API lives under; the app mounts it at
API_PREFIX + "/api" (default /medrouter -> /medrouter/api). "/" means the API
is at /api. When BASE_PATH is set, the API must live under it so the published
Ingress/HTTPRoute (which routes the site prefix) reaches it.
*/}}
{{- define "medrouter.apiPrefix" -}}
{{- $base := include "medrouter.basePath" . -}}
{{- $raw := trim (toString .Values.config.API_PREFIX) -}}
{{- if not $raw -}}
{{- printf "/medrouter" -}}
{{- else if eq $raw "/" -}}
{{- printf "/" -}}
{{- else -}}
{{- $clean := trimAll "/" $raw -}}
{{- if not $clean -}}
{{- fail (printf "config.API_PREFIX must be a prefix such as /medrouter or /, got %q" $raw) -}}
{{- end -}}
{{- if not (regexMatch "^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$" $clean) -}}
{{- fail (printf "config.API_PREFIX must be a prefix such as /medrouter or /, got %q" $raw) -}}
{{- end -}}
{{- range $segment := splitList "/" $clean -}}
{{- if or (eq $segment ".") (eq $segment "..") -}}
{{- fail (printf "config.API_PREFIX must not contain . or .. path segments, got %q" $raw) -}}
{{- end -}}
{{- end -}}
{{- $api := printf "/%s" $clean -}}
{{- if and $base (not (hasPrefix $base $api)) -}}
{{- fail (printf "config.API_PREFIX (%s) must start with config.BASE_PATH (%s)" $api $base) -}}
{{- end -}}
{{- $api -}}
{{- end -}}
{{- end -}}

{{/*
Browser-visible origin. Configured value wins; otherwise derive it from the
first Ingress host (https when TLS is enabled) or, for a Gateway-only install,
from the first HTTPRoute hostname (the platform Gateway terminates TLS, so
https). Falls back to the port-forward address. Login POSTs are origin-checked,
so this must match the browser URL.
*/}}
{{- define "medrouter.publicOrigin" -}}
{{- $configured := trim (toString .Values.config.PUBLIC_ORIGIN) -}}
{{- if $configured -}}
{{- trimSuffix "/" $configured -}}
{{- else if and .Values.ingress.enabled .Values.ingress.hosts -}}
{{- $scheme := ternary "https" "http" .Values.ingress.tls.enabled -}}
{{- printf "%s://%s" $scheme (first .Values.ingress.hosts) -}}
{{- else if and .Values.gateway.enabled .Values.gateway.hostnames -}}
{{- printf "https://%s" (first .Values.gateway.hostnames) -}}
{{- else -}}
{{- printf "http://localhost:%s" (toString .Values.config.PORT) -}}
{{- end -}}
{{- end -}}

{{/*
Session cookie Secure flag: explicit value wins, otherwise https origins get
Secure cookies and plain-http local port-forwards remain usable.
*/}}
{{- define "medrouter.sessionCookieSecure" -}}
{{- $secure := "" -}}
{{- if hasKey .Values.config "SESSION_COOKIE_SECURE" -}}
{{- $secure = toString .Values.config.SESSION_COOKIE_SECURE -}}
{{- end -}}
{{- if $secure -}}
{{- if not (has $secure (list "true" "false")) -}}
{{- fail (printf "config.SESSION_COOKIE_SECURE must be \"true\", \"false\" or empty (auto), got %q" $secure) -}}
{{- end -}}
{{- $secure -}}
{{- else -}}
{{- if hasPrefix "https://" (include "medrouter.publicOrigin" .) -}}true{{- else -}}false{{- end -}}
{{- end -}}
{{- end -}}

{{/*
API path: the app mounts the API at API_PREFIX + "/api".
*/}}
{{- define "medrouter.apiPath" -}}
{{- $prefix := include "medrouter.apiPrefix" . -}}
{{- if eq $prefix "/" -}}/api{{- else -}}{{ $prefix }}/api{{- end -}}
{{- end -}}

{{/*
Ingress path and probe path (the Go app serves /healthz under BASE_PATH).
*/}}
{{- define "medrouter.ingressPath" -}}
{{- $base := include "medrouter.basePath" . -}}
{{- if $base -}}{{ $base }}{{- else -}}/{{- end -}}
{{- end -}}

{{- define "medrouter.probePath" -}}
{{- printf "%s/healthz" (include "medrouter.basePath" .) -}}
{{- end -}}

{{/*
Created or pre-existing Secret name.
*/}}
{{- define "medrouter.secretName" -}}
{{- if .Values.secret.create -}}
{{- printf "%s-secret" (include "medrouter.fullname" .) -}}
{{- else -}}
{{- required "secret.existingSecret is required when secret.create=false" .Values.secret.existingSecret -}}
{{- end -}}
{{- end -}}

{{/*
Dedicated Secret for the USMS (SMS) AccessKey pair. Deliberately separate from
the chart Secret and from the S3/US3 credentials under
datasetFiles.credentials.
*/}}
{{- define "medrouter.usmsSecretName" -}}
{{- if .Values.usms.credentials.create -}}
{{- printf "%s-usms-credentials" (include "medrouter.fullname" .) -}}
{{- else -}}
{{- required "usms.credentials.existingSecret is required when usms.credentials.create=false" .Values.usms.credentials.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "medrouter.pvcName" -}}
{{- printf "%s-data" (include "medrouter.fullname" .) -}}
{{- end -}}

{{/*
Service account used by the MedRouter pod. Empty when the chart should fall back
to the namespace default account.
*/}}
{{- define "medrouter.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "medrouter.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/*
Cluster-scoped RBAC name. Namespace is included so two releases with the same
name in different namespaces do not fight over the same ClusterRole.
*/}}
{{- define "medrouter.modelLibraryRBACName" -}}
{{- printf "%s-%s-model-library" (include "medrouter.fullname" .) .Release.Namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "medrouter.datasetLibraryRBACName" -}}
{{- printf "%s-%s-dataset-library" (include "medrouter.fullname" .) .Release.Namespace | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
CloudNativePG Cluster CR name. Truncated so the operator-derived service names
(<name>-rw, <name>-ro, <name>-pgbouncer) stay within 63 characters.
*/}}
{{- define "medrouter.postgresClusterName" -}}
{{- printf "%s-postgres" (include "medrouter.fullname" .) | trunc 50 | trimSuffix "-" -}}
{{- end -}}

{{/*
Writable PostgreSQL endpoint: the CloudNativePG read-write service follows the
current primary across failovers.
*/}}
{{- define "medrouter.postgresAddr" -}}
{{- printf "%s-rw:5432" (include "medrouter.postgresClusterName" .) -}}
{{- end -}}

{{/*
basic-auth Secret passed to spec.bootstrap.initdb.secret. The operator applies
its password to the database owner role and re-applies it on change.
*/}}
{{- define "medrouter.postgresAppAuthSecretName" -}}
{{- printf "%s-app-auth" (include "medrouter.postgresClusterName" .) -}}
{{- end -}}

{{/*
Chart-managed Secret holding SQL_DSN for the managed cluster.
*/}}
{{- define "medrouter.postgresDSNSecretName" -}}
{{- printf "%s-postgres-dsn" (include "medrouter.fullname" .) -}}
{{- end -}}

{{/*
Fail the render when a value embedded verbatim in a URI connection string
would break the userinfo segment. Generated passwords are alphanumeric and
always pass; explicit values with URI special characters are rejected instead
of being percent-encoded so the rendered DSN stays predictable for psql and
pgx alike.
Usage: {{ include "medrouter.assertDSNSafe" (dict "value" $pw "label" "secrets.POSTGRES_PASSWORD") }}
*/}}
{{- define "medrouter.assertDSNSafe" -}}
{{- $v := toString .value -}}
{{- if or (contains "'" $v) (contains " " $v) (contains "@" $v) (contains ":" $v) (contains "/" $v) (contains "?" $v) (contains "#" $v) (contains "[" $v) (contains "]" $v) (contains "%" $v) -}}
{{- fail (printf "%s must not contain single quotes, spaces or URI special characters (@ : / ? # [ ] %%)" .label) -}}
{{- end -}}
{{- end -}}

{{/*
Render-time validation shared by the chart templates. Called from the
ConfigMap, which is always rendered.
*/}}
{{- define "medrouter.validate" -}}
{{- $mode := toString (default "postgres" .Values.database.mode) -}}
{{- if not (has $mode (list "postgres" "external" "sqlite")) -}}
{{- fail (printf "database.mode must be 'postgres', 'external' or 'sqlite', got %q" $mode) -}}
{{- end -}}

{{- $replicas := int (default 1 .Values.replicaCount) -}}
{{- if lt $replicas 1 -}}
{{- fail "replicaCount must be at least 1" -}}
{{- end -}}
{{- if and (eq $mode "sqlite") (gt $replicas 1) -}}
{{- fail "replicaCount > 1 requires database.mode=postgres or external: SQLite is a single-writer file and cannot be shared between pods" -}}
{{- end -}}

{{- if eq $mode "external" -}}
{{- if and .Values.secret.create (not (trim (toString .Values.database.external.dsn))) -}}
{{- fail "database.external.dsn is required when database.mode=external and secret.create=true (or set secret.create=false and provide SQL_DSN in secret.existingSecret)" -}}
{{- end -}}
{{- end -}}

{{- if eq $mode "postgres" -}}
{{- $pg := .Values.database.postgres -}}
{{- if not (trim (toString $pg.image)) -}}
{{- fail "database.postgres.image is required when database.mode=postgres" -}}
{{- end -}}
{{- if lt (int (default 0 $pg.instances)) 1 -}}
{{- fail "database.postgres.instances must be at least 1" -}}
{{- end -}}
{{- if not (trim (toString $pg.storage)) -}}
{{- fail "database.postgres.storage is required when database.mode=postgres" -}}
{{- end -}}
{{- $pgUser := trim (toString $pg.auth.username) -}}
{{- if not (regexMatch "^[a-z_][a-z0-9_]*$" $pgUser) -}}
{{- fail (printf "database.postgres.auth.username must match [a-z_][a-z0-9_]* (a PostgreSQL identifier embedded in SQL_DSN), got %q" $pgUser) -}}
{{- end -}}
{{- $pgDatabase := trim (toString $pg.auth.database) -}}
{{- if not (regexMatch "^[a-z_][a-z0-9_]*$" $pgDatabase) -}}
{{- fail (printf "database.postgres.auth.database must match [a-z_][a-z0-9_]* (a PostgreSQL identifier embedded in SQL_DSN), got %q" $pgDatabase) -}}
{{- end -}}
{{- $pgPassword := toString (default "" .Values.secrets.POSTGRES_PASSWORD) -}}
{{- if $pgPassword -}}
{{- include "medrouter.assertDSNSafe" (dict "value" $pgPassword "label" "secrets.POSTGRES_PASSWORD") -}}
{{- end -}}
{{- if and $pg.pgBouncer.enabled (lt (int (default 0 $pg.pgBouncer.replicas)) 1) -}}
{{- fail "database.postgres.pgBouncer.replicas must be at least 1 when the pooler is enabled" -}}
{{- end -}}
{{- if $pg.backups.enabled -}}
{{- $method := toString $pg.backups.method -}}
{{- if not (has $method (list "volumeSnapshot" "fileArchiving")) -}}
{{- fail (printf "database.postgres.backups.method must be volumeSnapshot or fileArchiving, got %q" $method) -}}
{{- end -}}
{{- if and (eq $method "fileArchiving") (not $pg.backups.barmanObjectStore) -}}
{{- fail "database.postgres.backups.barmanObjectStore is required when backups.method=fileArchiving" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- $_ := include "medrouter.secretName" . -}}
{{- $_ := include "medrouter.basePath" . -}}

{{- if and .Values.modelLibrary.enabled .Values.modelLibrary.rbac.create -}}
{{- if not (trim (toString (include "medrouter.serviceAccountName" .))) -}}
{{- fail "modelLibrary.rbac.create=true requires a service account; set serviceAccount.create=true or serviceAccount.name" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.modelLibrary.enabled .Values.modelLibrary.rbac.overview.create -}}
{{- $ns := trim (toString .Values.modelLibrary.overviewNamespace) -}}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$" $ns) -}}
{{- fail (printf "modelLibrary.overviewNamespace must be a valid Kubernetes namespace name, got %q" (toString .Values.modelLibrary.overviewNamespace)) -}}
{{- end -}}
{{- end -}}
{{- if lt (int (default 0 .Values.modelLibrary.cacheTTLSeconds)) 1 -}}
{{- fail "modelLibrary.cacheTTLSeconds must be at least 1" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.modelLibrary.requestTimeoutSeconds)) 1 -}}
{{- fail "modelLibrary.requestTimeoutSeconds must be at least 1" -}}
{{- end -}}
{{- if and .Values.datasetLibrary.enabled .Values.datasetLibrary.rbac.create -}}
{{- if not (trim (toString (include "medrouter.serviceAccountName" .))) -}}
{{- fail "datasetLibrary.rbac.create=true requires a service account; set serviceAccount.create=true or serviceAccount.name" -}}
{{- end -}}
{{- end -}}
{{- if lt (int (default 0 .Values.datasetLibrary.cacheTTLSeconds)) 1 -}}
{{- fail "datasetLibrary.cacheTTLSeconds must be at least 1" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.datasetLibrary.requestTimeoutSeconds)) 1 -}}
{{- fail "datasetLibrary.requestTimeoutSeconds must be at least 1" -}}
{{- end -}}
{{- if eq $mode "postgres" -}}
{{- $_ := include "medrouter.postgresClusterName" . -}}
{{- end -}}

{{- $origin := include "medrouter.publicOrigin" . -}}
{{- if not (regexMatch "^https?://[^/]+$" $origin) -}}
{{- fail (printf "config.PUBLIC_ORIGIN must be an http(s) origin without a path, got %q" $origin) -}}
{{- end -}}

{{- $port := int (toString .Values.config.PORT) -}}
{{- if or (lt $port 1) (gt $port 65535) -}}
{{- fail (printf "config.PORT must be a TCP port, got %q" (toString .Values.config.PORT)) -}}
{{- end -}}

{{- $bools := dict "REGISTER_ENABLED" .Values.config.REGISTER_ENABLED "EMAIL_VERIFICATION_ENABLED" .Values.config.EMAIL_VERIFICATION_ENABLED "EMAIL_DEBUG_MODE" .Values.config.EMAIL_DEBUG_MODE "ALLOW_EMAIL_DEBUG_IN_PRODUCTION" .Values.config.ALLOW_EMAIL_DEBUG_IN_PRODUCTION "SMS_VERIFICATION_ENABLED" .Values.config.SMS_VERIFICATION_ENABLED "SMS_DEBUG_MODE" .Values.config.SMS_DEBUG_MODE "ALLOW_SMS_DEBUG_IN_PRODUCTION" .Values.config.ALLOW_SMS_DEBUG_IN_PRODUCTION -}}
{{- range $key, $value := $bools -}}
{{- $text := toString $value -}}
{{- if not (has $text (list "true" "false")) -}}
{{- fail (printf "config.%s must be \"true\" or \"false\", got %q" $key $text) -}}
{{- end -}}
{{- end -}}

{{- $tlsMode := toString .Values.config.SMTP_TLS_MODE -}}
{{- if not (has $tlsMode (list "implicit" "starttls" "none")) -}}
{{- fail (printf "config.SMTP_TLS_MODE must be implicit, starttls or none, got %q" $tlsMode) -}}
{{- end -}}

{{- if eq (toString .Values.config.EMAIL_VERIFICATION_ENABLED) "true" -}}
{{- if eq (toString .Values.config.EMAIL_DEBUG_MODE) "true" -}}
{{- if ne (toString .Values.config.ALLOW_EMAIL_DEBUG_IN_PRODUCTION) "true" -}}
{{- fail "EMAIL_DEBUG_MODE=true in production requires config.ALLOW_EMAIL_DEBUG_IN_PRODUCTION=true; prefer configuring SMTP instead" -}}
{{- end -}}
{{- else if not (trim (toString .Values.config.SMTP_HOST)) -}}
{{- fail "config.SMTP_HOST is required when config.EMAIL_VERIFICATION_ENABLED=true (or disable email verification)" -}}
{{- end -}}
{{- end -}}

{{- /*
SMS (USMS) verification. Phone verification is the default channel, so the
chart checks that a deployment which enables it is at least self-consistent:
debug-in-production needs an explicit opt-in, and a half-filled credential set
is always an error. A completely empty credential set is left to the
application, which refuses to boot in production without it, so `helm template`
still works on a bare clone.
*/ -}}
{{- if eq (toString .Values.config.SMS_VERIFICATION_ENABLED) "true" -}}
{{- if eq (toString .Values.config.SMS_DEBUG_MODE) "true" -}}
{{- if ne (toString .Values.config.ALLOW_SMS_DEBUG_IN_PRODUCTION) "true" -}}
{{- fail "SMS_DEBUG_MODE=true in production requires config.ALLOW_SMS_DEBUG_IN_PRODUCTION=true; prefer configuring the USMS credentials instead" -}}
{{- end -}}
{{- else -}}
{{- $publicKey := trim (toString .Values.usms.credentials.publicKey) -}}
{{- $privateKey := trim (toString .Values.usms.credentials.privateKey) -}}
{{- $templateID := trim (toString .Values.config.USMS_TEMPLATE_ID) -}}
{{- $externalSecret := trim (toString .Values.usms.credentials.existingSecret) -}}
{{- if eq (trim (toString .Values.usms.credentials.publicKeyKey)) (trim (toString .Values.usms.credentials.privateKeyKey)) -}}
{{- fail "usms.credentials.publicKeyKey and usms.credentials.privateKeyKey must differ" -}}
{{- end -}}
{{- if or (and $publicKey (not $privateKey)) (and $privateKey (not $publicKey)) -}}
{{- fail "usms.credentials.publicKey and usms.credentials.privateKey must be set together" -}}
{{- end -}}
{{- if and (or $publicKey $privateKey) (not $templateID) -}}
{{- fail "config.USMS_TEMPLATE_ID is required when the USMS access keys are set" -}}
{{- end -}}
{{- if and $templateID (not $publicKey) (not $externalSecret) -}}
{{- fail "config.USMS_TEMPLATE_ID is set but no USMS access keys are configured; set usms.credentials.publicKey/privateKey or point usms.credentials.existingSecret at a Secret holding them" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- if .Values.ingress.enabled -}}
{{- if not .Values.ingress.hosts -}}
{{- fail "ingress.hosts must contain at least one host when ingress.enabled=true" -}}
{{- end -}}
{{- if and .Values.ingress.tls.enabled (not (trim (toString .Values.ingress.tls.secretName))) -}}
{{- fail "ingress.tls.secretName is required when ingress.tls.enabled=true" -}}
{{- end -}}
{{- end -}}

{{/* Surfaces a missing usms.credentials.existingSecret at render time. */}}
{{- $_ := include "medrouter.usmsSecretName" . -}}

{{- $reserved := list "APP_ENV" "PORT" "BASE_PATH" "API_PREFIX" "PUBLIC_ORIGIN" "SYSTEM_NAME" "REGISTER_ENABLED" "EMAIL_VERIFICATION_ENABLED" "EMAIL_DEBUG_MODE" "ALLOW_EMAIL_DEBUG_IN_PRODUCTION" "SMS_VERIFICATION_ENABLED" "SMS_DEBUG_MODE" "ALLOW_SMS_DEBUG_IN_PRODUCTION" "USMS_ENDPOINT" "USMS_PROJECT_ID" "USMS_TEMPLATE_ID" "USMS_TEMPLATE_PARAMS" "USMS_SIGNATURE" "USMS_TIMEOUT_SECONDS" "USMS_PUBLIC_KEY" "USMS_PRIVATE_KEY" "SESSION_COOKIE_SECURE" "SESSION_TTL_DAYS" "SESSION_TOUCH_INTERVAL_SECONDS" "TRUSTED_PROXIES" "SMTP_HOST" "SMTP_PORT" "SMTP_TLS_MODE" "SMTP_FROM" "SMTP_USERNAME" "LICENSE_INQUIRY_NOTIFY_EMAIL" "GITHUB_CLIENT_ID" "GOOGLE_CLIENT_ID" "OIDC_ISSUER_URL" "OIDC_CLIENT_ID" "OIDC_DISPLAY_NAME" "OIDC_SCOPES" "INITIAL_ADMIN_USERNAME" "INITIAL_ADMIN_EMAIL" "SQLITE_PATH" "SQL_DSN" "SESSION_SECRET" "MODEL_LIBRARY_ENABLED" "MODEL_LIBRARY_CACHE_TTL_SECONDS" "MODEL_LIBRARY_REQUEST_TIMEOUT_SECONDS" "MODEL_LIBRARY_OVERVIEW_NAMESPACE" "DATASET_LIBRARY_ENABLED" "DATASET_LIBRARY_CACHE_TTL_SECONDS" "DATASET_LIBRARY_REQUEST_TIMEOUT_SECONDS" -}}
{{- range $key, $_ := (default (dict) .Values.config.extra) -}}
{{- if has $key $reserved -}}
{{- fail (printf "config.extra.%s conflicts with a key managed by the chart; set the top-level value instead" $key) -}}
{{- end -}}
{{- end -}}

{{- include "medrouter.validateDsh" . -}}
{{- include "medrouter.validateScience" . -}}
{{- end -}}

{{/*
DSH runtime resource names.
*/}}
{{- define "medrouter.dshName" -}}
{{- $base := include "medrouter.fullname" . | trunc 59 | trimSuffix "-" -}}
{{- printf "%s-dsh" $base -}}
{{- end -}}

{{- define "medrouter.dshHeadlessName" -}}
{{- $base := include "medrouter.fullname" . | trunc 50 | trimSuffix "-" -}}
{{- printf "%s-dsh-headless" $base -}}
{{- end -}}

{{- define "medrouter.dshPVCName" -}}
{{- $base := include "medrouter.fullname" . | trunc 54 | trimSuffix "-" -}}
{{- printf "%s-dsh-data" $base -}}
{{- end -}}
{{- define "medrouter.scienceDshName" -}}
{{- $base := include "medrouter.fullname" . | trunc 51 | trimSuffix "-" -}}
{{- printf "%s-dsh-science" $base -}}
{{- end -}}

{{- define "medrouter.scienceDshHeadlessName" -}}
{{- $base := include "medrouter.fullname" . | trunc 42 | trimSuffix "-" -}}
{{- printf "%s-dsh-science-headless" $base -}}
{{- end -}}

{{- define "medrouter.scienceDshPVCName" -}}
{{- $base := include "medrouter.fullname" . | trunc 46 | trimSuffix "-" -}}
{{- printf "%s-dsh-science-data" $base -}}
{{- end -}}


{{/*
Effective minimum dsh replica count. The HPA owns scaling when enabled, but
the PDB and validation use the floor.
*/}}
{{- define "medrouter.dshMinReplicas" -}}
{{- if .Values.dsh.autoscaling.enabled -}}
{{- int (default 1 .Values.dsh.autoscaling.minReplicas) -}}
{{- else -}}
{{- int (default 1 .Values.dsh.replicaCount) -}}
{{- end -}}
{{- end -}}

{{/*
Render-time validation for the DSH runtime. Called from medrouter.validate.
*/}}
{{- define "medrouter.validateDsh" -}}
{{- if .Values.dsh.enabled -}}
{{- if not (trim (toString .Values.dsh.image.repository)) -}}
{{- fail "dsh.image.repository is required when dsh.enabled=true" -}}
{{- end -}}

{{- $replicas := int (default 1 .Values.dsh.replicaCount) -}}
{{- if lt $replicas 1 -}}
{{- fail "dsh.replicaCount must be at least 1" -}}
{{- end -}}

{{- $min := int (default 1 .Values.dsh.autoscaling.minReplicas) -}}
{{- $max := int (default 1 .Values.dsh.autoscaling.maxReplicas) -}}
{{- if .Values.dsh.autoscaling.enabled -}}
{{- if lt $min 1 -}}
{{- fail "dsh.autoscaling.minReplicas must be at least 1" -}}
{{- end -}}
{{- if lt $max $min -}}
{{- fail "dsh.autoscaling.maxReplicas must be greater than or equal to minReplicas" -}}
{{- end -}}
{{- $cpuTarget := int (default 0 .Values.dsh.autoscaling.targetCPUUtilizationPercentage) -}}
{{- $memTarget := trim (toString .Values.dsh.autoscaling.targetMemoryUtilizationPercentage) -}}
{{- if and (le $cpuTarget 0) (not $memTarget) -}}
{{- fail "dsh.autoscaling.enabled=true needs at least one metric: set targetCPUUtilizationPercentage or targetMemoryUtilizationPercentage" -}}
{{- end -}}
{{- end -}}

{{- $accessModes := default (list) .Values.dsh.persistence.accessModes -}}
{{- $rwx := has "ReadWriteMany" $accessModes -}}
{{- $multiReplica := or (gt $replicas 1) (and .Values.dsh.autoscaling.enabled (gt $max 1)) -}}
{{- if and $multiReplica (not .Values.dsh.persistence.existingClaim) (not $rwx) -}}
{{- fail "dsh: more than one replica needs dsh.persistence.accessModes to include ReadWriteMany (or an existingClaim backed by shared storage); dsh-api keeps task state in memory and sessions on the volume" -}}
{{- end -}}

{{- if .Values.dsh.uploads.enabled -}}
{{- if not (or .Values.dsh.persistence.enabled .Values.dsh.persistence.existingClaim) -}}
{{- fail "dsh.uploads.enabled=true requires dsh.persistence.enabled=true (or existingClaim): MedRouter writes attachments into the volume the dsh pod reads" -}}
{{- end -}}
{{- if and (not .Values.dsh.persistence.existingClaim) (not $rwx) -}}
{{- fail "dsh.uploads.enabled=true mounts the same volume in the dsh and MedRouter pods; dsh.persistence.accessModes must include ReadWriteMany (or use an existingClaim backed by shared storage)" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.dsh.uploads.maxBytes)) 1 -}}
{{- fail "dsh.uploads.maxBytes must be at least 1" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.dsh.uploads.maxFiles)) 1 -}}
{{- fail "dsh.uploads.maxFiles must be at least 1" -}}
{{- end -}}
{{- if not (hasPrefix "/" (toString .Values.dsh.uploads.mount)) -}}
{{- fail "dsh.uploads.mount must be an absolute path inside the dsh container (for example /data/uploads)" -}}
{{- end -}}
{{- end -}}

{{- $defaultTimeout := int (default 0 .Values.dsh.agent.defaultTimeoutSeconds) -}}
{{- $maxTimeout := int (default 0 .Values.dsh.agent.maxTimeoutSeconds) -}}
{{- if or (lt $defaultTimeout 1) (lt $maxTimeout $defaultTimeout) -}}
{{- fail "dsh.agent timeouts must be positive and maxTimeoutSeconds >= defaultTimeoutSeconds" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.dsh.agent.maxConcurrent)) 1 -}}
{{- fail "dsh.agent.maxConcurrent must be at least 1" -}}
{{- end -}}

{{- $llmBase := trim (toString .Values.dsh.llm.baseURL) -}}
{{- if not (or (hasPrefix "http://" $llmBase) (hasPrefix "https://" $llmBase)) -}}
{{- fail "dsh.llm.baseURL must be an absolute http(s) URL of the AI gateway (for example http://cubestack-ai-private.envoy-gateway-system.svc.cluster.local/v1)" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.dsh.llm.contextWindow)) 1 -}}
{{- fail "dsh.llm.contextWindow must be a positive integer" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.dsh.llm.maxTokens)) 1 -}}
{{- fail "dsh.llm.maxTokens must be a positive integer" -}}
{{- end -}}
{{- if not (regexMatch "^[a-z0-9][a-z0-9-]*$" (trim (toString .Values.dsh.providerPrefix))) -}}
{{- fail "dsh.providerPrefix must be a lowercase hyphenated identifier (for example mr-)" -}}
{{- end -}}
{{- if not (trim (toString (include "medrouter.serviceAccountName" .))) -}}
{{- fail "dsh.enabled=true requires a service account to roll the dsh deployment when the model catalog changes; set serviceAccount.create=true or serviceAccount.name" -}}
{{- end -}}

{{- $port := int (toString .Values.dsh.service.port) -}}
{{- if or (lt $port 1) (gt $port 65535) -}}
{{- fail (printf "dsh.service.port must be a TCP port, got %q" (toString .Values.dsh.service.port)) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
Render-time validation for the isolated dsh-science runtime.
*/}}
{{- define "medrouter.validateScience" -}}
{{- if .Values.science.enabled -}}
{{- if not (trim (toString .Values.science.image.repository)) -}}
{{- fail "science.image.repository is required when science.enabled=true" -}}
{{- end -}}
{{- if lt (int (default 1 .Values.science.replicaCount)) 1 -}}
{{- fail "science.replicaCount must be at least 1" -}}
{{- end -}}

{{- $accessModes := default (list) .Values.science.persistence.accessModes -}}
{{- $rwx := has "ReadWriteMany" $accessModes -}}
{{- if and .Values.science.uploads.enabled -}}
{{- if not (or .Values.science.persistence.enabled .Values.science.persistence.existingClaim) -}}
{{- fail "science.uploads.enabled=true requires science.persistence.enabled=true (or existingClaim)" -}}
{{- end -}}
{{- if and (not .Values.science.persistence.existingClaim) (not $rwx) -}}
{{- fail "science.uploads.enabled=true mounts the same volume in the science and MedRouter pods; science.persistence.accessModes must include ReadWriteMany (or use an existingClaim backed by shared storage)" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.science.uploads.maxBytes)) 1 -}}
{{- fail "science.uploads.maxBytes must be at least 1" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.science.uploads.maxFiles)) 1 -}}
{{- fail "science.uploads.maxFiles must be at least 1" -}}
{{- end -}}
{{- if ne (trim (toString .Values.science.uploads.mount)) "/data/uploads" -}}
{{- fail "science.uploads.mount must be /data/uploads: the dsh-science container mounts its shared volume at /data, so uploads are available at /data/uploads" -}}
{{- end -}}
{{- end -}}

{{- $defaultTimeout := int (default 0 .Values.science.agent.defaultTimeoutSeconds) -}}
{{- $maxTimeout := int (default 0 .Values.science.agent.maxTimeoutSeconds) -}}
{{- if or (lt $defaultTimeout 1) (lt $maxTimeout $defaultTimeout) -}}
{{- fail "science.agent timeouts must be positive and maxTimeoutSeconds >= defaultTimeoutSeconds" -}}
{{- end -}}
{{- if lt (int (default 0 .Values.science.agent.maxConcurrent)) 1 -}}
{{- fail "science.agent.maxConcurrent must be at least 1" -}}
{{- end -}}
{{- $port := int (toString .Values.science.service.port) -}}
{{- if or (lt $port 1) (gt $port 65535) -}}
{{- fail (printf "science.service.port must be a TCP port, got %q" (toString .Values.science.service.port)) -}}
{{- end -}}
{{- if not (trim (toString (include "medrouter.serviceAccountName" .))) -}}
{{- fail "science.enabled=true requires a service account to roll the science deployment when the model catalog changes; set serviceAccount.create=true or serviceAccount.name" -}}
{{- end -}}
{{- end -}}
{{- end -}}
