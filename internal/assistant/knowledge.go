// Package assistant answers questions about MedRouter itself.
//
// The assistant is deliberately narrow: it explains how this site works and
// where to click. It is not a medical assistant, not a general chatbot, and it
// never answers questions about the outside world. Two mechanisms enforce
// that, and they do not depend on the model behaving:
//
//  1. Every question is first matched against a curated knowledge base. No
//     match means no answer — the service returns a short "I only cover
//     MedRouter" reply and never calls the model.
//  2. Links are never produced by the model. They come from the knowledge
//     entry that matched, so a hallucinated URL cannot reach the browser.
//
// When a model is configured it only rewrites the matched entries into an
// answer; when it is missing or failing, the same entry is returned verbatim.
// The widget therefore works on a fresh deployment with no model at all.
package assistant

// Link is one clickable destination shown under an answer. Paths are app
// routes (they may carry a query string), never absolute URLs: the frontend
// prefixes the deployment's base path.
type Link struct {
	Path    string `json:"path"`
	LabelEN string `json:"label_en"`
	LabelZH string `json:"label_zh"`
}

// Topic is one curated answer about MedRouter.
type Topic struct {
	ID string
	// Keywords drive retrieval. They are matched as substrings of the
	// lowercased question, so both Chinese terms and English words work and
	// no tokenizer is needed.
	Keywords []string
	TitleEN  string
	TitleZH  string
	// Body is the answer handed to the model as context, and returned
	// verbatim when no model is configured.
	BodyEN string
	BodyZH string
	Links  []Link
}

// Suggestion is a built-in question shown as a chip. Clicking it answers from
// the referenced topic without spending a model call.
type Suggestion struct {
	TopicID    string `json:"topic_id"`
	QuestionEN string `json:"question_en"`
	QuestionZH string `json:"question_zh"`
}

