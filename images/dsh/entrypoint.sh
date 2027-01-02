#!/bin/sh
# DSH 容器入口：首次启动把镜像内置的 profile 种子复制到数据卷，准备 Agent
# 工作目录，然后以容器网卡地址:3080 启动 Web 服务（端口/网卡由 overlay.yml 固定）。
set -eu

export DSH_HOME="${DSH_HOME:-/data}"
variant="${DSH_VARIANT:-chat}"
export DSH_WORKSPACE="${DSH_WORKSPACE:-$DSH_HOME/workspace}"

# dsh's credentials-local plugin creates the file with 660 on a fresh volume
# but refuses to load a non-600 file on later starts. Normalise it before exec
# so a pod restart does not fail.
if [ -f "$DSH_HOME/.credentials.yaml" ]; then
    chmod 600 "$DSH_HOME/.credentials.yaml" 2>/dev/null || true
fi

if [ ! -f "$DSH_HOME/profiles/web/package.json" ]; then
    mkdir -p "$DSH_HOME/profiles"
    cp -a /opt/dsh-seed/profiles/. "$DSH_HOME/profiles/"
fi

# pnpm 以相对路径记录本地插件链接；数据卷深度变化后可能失效。每次启动都把
# 镜像内的本地插件重新链接过去，已有数据卷也能拿到随镜像升级的新插件。
# medrouter-skills 只属于 chat 变体，科研运行时只保留 dsh-api。
if [ -d "$DSH_HOME/profiles/web" ]; then
    mkdir -p "$DSH_HOME/profiles/web/node_modules"
    ln -sfn /opt/dsh-plugins/dsh-api "$DSH_HOME/profiles/web/node_modules/dsh-api"
    if [ "$variant" != "science" ] && [ -d /opt/dsh-plugins/medrouter-skills ]; then
        ln -sfn /opt/dsh-plugins/medrouter-skills "$DSH_HOME/profiles/web/node_modules/medrouter-skills"
    fi
fi

mkdir -p "$DSH_WORKSPACE"
if [ "$variant" = "science" ]; then
    # 已有科研数据卷是从旧镜像复制的种子 profile，可能带着 chat 专用的
    # Office / medrouter-skills、更早的 dsh-science（已被 dsh-medicine 取代）
    # 以及 Office 版 AGENTS.md。启动时清理掉，让科研运行时只加载
    # DSH 基础 + dsh-medicine。
    for agents in "$DSH_HOME/AGENTS.md" "$DSH_WORKSPACE/AGENTS.md"; do
        if [ -f "$agents" ] && [ -f /opt/dsh/workspace-AGENTS.md ] && cmp -s "$agents" /opt/dsh/workspace-AGENTS.md; then
            rm -f "$agents"
        fi
    done
    if [ -f "$DSH_HOME/profiles/web/package.json" ]; then
        python3 - "$DSH_HOME/profiles/web/package.json" "$DSH_HOME/profiles/web/node_modules" "/opt/dsh-seed/profiles/web/node_modules" <<'PYCLEAN'
import json
import os
import shutil
import sys

package_path, modules, seed_modules = sys.argv[1], sys.argv[2], sys.argv[3]
with open(package_path, encoding="utf-8") as handle:
    data = json.load(handle)
deps = data.get("dependencies") or {}
changed = False
for name in ("@deepseek-ai/dsh-skill-office", "medrouter-skills", "dsh-science"):
    if name in deps:
        deps.pop(name)
        changed = True
    target = os.path.join(modules, *name.split("/"))
    if os.path.islink(target) or os.path.isfile(target):
        os.unlink(target)
    elif os.path.isdir(target):
        shutil.rmtree(target)

# dsh-medicine 零依赖（纯技能 + preset 内容包），离线可用：每次启动用镜像
# seed 里的副本覆盖数据卷里的旧版，并把依赖版本钉到镜像内置版本——与
# dsh-api 的 relink 哲学一致，让存量数据卷随镜像升级拿到新插件。
seed_pkg = os.path.realpath(os.path.join(seed_modules, "dsh-medicine"))
if os.path.isdir(seed_pkg):
    with open(os.path.join(seed_pkg, "package.json"), encoding="utf-8") as handle:
        version = json.load(handle).get("version") or "latest"
    target = os.path.join(modules, "dsh-medicine")
    if deps.get("dsh-medicine") != version or not os.path.isdir(target):
        if os.path.islink(target) or os.path.isfile(target):
            os.unlink(target)
        elif os.path.isdir(target):
            shutil.rmtree(target)
        shutil.copytree(seed_pkg, target)
        deps["dsh-medicine"] = version
        changed = True
