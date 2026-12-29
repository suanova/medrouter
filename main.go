package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/suanova/medrouter/internal/assistant"
	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/controller"
	"github.com/suanova/medrouter/internal/kube"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/router"
	"github.com/suanova/medrouter/internal/s3"
	"github.com/suanova/medrouter/internal/service"
	"github.com/suanova/medrouter/internal/sms"
)

//go:embed all:web/dist
var webDist embed.FS

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := model.InitDB(cfg); err != nil {
		log.Fatalf("database: %v", err)
	}
	defer func() {
		if err := model.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()

	sessions := service.NewSessionService(cfg)
	email := service.NewEmailService(cfg)
	smsProvider := sms.NewProvider(sms.Options{
		Debug:          cfg.SMSDebugMode,
		SystemName:     cfg.SystemName,
		Endpoint:       cfg.USMSEndpoint,
		PublicKey:      cfg.USMSPublicKey,
		PrivateKey:     cfg.USMSPrivateKey,
		ProjectID:      cfg.USMSProjectID,
		TemplateID:     cfg.USMSTemplateID,
		TemplateParams: cfg.USMSTemplateParams,
		Signature:      cfg.USMSSignature,
		Timeout:        cfg.USMSTimeout,
	})
	verification := service.NewVerificationService(cfg, email, smsProvider)
	users := service.NewUserService(cfg, sessions, verification)
	oauth := service.NewOAuthService(cfg, users, sessions)
	catalog := service.NewModelCatalog(cfg, newCatalogSource(cfg))
	datasetCatalog := service.NewDatasetCatalog(cfg, newDatasetSource(cfg))
	// A typed nil must not be stored in an interface: a nil *s3.Client in
	// service.ObjectStore would defeat the disabled checks.
	var objectStore service.ObjectStore
	var uploadStore service.UploadStore
	if store := newObjectStore(cfg); store != nil {
		objectStore = store
		uploadStore = store
	}
	// The preview limiter and the download quota are per process, so both
	// libraries must share one instance; two would double the limits.
	fileLimiter := service.NewLimiter(cfg.S3PreviewConcurrency)
	fileQuota := common.NewByteQuota(cfg.S3DownloadDailyQuota, 24*time.Hour)
	modelFiles := service.NewFilesService(cfg, catalog, objectStore,
		service.WithLimiter(fileLimiter), service.WithQuota(fileQuota))
	datasetFiles := service.NewFilesService(cfg, datasetCatalog, objectStore,
		service.WithLimiter(fileLimiter), service.WithQuota(fileQuota))
	uploadService := service.NewUploadService(cfg, uploadStore).
		WithPublicDestinationGuard(func(ctx context.Context, kind, name string, userID int64) (bool, bool) {
			if kind == service.UploadKindDataset {
				return datasetCatalog.PublicDestinationOwner(ctx, name, userID)
			}
			return catalog.PublicDestinationOwner(ctx, name, userID)
		})

	userController := controller.NewUserController(cfg, users, sessions)
	verificationController := controller.NewVerificationController(verification)
	oauthController := controller.NewOAuthController(cfg, oauth, sessions)
	statusController := controller.NewStatusController(cfg, oauth)
	modelController := controller.NewModelController(catalog, modelFiles)
	datasetController := controller.NewDatasetController(datasetCatalog, datasetFiles)
	discussionController := controller.NewDiscussionController(service.NewDiscussionService(), catalog, datasetCatalog)
	inquiryController := controller.NewLicenseInquiryController(
		service.NewLicenseInquiryService(cfg, email), catalog, datasetCatalog)
	// A typed nil must not be stored in the interface: the service uses a nil
	// cluster to mean "dry-run or unavailable".
	var workspaceCluster service.WorkspaceCluster
	if client := newWorkspaceCluster(cfg); client != nil {
		workspaceCluster = client
	}
	datasetSize := func(ctx context.Context, name string) (string, bool) {
		detail, found := datasetCatalog.Detail(ctx, name)
		if !found || detail == nil {
			return "", false
		}
		return detail.Size, true
	}
	datasetReady := func(ctx context.Context, name string) bool {
		detail, found := datasetCatalog.Detail(ctx, name)
		return found && detail != nil && detail.StudioReady
	}
	finetuneService := service.NewFineTuneService(catalog, datasetCatalog)
	workspaceService := service.NewWorkspaceService(cfg, workspaceCluster, datasetSize).
		WithDatasetReady(datasetReady).
		WithFineTune(catalog.StorageOf, finetuneService).
		WithDeployment(catalog.Artifact, catalog.Profiles)
	if cfg.DshEnabled && cfg.DshDeploymentName != "" {
		// Roll the dsh runtime when the running inference set changes so it
		// rebuilds its model routes.
		workspaceService.WithDshCatalog(cfg.DshDeploymentName, cfg.DshDeploymentNamespace)
	}
	if cfg.ScienceEnabled && cfg.ScienceDeploymentName != "" {
		workspaceService.WithScienceDshCatalog(cfg.ScienceDeploymentName, cfg.ScienceDeploymentNamespace)
	}
	studioController := controller.NewStudioController(service.NewFavoriteService(), workspaceService, finetuneService,
		service.NewModelInvoker(cfg, workspaceService))

	// Request-level audit log: downloads and API calls are recorded by the
	// request middleware, page views and clicks by the browser beacon.
	var auditService *service.AuditService
	if cfg.AuditLogEnabled {
		auditService = service.NewAuditService()
	}
	auditController := controller.NewAuditController(auditService)

	// The chat controller talks to the in-cluster dsh runtime. A disabled or
	// unreachable runtime is reported by /api/chat/status and never prevents
	// MedRouter from starting.
	dshClient := service.NewDshClient(cfg)
	chatController := controller.NewChatController(cfg, dshClient)
	scienceDshClient := service.NewScienceDshClient(cfg)
	scienceController := controller.NewScienceController(cfg, scienceDshClient)

	// The help assistant answers from a curated knowledge base; the model is
	// optional and only rewrites the matched entries into prose.
	assistantService := assistant.NewService(assistant.Options{
		Enabled:         cfg.AssistantEnabled,
		BaseURL:         cfg.AssistantBaseURL,
		APIKey:          cfg.AssistantAPIKey,
		Model:           cfg.AssistantModel,
		Timeout:         cfg.AssistantTimeout,
		MaxTokens:       cfg.AssistantMaxTokens,
		HourlyLimit:     cfg.AssistantHourlyLimit,
		DailyLimit:      cfg.AssistantDailyLimit,
		GuestDailyLimit: cfg.AssistantGuestDailyLimit,
		DailyModelCalls: cfg.AssistantDailyModelCalls,
	})
	assistantController := controller.NewAssistantController(assistantService)
	// Catalog registration uses write-capable clients independent of Studio:
	// uploading a public model or dataset should work even when workbenches
	// are disabled. Each library uses its own configured API endpoint, falling
	// back to the shared endpoint when only one URL is set.
	modelRegClient := newRegistrationClient(cfg, cfg.ModelLibraryAPIURL)
	datasetRegURL := datasetAPIURL(cfg)
	datasetRegClient := modelRegClient
	if datasetRegURL != cfg.ModelLibraryAPIURL {
		datasetRegClient = newRegistrationClient(cfg, datasetRegURL)
	}
	var modelRegistrar, datasetRegistrar service.CatalogRegistrar
	if modelRegClient != nil {
		modelRegistrar = modelRegClient
	}
	if datasetRegClient != nil {
		datasetRegistrar = datasetRegClient
	}
	uploadRegistrar := service.NewUploadRegistrarWithClusters(cfg, modelRegistrar, datasetRegistrar).
		WithInvalidators(catalog.Invalidate, datasetCatalog.Invalidate)
	uploadController := controller.NewUploadController(uploadService, uploadRegistrar)

	engine := router.New(router.Deps{
		Config:       cfg,
		Users:        userController,
		Verification: verificationController,
		OAuth:        oauthController,
		Status:       statusController,
		Models:       modelController,
		Datasets:     datasetController,
		Studio:       studioController,
		Discussions:  discussionController,
		Inquiries:    inquiryController,
		Chat:         chatController,
		Science:      scienceController,
		Assistant:    assistantController,
		Uploads:      uploadController,
		Audit:        auditController,
		Auditor:      auditService,
		Sessions:     sessions,
		Static:       webDist,
	})

	reconcilerCtx, stopReconciler := context.WithCancel(context.Background())
	defer stopReconciler()
	if cfg.StudioEnabled {
		log.Printf("studio: enabled (dry-run=%t, namespace=%s)", cfg.StudioDryRun, cfg.StudioNamespace)
	}
	log.Printf("audit: enabled=%t", cfg.AuditLogEnabled)
	if workspaceCluster != nil {
		go workspaceService.RunReconciler(reconcilerCtx)
	}
	if cfg.DshEnabled {
		service.StartDshUploadCleanup(reconcilerCtx, cfg)
		log.Printf("chat: dsh runtime at %s (uploads: %t)", cfg.DshBaseURL, cfg.DshUploadsEnabled())
	} else {
		log.Printf("chat: disabled")
	}
	if cfg.ScienceEnabled {
		service.StartScienceUploadCleanup(reconcilerCtx, cfg)
		log.Printf("science: dsh runtime at %s (uploads: %t)", cfg.ScienceBaseURL, cfg.ScienceUploadsEnabled())
	} else {
		log.Printf("science: disabled")
	}

	if cfg.SessionSecret == config.DefaultDevSessionSecret {
		log.Printf("WARN using the development SESSION_SECRET; set SESSION_SECRET before deploying")
	}
	if !cfg.EmailVerificationEnabled {
		log.Printf("WARN email verification is disabled")
	}
	if cfg.SMSVerificationEnabled {
		log.Printf("sms verification: provider=%s", smsProvider.Name())
	} else {
		log.Printf("sms verification: disabled")
	}
	if providers := oauth.Providers(); len(providers) == 0 {
		log.Printf("oauth: no providers configured")
	} else {
		log.Printf("oauth: %d provider(s) configured", len(providers))
	}
	if cfg.ModelLibraryEnabled {
		if cfg.ModelLibraryAPIURL != "" {
			log.Printf("model library: using Kubernetes API at %s", cfg.ModelLibraryAPIURL)
		} else {
			log.Printf("model library: using in-cluster service account")
		}
	} else {
		log.Printf("model library: disabled")
	}
	if cfg.DatasetLibraryEnabled {
		if url := datasetAPIURL(cfg); url != "" {
			log.Printf("dataset library: using Kubernetes API at %s", url)
		} else {
			log.Printf("dataset library: using in-cluster service account")
		}
	} else {
		log.Printf("dataset library: disabled")
	}
	if objectStore != nil {
		if cfg.S3Endpoint != "" {
			log.Printf("file browser: object store at %s", cfg.S3Endpoint)
		} else {
			log.Printf("file browser: using the default AWS S3 endpoint (region %s)", cfg.S3Region)
		}
	} else {
		log.Printf("file browser: browsing disabled")
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("%s %s listening on http://localhost:%s%s", cfg.SystemName, cfg.Version, cfg.Port, cfg.BasePath)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "shutdown: %v\n", err)
	}
	auditService.Close()
}