// topics is the whole knowledge base. Keep every claim true for the code in
// this repository: a wrong answer here is worse than "I don't know", because
// it is served without a model to soften it.
var topics = []Topic{
	{
		ID: "start",
		Keywords: []string{
			"开始", "上手", "入门", "第一次", "怎么用", "如何使用", "使用流程", "流程",
			"get started", "start", "begin", "first time", "how to use", "onboarding",
		},
		TitleEN: "Getting started",
		TitleZH: "快速开始",
		BodyEN: "MedRouter is a catalogue and workspace for medical AI models and datasets. " +
			"A typical first pass: sign up (mobile verification code or email code), " +
			"browse the model library and open a model's detail page to check versions, licence and usage boundary, " +
			"star what you care about, then open Studio and launch it with one click. " +
			"Studio can start an inference service, a development environment or a fine-tune job; " +
			"a normal account can keep one of each, so remove an old workspace before switching target. " +
			"Files can be browsed without signing in, but downloading needs an account. " +
			"The Chat page holds a general-purpose agent that you can point at your own running models.",
		BodyZH: "MedRouter 是医疗 AI 模型与数据集的目录和工作室。通常第一次使用是这样一条路径：" +
			"先注册（手机验证码或邮箱验证码），然后浏览模型库，打开模型详情核对版本、许可与使用边界，" +
			"把关心的模型收藏起来，再进工作室一键启动。" +
			"工作室可以启动推理服务、开发环境或微调任务；普通账号三类各一个，换目标前要先删掉旧的。" +
			"文件浏览不需要登录，下载需要登录。" +
			"对话页是通用智能体，可以指定你自己部署且运行中的模型。",
		Links: []Link{
			{Path: "/sign-up", LabelEN: "Create an account", LabelZH: "注册账号"},
			{Path: "/models", LabelEN: "Model library", LabelZH: "模型库"},
			{Path: "/studio", LabelEN: "Open Studio", LabelZH: "打开工作室"},
		},
	},
	{
		ID: "models-browse",
		Keywords: []string{
			"找模型", "筛选", "过滤", "搜索", "模型库", "目录", "科室", "模态", "任务",
			"证据等级", "许可", "排序", "分类",
			"find model", "filter", "search", "catalogue", "catalog", "department",
			"modality", "task", "evidence", "licence", "license", "sort",
		},
		TitleEN: "Finding a model",
		TitleZH: "找模型",
		BodyEN: "The model library at /models filters by department, modality, task, evidence level and licence, " +
			"and the keyword box searches names and descriptions. Filters are stored in the URL, " +
			"so a link you share opens the same result set. " +
			"Common starting points: imaging and respiratory models for lung nodule work, " +
			"pathology models for whole-slide images, and EMR text models for record generation or NER. " +
			"Sort by evidence when you need the highest-graded entries first.",
		BodyZH: "模型库在 /models，可以按科室、模态、任务、证据等级和许可筛选，关键词框会搜名称与简介。" +
			"筛选条件写在网址里，分享链接会打开同一批结果。" +
			"常见入口：肺部影像找科室＝影像/呼吸、任务＝检测或分割；病理看模态＝病理WSI；病历文本找模态＝EMR文本。" +
			"需要优先看证据等级最高的条目时，把排序切到证据等级。",
		Links: []Link{
			{Path: "/models", LabelEN: "Browse models", LabelZH: "浏览模型库"},
			{Path: "/models?department=%E5%BD%B1%E5%83%8F&task=%E6%A3%80%E6%B5%8B", LabelEN: "Imaging detection models", LabelZH: "影像检测模型"},
			{Path: "/models?modality=%E7%97%85%E7%90%86WSI", LabelEN: "Pathology (WSI) models", LabelZH: "病理 WSI 模型"},
		},
	},
	{
		ID: "model-detail",
		Keywords: []string{
			"详情", "版本", "模型卡", "运行时", "兼容", "证据", "许可", "使用边界",
			"来源", "文件", "下载", "数据集版本",
			"detail", "version", "model card", "runtime", "compatible", "evidence",
			"licence", "license", "boundary", "files", "download",
		},
		TitleEN: "Reading a model page",
		TitleZH: "看懂模型详情页",
		BodyEN: "A model page collects what the catalogue knows: the model card, every version with its own metadata, " +
			"the runtime profiles the model is compatible with, the licence, the usage boundary and the files. " +
			"The files tab lists the object storage layout and can preview small files; " +
			"downloading needs a signed-in account. " +
			"Whether a model is usable for your case still depends on its source and licence — " +
			"the catalogue records evidence, it does not certify fitness for clinical use.",
		BodyZH: "模型详情页把目录里已知的信息放在一起：模型卡、各个版本及其元数据、兼容的运行时档案、许可、使用边界和文件。" +
			"「文件」标签页可以浏览对象存储的目录、预览小文件；下载需要登录。" +
			"模型是否适用于你的场景，仍要结合来源与许可判断——目录记录的是证据信息，不构成临床适用性认证。",
		Links: []Link{
			{Path: "/models", LabelEN: "Back to the library", LabelZH: "回到模型库"},
		},
	},
	{
		ID: "commercial-models",
		Keywords: []string{
			"商业", "商用", "购买", "采购", "询价", "报价", "商务", "申请授权", "授权",
			"联系发布方", "联系方式", "厂商", "发布方", "获取模型", "购买模型",
			"商业数据集", "数据集授权", "购买数据集", "获取数据集",
			"commercial", "purchase", "procure", "quote", "vendor", "publisher contact",
			"licensing", "license inquiry", "buy", "contact publisher",
			"commercial dataset", "dataset license", "dataset licence", "license a dataset",
		},
		TitleEN: "Commercial models and datasets",
		TitleZH: "商业模型、数据集与授权咨询",
		BodyEN: "Models or datasets whose licence is marked as a commercial licence (for example “商业化授权”) cannot be used under an open licence. " +
			"Open the model or dataset detail page and click “Request a licence / Contact the publisher” next to the title. " +
			"After signing in, leave your organization, a contact (email or phone) and the intended use. " +
			"MedRouter stores the request for the platform operator to review and notifies the operator mailbox when configured; " +
			"it does not forward the request to the publisher automatically, and a reply is not guaranteed. " +
			"This is a licence inquiry, not an online purchase — the site does not take payment or grant licences automatically. " +
			"You can list models whose licence is labelled 商业化授权 in the model library with the licence filter; for datasets, check the licence on each dataset detail page.",
		BodyZH: "许可标注为商业化授权（如“商业化授权”）的模型或数据集，不能按开源许可直接使用。" +
			"打开模型或数据集详情页，点击标题旁的“申请授权 / 联系发布方”，登录后填写机构、联系方式（邮箱或手机）和用途说明。" +
			"MedRouter 会保存这条申请供平台运营方查看，并在配置了通知邮箱时提醒运营方；不会自动转交给发布方，也不保证回复。" +
			"这是授权咨询申请，不是线上下单——站点不支持在线支付，也不会自动发放授权。" +
			"可以在模型库用“许可”筛选查看许可标注为“商业化授权”的模型；数据集请在详情页查看许可说明。",
		Links: []Link{
			{Path: "/models?license=%E5%95%86%E4%B8%9A%E5%8C%96%E6%8E%88%E6%9D%83", LabelEN: "Browse commercial models", LabelZH: "浏览商业化授权模型"},
			{Path: "/datasets", LabelEN: "Dataset library", LabelZH: "数据集库"},
			{Path: "/models", LabelEN: "Model library", LabelZH: "模型库"},
		},
	},
	{
		ID: "datasets",
		Keywords: []string{
			"数据集", "数据", "样本", "标注", "语料", "去标识化", "伦理", "记录数",
			"dataset", "datasets", "data", "samples", "annotation", "de-identified", "ethics",
		},
		TitleEN: "Datasets",
		TitleZH: "数据集",
		BodyEN: "The dataset library at /datasets merges versions of the same semantic name and shows format, size, " +
			"record count, versions, and the access, de-identification and ethics notes the publisher declared. " +
			"Open a dataset to browse its files; previews are public and downloads need an account. " +
			"Downloads are metered with a daily quota (100 GiB by default for the whole deployment), " +
			"so pull what you need rather than mirroring a whole tree.",
		BodyZH: "数据集库在 /datasets，同名版本会合并展示，并列出格式、体积、记录数、版本，以及发布者声明的访问条件、去标识化与伦理说明。" +
			"打开数据集可以浏览文件；预览公开，下载需要登录。" +
			"下载有每日配额（默认整站 100 GiB），按需取用，不要整棵树镜像。",
		Links: []Link{
			{Path: "/datasets", LabelEN: "Browse datasets", LabelZH: "浏览数据集"},
			{Path: "/datasets?sort=updated", LabelEN: "Recently updated", LabelZH: "最近更新"},
		},
	},
	{
		ID: "studio",
		Keywords: []string{
			"工作室", "部署", "启动", "推理服务", "开发环境", "工作台", "运行中", "停止",
			"删除工作区", "一键", "笔记本", "notebook", "jupyter",
			"studio", "deploy", "launch", "inference service", "workspace", "notebook", "stop", "delete",
		},
		TitleEN: "Studio",
		TitleZH: "工作室",
		BodyEN: "Studio turns a starred model or dataset into something runnable. Star an entry in the library, " +
			"open /studio and launch it: runtime, GPU count and image are matched for you. " +
			"There are three kinds of workspace — inference service, development environment and fine-tune. " +
			"A normal account keeps at most one of each, so delete the current one before switching target; " +
			"administrators are not limited. A running inference service is also usable from the trial panel " +
			"(NER, zero-shot, rerank and segmentation models expose their native API there) " +
			"and appears in the Chat page model picker.",
		BodyZH: "工作室把收藏的模型或数据集变成可运行的东西：在目录里收藏，进 /studio 一键启动，" +
			"运行时、卡数和镜像由后台匹配，不需要你选。" +
			"工作区分三类：推理服务、开发环境、微调。普通账号每类最多一个，换目标前先删掉现有的；管理员不受限制。" +
			"运行中的推理服务还能在试用面板里直接跑（NER、zero-shot、rerank、分割这些模型暴露各自的原始接口），" +
			"也会出现在对话页的模型下拉里。",
		Links: []Link{
			{Path: "/studio", LabelEN: "Open Studio", LabelZH: "打开工作室"},
			{Path: "/models", LabelEN: "Pick a model", LabelZH: "挑一个模型"},
		},
	},
	{
		ID: "finetune",
		Keywords: []string{
			"微调", "训练", "lora", "adapter", "样本上限", "显存", "卡数",
			"fine-tune", "finetune", "train", "training", "lora",
		},
		TitleEN: "Fine-tuning",
		TitleZH: "微调",
		BodyEN: "A fine-tune runs as a batch job from a fixed recipe: one accelerator, a baked image, " +
			"and the adapter written to a fixed output path. You pick a base model and a dataset, " +
			"and the training rows are capped (20000 by default) because a single accelerator takes hours on large sets. " +
			"Start it from Studio; the job's deadline and progress live with the workspace.",
		BodyZH: "微调是按固定配方跑的批处理任务：单卡、固定镜像、产物写到固定输出路径。" +
			"你选一个基座模型和一个数据集，训练行数有上限（默认 20000 行），因为单卡在大数据集上要跑很久。" +
			"在工作室里发起，任务的时限和进度跟着工作区走。",
		Links: []Link{
			{Path: "/studio", LabelEN: "Start from Studio", LabelZH: "去工作室发起"},
		},
	},
	{
		ID: "chat",
		Keywords: []string{
			"对话", "智能体", "agent", "会话", "附件", "上传文件", "产物", "预设", "模型下拉",
			"chat", "assistant agent", "session", "attachment", "artifact", "preset",
		},
		TitleEN: "The Chat page",
		TitleZH: "对话页",
		BodyEN: "The Chat page is a general-purpose agent, separate from this help widget. " +
			"Pick a model from the dropdown — your own running inference services plus any external " +
			"OpenAI-compatible model the platform configured — and talk in multiple turns. " +
			"You can switch models, choose a preset, attach files and download the artifacts a turn produces. " +
			"Conversation history is kept in the browser, while workspaces, sessions and artifacts are isolated per account.",
		BodyZH: "对话页是通用智能体，和现在这个帮助助手是两回事。" +
			"在模型下拉里选一个——你自己部署且运行中的推理服务，加上平台配置的外部 OpenAI 兼容模型——然后多轮对话。" +
			"可以切换模型、选择预设、上传附件，并下载每轮产生的产物。" +
			"会话历史存在浏览器里，工作区、会话归属和产物按账号隔离。",
		Links: []Link{
			{Path: "/chat", LabelEN: "Open Chat", LabelZH: "打开对话页"},
			{Path: "/studio", LabelEN: "Deploy a model first", LabelZH: "先部署一个模型"},
		},
	},
	{
		ID: "account",
		Keywords: []string{
			"注册", "登录", "登出", "密码", "验证码", "手机号", "邮箱", "账号", "账户",
			"oauth", "github", "google", "sso", "忘记密码", "改密码",
			"sign up", "sign in", "login", "logout", "password", "verification code",
			"phone", "email", "account", "reset password",
		},
		TitleEN: "Accounts and sign-in",
		TitleZH: "账号与登录",
		BodyEN: "Sign-up supports a mobile verification code (the default channel) or an email code, " +
			"plus GitHub, Google and a generic SSO provider when the operator enabled them. " +
			"Codes are six digits, valid for 10 minutes and capped at 5 attempts; a resend has a 60-second cool-down. " +
			"Passwords are 8–20 characters with upper case, lower case and a digit. " +
			"Sessions are cookie based and last 30 days by default, renewed while you use the site.",
		BodyZH: "注册支持手机验证码（默认通道）或邮箱验证码；运营方开启后还可以用 GitHub、Google 或通用 SSO 登录。" +
			"验证码是 6 位数字，10 分钟内有效，最多尝试 5 次，重发有 60 秒冷却。" +
			"密码 8–20 位，需包含大小写字母和数字。" +
			"登录态用 Cookie 保存，默认 30 天，使用中会自动续期。",
		Links: []Link{
			{Path: "/sign-up", LabelEN: "Sign up", LabelZH: "注册"},
			{Path: "/sign-in", LabelEN: "Sign in", LabelZH: "登录"},
		},
	},
	{
		ID: "limits",
		Keywords: []string{
			"限制", "配额", "上限", "额度", "限流", "多久", "次数", "并发", "费用", "收费", "价格",
			"limit", "quota", "rate limit", "how many", "concurrency", "price", "cost", "free",
		},
		TitleEN: "Limits and quotas",
		TitleZH: "限制与配额",
		BodyEN: "The limits a user runs into: one workspace of each kind (inference service, development environment, " +
			"fine-tune) for a normal account; 5 verification-code attempts and a 60-second resend cool-down; " +
			"a deployment-wide download quota of 100 GiB per day and a cap on concurrent previews. " +
			"This help assistant has its own per-account hourly and daily question limits. " +
			"Prices and billing are not handled on this site version.",
		BodyZH: "会遇到的限制：普通账号三类工作区（推理服务、开发环境、微调）各一个；验证码最多试 5 次、重发冷却 60 秒；" +
			"整站每天 100 GiB 下载配额，并限制并发预览数量。" +
			"这个帮助助手另有按账号的小时/每日提问次数上限。" +
			"当前版本的站点不处理价格与计费。",
		Links: []Link{
			{Path: "/dashboard", LabelEN: "Your dashboard", LabelZH: "我的控制台"},
		},
	},
	{
		ID: "privacy",
		Keywords: []string{
			"隐私", "合规", "免责", "医疗建议", "协议", "条款", "数据安全", "脱敏",
			"privacy", "compliance", "disclaimer", "medical advice", "terms", "security",
		},
		TitleEN: "Privacy and disclaimer",
		TitleZH: "隐私与免责",
		BodyEN: "Catalogue content is informational and is not medical advice; it cannot replace a professional's judgement. " +
			"Datasets carry the access, de-identification and ethics notes their publisher declared — " +
			"check them before use. The privacy policy and user agreement describe how account data is handled.",
		BodyZH: "目录内容仅供参考，不构成医疗建议，也不能替代专业人员的判断。" +
			"数据集会带上发布者声明的访问条件、去标识化与伦理说明，使用前请核对。" +
			"隐私政策与用户协议说明账号数据的处理方式。",
		Links: []Link{
			{Path: "/privacy-policy", LabelEN: "Privacy policy", LabelZH: "隐私政策"},
			{Path: "/user-agreement", LabelEN: "User agreement", LabelZH: "用户协议"},
			{Path: "/about", LabelEN: "About MedRouter", LabelZH: "关于 MedRouter"},
		},
	},
}

