# MedRouter DSH 运行时镜像
#
# DeepSeek Harness（dsh）以 Web 模式运行，供 MedRouter 的「对话」页面通过
# dsh-api 调用。DSH_VARIANT=chat 时内置 Office（PPT/DOCX/XLSX）与医药技能；
# DSH_VARIANT=science 时只装 dsh-medicine（医学科研 bundle）及分析用 Python 栈。
#
# 构建（在仓库根目录）：
#   docker build -t medrouter-dsh:latest images/dsh
#
# 部署：helm 的 medrouter-chart 渲染 Deployment 与数据卷，DSH_HOME=/data。

FROM node:24-bookworm-slim

ARG DSH_VERSION=0.4.0-rc.2
ARG DSH_SKILL_OFFICE_VERSION=0.4.0-rc.2
# Routes OpenAI-compatible gateways (the platform's deployed inference services)
# through per-route headers. Versioned with the harness core.
ARG DSH_PI_AI_VERSION=0.4.0-rc.2
# science builds add the dsh-medicine bundle and its Python analysis stack.
ARG DSH_VARIANT=chat
ARG DSH_MEDICINE_VERSION=0.1.2
ARG QUARTO_VERSION=1.11.10

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates curl fontconfig fonts-noto-cjk git jq procps \
        python3 python3-pip unzip wget \
    && rm -rf /var/lib/apt/lists/*

RUN if [ "$DSH_VARIANT" = "science" ]; then \
        pip3 install --no-cache-dir --break-system-packages \
            pandas numpy scipy matplotlib scikit-learn seaborn openpyxl \
            lifelines statsmodels biopython pymupdf pdfplumber pypdf; \
        apt-get update \
        && apt-get install -y --no-install-recommends \
            build-essential bzip2 libasound2 libgbm1 libgomp1 libnss3 libxss1 \
            openssh-client rsync \
        && rm -rf /var/lib/apt/lists/* \
        && wget -q -O /tmp/quarto.tar.gz "https://github.com/quarto-dev/quarto-cli/releases/download/v${QUARTO_VERSION}/quarto-${QUARTO_VERSION}-linux-amd64.tar.gz" \
        && tar -xzf /tmp/quarto.tar.gz -C /opt \
        && ln -s "/opt/quarto-${QUARTO_VERSION}/bin/quarto" /usr/local/bin/quarto \
        && (PANDOC=$(find "/opt/quarto-${QUARTO_VERSION}" -type f -name pandoc | head -n 1); \
            [ -z "$PANDOC" ] || ln -s "$PANDOC" /usr/local/bin/pandoc) \
        && rm /tmp/quarto.tar.gz \
        && quarto --version \
        && curl -Ls https://micro.mamba.pm/api/micromamba/linux-64/latest \
            | tar -xj -C /usr/local bin/micromamba \
        && /usr/local/bin/micromamba --version; \
    else \
        pip3 install --no-cache-dir --break-system-packages \
            python-pptx python-docx openpyxl pillow; \
    fi

RUN npm install -g "@deepseek-ai/dsh@${DSH_VERSION}" pnpm@11

# 插件：dsh-api（MedRouter 的对外任务 API，含产物下载）与模型路由是两种
# variant 共用的基础；chat 额外装 MedRouter 的医药/演示文稿技能与 Office 技能，
# science 只装 dsh-medicine（医学科研技能 + medicine 预设），不带 Office/LibreOffice。
# 种子 profile 固定装在 /opt/dsh-seed，首次启动由 entrypoint 复制到数据卷。
#
# pnpm 11 遇到未放行的依赖构建脚本会直接失败（Office 技能经 libreoffice-kit
# 间接依赖 koffi）。koffi 的平台预编译包 @koromix/koffi-<platform> 已随包提供
# koffi.node，无需执行其 install 脚本，因此在 profile 里先写好包含 allowBuilds
# 的 pnpm 设置；文件必须在首次 `dsh plugin add` 之前存在，initProfile 只补齐
# 缺失文件、不会覆盖它，同时保证 node_modules 采用新装即用的 hoisted 布局。
COPY plugins/dsh-api /opt/dsh-plugins/dsh-api
COPY plugins/medrouter-skills /opt/dsh-plugins/medrouter-skills
COPY pnpm-workspace.yaml /opt/dsh-seed/profiles/web/pnpm-workspace.yaml
RUN DSH_HOME=/opt/dsh-seed dsh plugin --profile web add /opt/dsh-plugins/dsh-api \
    && DSH_HOME=/opt/dsh-seed dsh plugin --profile web add "@deepseek-ai/dsh-llm-pi-ai@${DSH_PI_AI_VERSION}" \
    && if [ "$DSH_VARIANT" = "science" ]; then \
        DSH_HOME=/opt/dsh-seed dsh plugin --profile web add "dsh-medicine@${DSH_MEDICINE_VERSION}" \
        && rm -rf /opt/dsh-plugins/medrouter-skills; \
    else \
        DSH_HOME=/opt/dsh-seed dsh plugin --profile web add /opt/dsh-plugins/medrouter-skills \
        && DSH_HOME=/opt/dsh-seed dsh plugin --profile web add "@deepseek-ai/dsh-skill-office@${DSH_SKILL_OFFICE_VERSION}"; \
    fi

COPY overlay.yml /opt/dsh/overlay.yml
COPY overlay-chat.yml /opt/dsh/overlay-chat.yml
COPY workspace-AGENTS.md /opt/dsh/workspace-AGENTS.md
COPY entrypoint.sh /usr/local/bin/dsh-entrypoint.sh
RUN chmod +x /usr/local/bin/dsh-entrypoint.sh

EXPOSE 3080
ENV DSH_VARIANT=${DSH_VARIANT}
# dsh-medicine 的 compute-env-setup 技能用 micromamba 为 boltz/chai1 等重工具
# 按需建独立 conda 环境；root prefix 放数据卷，pod 重建不丢环境。
ENV MAMBA_ROOT_PREFIX=/data/mamba
ENTRYPOINT ["/usr/local/bin/dsh-entrypoint.sh"]