// newObjectStore builds the S3-backed file browser store used by the dataset
// and model libraries. It returns nil (S3_DISABLED in the API) when the feature
// is off or misconfigured; a bad configuration must never keep MedRouter from
// starting.
func newObjectStore(cfg *config.Config) *s3.Client {
	if !cfg.S3Enabled {
		return nil
	}
	if cfg.S3Endpoint == "" {
		// Empty means the standard AWS S3 endpoint for S3_REGION. This is the
		// normal configuration on real AWS; custom stores set S3_ENDPOINT.
		log.Printf("file browser: no S3_ENDPOINT; using the default AWS endpoint (region %s)", cfg.S3Region)
	}
	credentials, err := cfg.LoadS3Credentials()
	if err != nil {
		log.Printf("WARN dataset files: %v", err)
		return nil
	}
	client, err := s3.New(s3.Options{
		Endpoint:         cfg.S3Endpoint,
		PublicEndpoint:   cfg.S3PublicEndpoint,
		Region:           cfg.S3Region,
		PathStyle:        cfg.S3PathStyle,
		AccessKeyID:      credentials.AccessKeyID,
		SecretAccessKey:  credentials.SecretAccessKey,
		SessionToken:     credentials.SessionToken,
		HTTPClient:       &http.Client{Timeout: cfg.S3Timeout},
		StreamHTTPClient: newStreamHTTPClient(cfg.S3Timeout),
		UploadHTTPClient: newUploadHTTPClient(cfg.S3Timeout),
	})
	if err != nil {
		log.Printf("WARN dataset files: %v", err)
		return nil
	}
	return client
}