if changed:
    data["dependencies"] = deps
    with open(package_path, "w", encoding="utf-8") as handle:
        json.dump(data, handle, ensure_ascii=False, indent=2)
        handle.write("\n")
PYCLEAN
    fi
else
    if [ ! -f "$DSH_WORKSPACE/AGENTS.md" ]; then
        cp /opt/dsh/workspace-AGENTS.md "$DSH_WORKSPACE/AGENTS.md"
    fi

    # 按用户拆分的任务目录（$DSH_WORKSPACE/<userId>）不是共享根的子孙项目，
    # AGENTS.md 的项目根发现走不到共享根那份约定；DSH_HOME/AGENTS.md 是 user-global
    # 指令文件，任何 cwd 都会加载。共享根那份保留给旧任务。
    if [ ! -f "$DSH_HOME/AGENTS.md" ]; then
        cp /opt/dsh/workspace-AGENTS.md "$DSH_HOME/AGENTS.md"
    fi
fi

# dsh 0.2.2 起拒绝 0.0.0.0 等通配地址，只接受具体网卡的 IP 字面量。容器内取
# 第一个非回环 IPv4（即 eth0），并通过 DSH_BIND_HOST 交给 overlay.yml；同时把
# 它写到文件里，供健康检查探活。
if [ -z "${DSH_BIND_HOST:-}" ]; then
    DSH_BIND_HOST=$(node -e 'const n = require("node:os").networkInterfaces(); for (const list of Object.values(n)) for (const a of list || []) if (a.family === "IPv4" && !a.internal) { process.stdout.write(a.address); process.exit(0) } process.exit(1)') || DSH_BIND_HOST=127.0.0.1
    export DSH_BIND_HOST
fi
printf '%s\n' "$DSH_BIND_HOST" > /tmp/dsh-bind-host

# 模型目录：DSH 服务两类模型。
#   1. 用户在 Studio 部署的推理服务（MedRouter 返回 id/name），统一走平台私有
#      AI 网关；请求体里的 model 就是服务名，网关据此选中后端。
#   2. 平台通过 Secret 配置的外部 OpenAI 兼容模型（返回 baseURL/model/apiKey），
#      各自使用自己的端点和密钥，provider id 由 MedRouter 显式给出。
# 文件随容器启动生成；模型集合或外部配置变化时 MedRouter 会给 Deployment 打
# annotation 触发滚动重启，从而重新拉取。
MODELS_FILE="$DSH_HOME/runtime-models.yml"
EXTERNAL_ENV_FILE="/tmp/dsh-external-env"
rm -f "$EXTERNAL_ENV_FILE"
export DSH_LLM_BASE_URL="${DSH_LLM_BASE_URL:-http://cubestack-ai-private.envoy-gateway-system.svc.cluster.local/v1}"
export DSH_LLM_CONTEXT_WINDOW="${DSH_LLM_CONTEXT_WINDOW:-32768}"
export DSH_LLM_MAX_TOKENS="${DSH_LLM_MAX_TOKENS:-8192}"
python3 - "$MODELS_FILE" "$EXTERNAL_ENV_FILE" <<'PY'
import json
import os
import shlex
import sys
import time
import urllib.request

path = sys.argv[1]
env_path = sys.argv[2]
url = os.environ.get("MEDROUTER_MODELS_URL", "")
key = os.environ.get("DSH_API_KEY", "")
base_url = os.environ.get("DSH_LLM_BASE_URL", "")
prefix = os.environ.get("DSH_MODEL_PROVIDER_PREFIX", "mr-")
try:
    context_window = int(os.environ.get("DSH_LLM_CONTEXT_WINDOW", "32768"))
    max_tokens = int(os.environ.get("DSH_LLM_MAX_TOKENS", "8192"))
except ValueError:
    context_window, max_tokens = 32768, 8192

def fetch_models():
    request = urllib.request.Request(
        url,
        headers={"Authorization": "Bearer " + key, "Accept": "application/json"},
    )
    with urllib.request.urlopen(request, timeout=5) as response:
        payload = json.load(response)
    return payload.get("data", {}).get("models", [])