// suggestions are the chips shown on an empty conversation. Each one answers
// from its topic with no model call, so first paint is instant and free.
var suggestions = []Suggestion{
	{TopicID: "start", QuestionEN: "How do I get started?", QuestionZH: "如何使用 MedRouter？"},
	{TopicID: "models-browse", QuestionEN: "How do I find the right model?", QuestionZH: "怎么快速找到我需要的模型？"},
	{TopicID: "commercial-models", QuestionEN: "How do I license a commercial model or dataset?", QuestionZH: "怎么获取商业授权的模型或数据集？"},
	{TopicID: "studio", QuestionEN: "What can Studio do?", QuestionZH: "工作室能做什么？"},
	{TopicID: "chat", QuestionEN: "How does the Chat page work?", QuestionZH: "对话页怎么用？"},
	{TopicID: "account", QuestionEN: "Which sign-in methods are supported?", QuestionZH: "支持哪些注册和登录方式？"},
	{TopicID: "limits", QuestionEN: "What limits should I know about?", QuestionZH: "有哪些使用限制？"},
}

// domainTerms gates every answer: a question must mention the product or one
// of its features before any reply is produced.
//
// Retrieval alone is not enough. Generic words such as "排序" appear in the
// knowledge keywords because the library sorts results, and a question like
// "帮我写一段 Python 快速排序" would otherwise match a topic and be answered.
// Requiring a product term first keeps off-topic questions out, and the
// refusal text shows the built-in questions so a user who was wrongly gated
// can recover in one click.
var domainTerms = []string{
	"medrouter",
	"模型", "数据集", "数据", "工作室", "对话", "账号", "账户", "登录", "注册", "密码", "验证码",
	"微调", "部署", "推理", "工作区", "下载", "上传", "预览", "文件", "版本", "许可", "证据",
	"配额", "限制", "收费", "价格", "隐私", "协议",
	"model", "dataset", "studio", "chat", "account", "login", "sign", "password", "code",
	"finetune", "fine-tune", "deploy", "inference", "workspace", "download", "upload",
	"preview", "file", "version", "licence", "license", "evidence", "quota", "limit",
	"price", "privacy", "terms",
}