// newStreamHTTPClient builds the client used for ranged reads. It must not
// carry a total Timeout: that value also bounds reading the response body, and
// a preview or PDF stream legitimately outlives a metadata call.
func newStreamHTTPClient(headerTimeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout
	return &http.Client{Transport: transport}
}

// newUploadHTTPClient builds the client used for multipart uploads. One 8 MiB
// part can take well over the 5s metadata timeout on a slow uplink, so only
// the response-header wait is bounded and the request context owns the rest.
func newUploadHTTPClient(headerTimeout time.Duration) *http.Client {
	if headerTimeout < 5*time.Minute {
		headerTimeout = 5 * time.Minute
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout
	return &http.Client{Transport: transport}
}

// newWorkspaceCluster builds the write-capable client the studio uses to
// create DevEnvironments. It is nil in dry-run mode, so the service can only
// compute plans and never touch the cluster.
func newWorkspaceCluster(cfg *config.Config) *kube.Client {
	if !cfg.StudioEnabled || cfg.StudioDryRun {
		return nil
	}
	var (
		client *kube.Client
		err    error
	)
	if url := datasetAPIURL(cfg); url != "" {
		client, err = kube.NewAPIClient(url, cfg.StudioTimeout)
	} else {
		client, err = kube.NewInClusterClient(cfg.StudioTimeout)
	}
	if err != nil {
		log.Printf("WARN studio: %v", err)
		return nil
	}
	return client
}

// newRegistrationClient builds one write-capable client for catalog
// registration. An empty url uses the in-cluster Kubernetes API; it returns
// nil when no API is reachable so uploads keep working without registration.
func newRegistrationClient(cfg *config.Config, url string) *kube.Client {
	timeout := cfg.ModelLibraryTimeout
	if cfg.DatasetLibraryTimeout > timeout {
		timeout = cfg.DatasetLibraryTimeout
	}
	if timeout < 10*time.Second {
		timeout = 10 * time.Second
	}
	var (
		client *kube.Client
		err    error
	)
	if url != "" {
		client, err = kube.NewAPIClient(url, timeout)
	} else {
		client, err = kube.NewInClusterClient(timeout)
	}
	if err != nil {
		log.Printf("WARN upload registration: %v", err)
		return nil
	}
	client.SetOverviewNamespace(cfg.ModelLibraryOverviewNamespace)
	return client
}

// newCatalogSource chooses the model-library data source. No configuration
// error is fatal: the page degrades to an unavailable state instead.
func newCatalogSource(cfg *config.Config) kube.Source {
	if !cfg.ModelLibraryEnabled {
		return kube.DisabledSource
	}
	if cfg.ModelLibraryAPIURL != "" {
		client, err := kube.NewAPIClient(cfg.ModelLibraryAPIURL, cfg.ModelLibraryTimeout)
		if err != nil {
			log.Printf("WARN model library: %v", err)
			return kube.NoClusterSource
		}
		client.SetOverviewNamespace(cfg.ModelLibraryOverviewNamespace)
		return client
	}
	client, err := kube.NewInClusterClient(cfg.ModelLibraryTimeout)
	if err != nil {
		log.Printf("WARN model library: %v", err)
		return kube.NoClusterSource
	}
	client.SetOverviewNamespace(cfg.ModelLibraryOverviewNamespace)
	return client
}

// datasetAPIURL returns the explicit dataset-library API URL, falling back to
// the model-library URL so one local `kubectl proxy` serves both catalogs.
func datasetAPIURL(cfg *config.Config) string {
	if cfg.DatasetLibraryAPIURL != "" {
		return cfg.DatasetLibraryAPIURL
	}
	return cfg.ModelLibraryAPIURL
}

// newDatasetSource chooses the dataset-library data source. No configuration
// error is fatal: the page degrades to an unavailable state instead.
func newDatasetSource(cfg *config.Config) kube.Source {
	if !cfg.DatasetLibraryEnabled {
		return kube.UnavailableSource{Reason: service.CatalogDisabled, Retryable: false}
	}
	if url := datasetAPIURL(cfg); url != "" {
		client, err := kube.NewAPIClient(url, cfg.DatasetLibraryTimeout)
		if err != nil {
			log.Printf("WARN dataset library: %v", err)
			return kube.NoClusterSource
		}
		client.SetOverviewNamespace(cfg.ModelLibraryOverviewNamespace)
		return client
	}
	client, err := kube.NewInClusterClient(cfg.DatasetLibraryTimeout)
	if err != nil {
		log.Printf("WARN dataset library: %v", err)
		return kube.NoClusterSource
	}
	client.SetOverviewNamespace(cfg.ModelLibraryOverviewNamespace)
	return client
}