models = []
if url:
    for attempt in range(30):
        try:
            models = fetch_models()
            break
        except Exception as exc:  # noqa: BLE001 - any failure means retry
            print(f"dsh: model catalog fetch failed ({attempt + 1}/30): {exc}", file=sys.stderr)
            time.sleep(2)

quote = json.dumps
lines = [
    "# Generated at container start from MedRouter's running inference services",
    "# and the platform's configured external models.",
    "- insert:",
    "    - id: llm-pi-ai",
    "      name: '@deepseek-ai/dsh-llm-pi-ai'",
    "      config:",
]
routes = []
# External API keys are exported as environment variables by the caller of this
# script instead of being written into the YAML, so they stay out of the volume.
exports = []
for index, entry in enumerate(models):
    name = str(entry.get("id") or "").strip()
    if not name:
        continue
    display = str(entry.get("name") or name).strip() or name
    model_id = str(entry.get("model") or name).strip() or name
    provider = str(entry.get("provider") or "").strip() or (prefix + name)
    is_external = bool(entry.get("provider") or entry.get("baseURL"))
    endpoint = str(entry.get("baseURL") or "").strip() or base_url
    try:
        ctx = int(entry.get("contextWindow") or context_window)
        out = int(entry.get("maxTokens") or max_tokens)
    except (TypeError, ValueError):
        ctx, out = context_window, max_tokens

    raw_input = entry.get("input")
    input_modalities = []
    if isinstance(raw_input, list):
        for modality in raw_input:
            value = str(modality).strip().lower()
            if value in ("text", "image") and value not in input_modalities:
                input_modalities.append(value)

    api_key = entry.get("apiKey")
    if isinstance(api_key, str) and api_key.strip():
        key_env = f"DSH_EXTERNAL_API_KEY_{index}"
        exports.append(f"export {key_env}={shlex.quote(api_key)}")
    elif is_external:
        # Never send the shared gateway key to a third-party endpoint; a model
        # that needs auth must configure its own key.
        key_env = ""
    else:
        key_env = "DSH_API_KEY"

    routes += [
        f"          {quote(provider)}:",
        f"            displayName: {quote(display)}",
        "            api: openai-completions",
        f"            baseURL: {quote(endpoint)}",
    ]
    if key_env:
        routes.append(f"            apiKeyEnv: {key_env}")
    routes += [
        f"            defaultContextWindow: {ctx}",
        f"            defaultMaxTokens: {out}",
        "            models:",
        f"              - id: {quote(model_id)}",
        f"                name: {quote(display)}",
        f"                contextWindow: {ctx}",
        f"                maxTokens: {out}",
    ]
    if input_modalities:
        routes.append(f"                input: {quote(input_modalities)}")
if routes:
    lines.append("        providers:")
    lines += routes
else:
    lines.append("        providers: {}")

with open(path, "w", encoding="utf-8") as handle:
    handle.write("\n".join(lines) + "\n")
if exports:
    fd = os.open(env_path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        handle.write("\n".join(exports) + "\n")
print(f"dsh: wrote {len(models)} model route(s) to {path}", file=sys.stderr)
PY

# 外部模型的密钥由上面的 Python 以 export 语句写入临时文件，在这里导入当前
# shell；exec 之后 dsh 与 pi-ai 都能读到。文件只存在到启动完成。
if [ -s "$EXTERNAL_ENV_FILE" ]; then
    set -a
    # shellcheck disable=SC1090
    . "$EXTERNAL_ENV_FILE"
    set +a
    rm -f "$EXTERNAL_ENV_FILE"
fi

# 启动器自己的选项（--patch）必须排在应用参数之前：解析器遇到第一个不认识的
# 参数后，其余全部原样交给 web 应用（--no-open 等）。chat 变体再追加
# overlay-chat.yml（Office / medrouter-skills / chat 预设），最后是刚生成的模型目录。
set -- web --patch /opt/dsh/overlay.yml
if [ "$variant" != "science" ] && [ -f /opt/dsh/overlay-chat.yml ]; then
    set -- "$@" --patch /opt/dsh/overlay-chat.yml
fi
set -- "$@" --patch "$MODELS_FILE" --no-open

# 通过非 loopback 主机名访问 Web UI 时，浏览器信任栅栏要求显式声明该 authority
# （空格分隔的 host 或 host:port 列表）。
# shellcheck disable=SC2086
if [ -n "${DSH_TRUSTED_HOST:-}" ]; then
    set -- "$@" --trusted-host $DSH_TRUSTED_HOST
fi

exec dsh "$@"