// commercialTerms describe buying or licensing in general. They only count as
// a domain signal next to licensing context such as 模型/许可/授权/MedRouter,
// so questions like "帮我写一份采购合同" or "How do I purchase a bicycle?" stay
// out of scope and never reach the model provider.
var commercialTerms = []string{
	"商业", "商用", "购买", "采购", "询价", "报价", "商务", "发布方", "厂商",
	"commercial", "purchase", "procure", "quote", "vendor", "licensing", "buy",
}

var commercialContextTerms = []string{
	"模型", "数据集", "许可", "授权", "medrouter", "model", "dataset", "license", "licence", "平台", "站点", "网站",
}

// directLicensingTerms are unambiguous licensing questions that need no other
// context to pass the gate.
var directLicensingTerms = []string{
	"申请授权", "授权申请", "商业授权", "商业化授权", "联系发布方",
	"request a licence", "request a license", "license inquiry", "licence inquiry",
	"contact publisher", "publisher contact",
}

// Knowledge is the read-only knowledge base.
type Knowledge struct{}

// NewKnowledge returns the built-in knowledge base.
func NewKnowledge() *Knowledge { return &Knowledge{} }

// Suggestions returns the built-in question chips.
func (k *Knowledge) Suggestions() []Suggestion {
	out := make([]Suggestion, len(suggestions))
	copy(out, suggestions)
	return out
}

// Topic returns one topic by id.
func (k *Knowledge) Topic(id string) (Topic, bool) {
	for _, topic := range topics {
		if topic.ID == id {
			return topic, true
		}
	}
	return Topic{}, false
}

// All returns every topic, in the curated order.
func (k *Knowledge) All() []Topic {
	out := make([]Topic, len(topics))
	copy(out, topics)
	return out
}
