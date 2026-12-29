package router

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/controller"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/service"
	"github.com/suanova/medrouter/internal/webui"
)

type Deps struct {
	Config       *config.Config
	Users        *controller.UserController
	Verification *controller.VerificationController
	OAuth        *controller.OAuthController
	Status       *controller.StatusController
	Models       *controller.ModelController
	Datasets     *controller.DatasetController
	Studio       *controller.StudioController
	Discussions  *controller.DiscussionController
	Inquiries    *controller.LicenseInquiryController
	Chat         *controller.ChatController
	Science      *controller.ChatController
	Assistant    *controller.AssistantController
	Uploads      *controller.UploadController
	Audit        *controller.AuditController
	Auditor      *service.AuditService
	Sessions     *service.SessionService
	Static       fs.FS
}

func New(d Deps) *gin.Engine {
	if d.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	basePath := d.Config.BasePath
	apiPrefix := d.Config.APIPath()

	engine := gin.New()
	engine.Use(middleware.Recovery(), middleware.SecurityHeaders())
	// An empty list disables proxy header trust, so ClientIP is RemoteAddr.
	_ = engine.SetTrustedProxies(d.Config.TrustedProxies)
	// Request-level audit runs before every route so auth failures are
	// recorded too. Page views and clicks arrive via the browser beacon.
	engine.Use(middleware.AuditRequests(d.Sessions, apiPrefix, d.Auditor))

	api := engine.Group(apiPrefix)
	api.Use(middleware.LimitBody(), middleware.RequireSameOrigin(d.Config.PublicOrigin))

	api.GET("/status", d.Status.Get)
	// Catalog routes are public, but OptionalAuth lets a signed-in user see
	// their own private uploads and the "mine" filtered library.
	catalog := api.Group("", middleware.OptionalAuth(d.Sessions))
	catalog.GET("/models", d.Models.List)
	catalog.GET("/models/:name", d.Models.Get)
	// Browsing is public; downloading a file requires a signed-in user.
	catalog.GET("/models/:name/files", d.Models.Files)
	catalog.GET("/datasets", d.Datasets.List)
	catalog.GET("/datasets/:name", d.Datasets.Get)
	// Browsing is public; downloading a file requires a signed-in user.
	catalog.GET("/datasets/:name/files", d.Datasets.Files)
	if d.Discussions != nil {
		// Model discussions are public to read; posting requires an account.
		catalog.GET("/models/:name/discussions", d.Discussions.List)
		catalog.GET("/models/:name/discussions/:id/replies", d.Discussions.ListReplies)
		catalog.GET("/datasets/:name/discussions", d.Discussions.DatasetList)
		catalog.GET("/datasets/:name/discussions/:id/replies", d.Discussions.DatasetListReplies)
	}
	api.POST("/user/register", d.Users.Register)
	api.POST("/user/login", d.Users.Login)
	api.POST("/user/auth/logout", d.Users.Logout)
	api.POST("/verification/send", d.Verification.Send)
	api.GET("/oauth/:provider/start", d.OAuth.Start)
	api.GET("/oauth/:provider/callback", d.OAuth.Callback)
	if d.Audit != nil {
		// Browser-reported page views and clicks. OptionalAuth attributes the
		// event when a session cookie is present; signed-out browsing is kept
		// with no user id.
		api.POST("/audit/events", middleware.OptionalAuth(d.Sessions), d.Audit.RecordEvents)
	}
	// The in-app help widget. Public on purpose: it answers from a curated
	// knowledge base about this site, which is exactly what a visitor weighing
	// sign-up needs. The service meters a visitor by IP and a signed-in user by
	// account, and refuses anything that is not about MedRouter.
	if d.Assistant != nil {
		// OptionalAuth, not the bare group: the widget is public, but an
		// accountant-only question limit means a signed-in caller has to be
		// recognised here. Without it every visitor and every logged-in user
		// shared the 5/day anonymous bucket.
		assistant := api.Group("", middleware.OptionalAuth(d.Sessions))
		assistant.GET("/assistant/status", d.Assistant.Status)
		assistant.POST("/assistant/chat", d.Assistant.Ask)
	}
	// The dsh container fetches its startup model catalog here with the shared
	// DSH_API_KEY; browsers never call it.
	if d.Chat != nil {
		api.GET("/chat/runtime/models", d.Chat.RuntimeModels)
	}
	if d.Science != nil {
		api.GET("/science/runtime/models", d.Science.RuntimeModels)
	}

	protected := api.Group("")
	protected.Use(middleware.RequireAuth(d.Sessions))
	protected.GET("/user/self", d.Users.Self)
	if d.Audit != nil {
		protected.GET("/admin/audit-logs", d.Audit.List)
	}
	if d.Inquiries != nil {
		// Commercial licence inquiries require an account and are read by
		// administrators only.
		protected.POST("/models/:name/license-inquiries", d.Inquiries.CreateModel)
		protected.POST("/datasets/:name/license-inquiries", d.Inquiries.CreateDataset)
		protected.GET("/admin/license-inquiries", d.Inquiries.List)
	}
	protected.GET("/models/:name/files/download", d.Models.Download)
	protected.GET("/datasets/:name/files/download", d.Datasets.Download)
	// Preview transfers file content, so it is gated like a download; the
	// listing above stays public.
	protected.GET("/models/:name/files/preview", d.Models.Preview)
	protected.GET("/models/:name/files/content", d.Models.Content)
	protected.GET("/datasets/:name/files/preview", d.Datasets.Preview)
	protected.GET("/datasets/:name/files/content", d.Datasets.Content)
	if d.Discussions != nil {
		protected.POST("/models/:name/discussions", d.Discussions.Create)
		protected.POST("/models/:name/discussions/:id/replies", d.Discussions.Reply)
		protected.DELETE("/models/:name/discussions/:id", d.Discussions.Delete)
		protected.DELETE("/models/:name/discussions/:id/replies/:replyId", d.Discussions.DeleteReply)
		protected.POST("/datasets/:name/discussions", d.Discussions.DatasetCreate)
		protected.POST("/datasets/:name/discussions/:id/replies", d.Discussions.DatasetReply)
		protected.DELETE("/datasets/:name/discussions/:id", d.Discussions.DatasetDelete)
		protected.DELETE("/datasets/:name/discussions/:id/replies/:replyId", d.Discussions.DatasetDeleteReply)
	}
	// Studio state. Favorites drive one-click launch, so they are per user.
	protected.GET("/studio/favorites", d.Studio.ListFavorites)
	protected.POST("/studio/favorites", d.Studio.AddFavorite)
	protected.DELETE("/studio/favorites/:kind/:name", d.Studio.RemoveFavorite)
	protected.GET("/studio/workspaces", d.Studio.ListWorkspaces)
	protected.POST("/studio/workspaces", d.Studio.CreateWorkspace)
	protected.POST("/studio/workspaces/:id/open", d.Studio.OpenNotebook)
	protected.POST("/studio/workspaces/:id/:action", d.Studio.SetWorkspaceRunning)
	protected.DELETE("/studio/workspaces/:id", d.Studio.DeleteWorkspace)
	protected.GET("/studio/finetune/targets", d.Studio.FineTuneTargets)

	// Studio model runs carry base64 images/volumes, so they get a dedicated
	// group with a larger JSON body limit and the same origin/auth gates.
	invokeLimit := d.Config.StudioInvokeMaxBytes
	if invokeLimit <= 1<<20 {
		invokeLimit = 1<<20 + 1
	}
	invokes := engine.Group(apiPrefix)
	invokes.Use(
		middleware.RequireSameOrigin(d.Config.PublicOrigin),
		middleware.LimitLargeJSONBody(invokeLimit),
		middleware.RequireAuth(d.Sessions),
	)
	invokes.POST("/studio/models/:name/invoke", d.Studio.InvokeModel)

	// DeepSeek Harness agent behind the 对话 page. Every route forwards the
	// authenticated user id to dsh-api, which scopes workspaces and sessions
	// per account.
	if d.Chat != nil {
		protected.GET("/chat/status", d.Chat.Status)
		protected.POST("/chat/tasks", d.Chat.Submit)
		protected.GET("/chat/tasks/:id", d.Chat.Task)
		protected.DELETE("/chat/tasks/:id", d.Chat.Cancel)
		protected.POST("/chat/tasks/:id/questions/:callId/answer", d.Chat.AnswerQuestion)
		protected.GET("/chat/tasks/:id/files/:key", d.Chat.Artifact)

		// Uploads are multipart and much larger than the JSON API body limit,
		// so they get a dedicated group with the same origin and auth gates.
		uploadLimit := d.Config.DshUploadMaxBytes + (1 << 20)
		if uploadLimit <= 1<<20 {
			uploadLimit = 1<<20 + 1
		}
		uploads := engine.Group(apiPrefix)
		uploads.Use(
			middleware.RequireSameOrigin(d.Config.PublicOrigin),
			middleware.LimitUploadBody(uploadLimit),
			middleware.RequireAuth(d.Sessions),
		)
		uploads.POST("/chat/uploads", d.Chat.Upload)
	}

	// Isolated dsh-science runtime behind the 科研 page. Same contract as
	// Chat, but separate paths, preset and upload volume.
	if d.Science != nil {
		protected.GET("/science/status", d.Science.Status)
		protected.POST("/science/tasks", d.Science.Submit)
		protected.GET("/science/tasks/:id", d.Science.Task)
		protected.DELETE("/science/tasks/:id", d.Science.Cancel)
		protected.POST("/science/tasks/:id/questions/:callId/answer", d.Science.AnswerQuestion)
		protected.GET("/science/tasks/:id/files/:key", d.Science.Artifact)

		scienceUploadLimit := d.Config.ScienceUploadMaxBytes + (1 << 20)
		if scienceUploadLimit <= 1<<20 {
			scienceUploadLimit = 1<<20 + 1
		}
		scienceUploads := engine.Group(apiPrefix)
		scienceUploads.Use(
			middleware.RequireSameOrigin(d.Config.PublicOrigin),
			middleware.LimitUploadBody(scienceUploadLimit),
			middleware.RequireAuth(d.Sessions),
		)
		scienceUploads.POST("/science/uploads", d.Science.Upload)
	}

	// Model and dataset uploads. The body is the raw file, not JSON, so the
	// route gets its own group without LimitBody and with the same origin and
	// auth gates as the rest of the signed-in API.
	if d.Uploads != nil {
		uploads := engine.Group(apiPrefix)
		uploads.Use(
			middleware.RequireSameOrigin(d.Config.PublicOrigin),
			middleware.RequireAuth(d.Sessions),
		)
		uploads.GET("/uploads/status", d.Uploads.Status)
		uploads.POST("/uploads", d.Uploads.Upload)
		uploads.POST("/uploads/direct/init", middleware.LimitBody(), d.Uploads.DirectInit)
		uploads.POST("/uploads/direct/:id/parts", middleware.LimitBody(), d.Uploads.DirectParts)
		uploads.POST("/uploads/direct/:id/complete", d.Uploads.DirectComplete)
		uploads.DELETE("/uploads/direct/:id", d.Uploads.DirectAbort)
		uploads.GET("/uploads/mine", d.Uploads.Mine)
		uploads.POST("/uploads/register", middleware.LimitBody(), d.Uploads.Register)
		uploads.GET("/uploads/items/:id/download", d.Uploads.Download)
		uploads.DELETE("/uploads/items/:id", d.Uploads.Delete)
	}

	engine.GET(basePath+"/healthz", d.Status.Health)

	// Notebooks publish a host-less path route on the platform Gateway, which
	// a hostname-scoped route on this app shadows. Forward their traffic to the
	// operator's published Gateway endpoint instead; Jupyter still
	// authenticates each request.
	if d.Config.StudioEnabled && d.Config.StudioNamespace != "" && d.Studio != nil {
		engine.Any("/dev/"+d.Config.StudioNamespace+"/:name/*rest", d.Studio.ProxyNotebook)
	}

	static := webui.New(d.Static, basePath, apiPrefix)
	// Where the API used to live before API_PREFIX moved it. Keep it a JSON
	// 404 instead of the SPA shell so API clients cannot mistake HTML for a
	// response. When API_PREFIX is still the default the first check covers it.
	legacyAPIPrefix := basePath + "/api"
	engine.NoRoute(func(c *gin.Context) {
		requestPath := c.Request.URL.Path
		if requestPath == apiPrefix || strings.HasPrefix(requestPath, apiPrefix+"/") {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "NOT_FOUND", "API endpoint not found"))
			return
		}
		if apiPrefix != legacyAPIPrefix &&
			(requestPath == legacyAPIPrefix || strings.HasPrefix(requestPath, legacyAPIPrefix+"/")) {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "NOT_FOUND", "API endpoint not found; the API moved to "+apiPrefix))
			return
		}
		static.ServeHTTP(c.Writer, c.Request)
	})

	return engine
}
