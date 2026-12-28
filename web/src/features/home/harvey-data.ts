import type { ModelFilterState } from '@/features/models/filters'
import type { ModelSummary } from '@/features/models/types'

export type Lang = 'zh' | 'en'

export function homeAssetUrl(filename: string): string {
  const base =
    (import.meta as { env?: { BASE_URL?: string } }).env?.BASE_URL ?? '/'
  const normalized = base.endsWith('/') ? base : `${base}/`
  return `${normalized}images/home/${filename}`
}

export interface SolutionField {
  id: string
  index: string
  title: Record<Lang, string>
  metric: Record<Lang, string>
  note: Record<Lang, string>
  detail: Record<Lang, string>
  workflowTitle: Record<Lang, string>
  badge: string
  steps: {
    idx: string
    name: Record<Lang, string>
    status: Record<Lang, string>
    desc: Record<Lang, string>
  }[]
  footerNote: Record<Lang, string>
  filters: ModelFilterState
}

export const SOLUTION_FIELDS: SolutionField[] = [
  {
    id: 'pathology',
    index: '01',
    title: { zh: '数字病理', en: 'Digital Pathology' },
    metric: { zh: '33 个模型', en: '33 models' },
    note: {
      zh: 'WSI 切片分类、病灶检测与细胞分割。',
      en: 'WSI slide classification, lesion detection & cell segmentation.',
    },
    detail: {
      zh: 'WSI 全视野切片分类、病灶检测与细胞分割。内置 33 个经过目录核验的病理模型与专用推理后端，支持一键关联兼容数据集与 GPU 卡数配置。',
      en: 'Whole-slide image classification, lesion detection, and cell segmentation backed by 33 verified pathology models, curated datasets, and reproducible GPU profiles.',
    },
    workflowTitle: {
      zh: '数字病理 · WSI 切片分析与部署栈',
      en: 'Digital Pathology · WSI Analysis & Deployment Stack',
    },
    badge: '33 MODELS',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: '病理基础模型选型', en: 'Pathology Foundation Selection' },
        status: { zh: '已核验', en: 'Verified' },
        desc: {
          zh: '从 33 个目录模型筛选 WSI 分类、病灶检测与细胞分割权重，核验授权与证据等级。',
          en: 'Select verified WSI classification and cell segmentation weights with full license and evidence metadata.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: '数据集与切片标准对齐', en: 'Dataset & Slide Alignment' },
        status: { zh: '合规可追溯', en: 'Traceable' },
        desc: {
          zh: '关联规范化病理标注数据集，审查去标识化协议与记录规模边界。',
          en: 'Bind standardized pathology cohorts with explicit de-identification and licensing boundaries.',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: '专用推理后端部署', en: 'Dedicated Runtime Deployment' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '匹配 Custom / SGLang 推理引擎与单副本 GPU 加速器配额，一键复现运行配置。',
          en: 'Match Custom or SGLang runtime engines and per-replica GPU quotas for reproducible deployment.',
        },
      },
    ],
    footerNote: {
      zh: 'Custom 专用后端 · 13 个分割/影像运行配置就绪',
      en: 'Custom backend · 13 segmentation & imaging runtime profiles ready',
    },
    filters: { department: ['病理'], modality: ['病理WSI'] },
  },
  {
    id: 'imaging',
    index: '02',
    title: { zh: '医学影像与放射', en: 'Medical Imaging & Radiology' },
    metric: { zh: '13 影像 · 7 放射', en: '13 imaging · 7 rad' },
    note: {
      zh: 'CT、MRI、超声与 X 线的分割、检测和报告辅助。',
      en: 'CT, MRI, ultrasound & X-ray segmentation, detection and reporting.',
    },
    detail: {
      zh: '覆盖 CT、MRI、超声与 X 线多模态影像，提供病灶定位、器官分割与结构化放射报告辅助模型及兼容推理配置。',
      en: 'Multi-modal CT, MRI, ultrasound, and X-ray models for lesion localization, organ segmentation, and structured radiology reporting.',
    },
    workflowTitle: {
      zh: '医学影像 · 多模态分割与报告辅助栈',
      en: 'Medical Imaging · Multimodal Segmentation & Reporting Stack',
    },
    badge: '20 MODELS',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: 'DICOM 影像模型筛选', en: 'DICOM Model Screening' },
        status: { zh: '已核验', en: 'Verified' },
        desc: {
          zh: '按肺部、神经、腹部等科室与模态筛选经过临床评估的检测与分割模型。',
          en: 'Filter detection and segmentation models by department, modality, and clinical evidence level.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: '多中心影像基准评测', en: 'Multi-center Benchmark Review' },
        status: { zh: '合规可追溯', en: 'Traceable' },
        desc: {
          zh: '对比开源授权、适用范围与去标识影像数据集，明确临床边界。',
          en: 'Inspect licenses, usage boundaries, and de-identified radiology cohorts before deployment.',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: '单副本 GPU 推理部署', en: 'Single-Replica GPU Serving' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '通过 Studio 加载预验证的 Custom 或 SGLang 影像推理容器。',
          en: 'Launch pre-validated Custom or SGLang imaging inference profiles directly in Studio.',
        },
      },
    ],
    footerNote: {
      zh: '覆盖 13 个影像模型与 7 个放射专项配置',
      en: '13 imaging models & 7 radiology profiles verified',
    },
    filters: { department: ['影像', '呼吸'], task: ['检测', '分割'] },
  },
  {
    id: 'clinical',
    index: '03',
    title: { zh: '临床与病历', en: 'Clinical & Medical Records' },
    metric: { zh: '9 个病历文本模型', en: '9 EMR models' },
    note: {
      zh: '多轮问诊、临床推理与 EMR 文本理解。',
      en: 'Multi-turn triage, clinical reasoning & EMR text understanding.',
    },
    detail: {
      zh: '支持多轮问诊、鉴别诊断推理、病历质控与实体抽取，提供 128K 长上下文医疗大模型及 vLLM / SGLang 生产级部署配置。',
      en: 'Supports multi-turn clinical interviews, differential diagnosis, EMR quality review, and NER with 128K context models on vLLM and SGLang.',
    },
    workflowTitle: {
      zh: '临床与病历 · 长上下文问诊与 EMR 推理栈',
      en: 'Clinical & EMR · Long-Context Triage & Reasoning Stack',
    },
    badge: '9 MODELS',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: '临床大模型与证据审查', en: 'Clinical LLM & Evidence Check' },
        status: { zh: 'L0-L3 标注', en: 'L0-L3 Rated' },
        desc: {
          zh: '对比 Baichuan-M2-32B 等医疗语言模型的上下文窗口、量化精度与证据等级。',
          en: 'Compare context length, quantization, and evidence levels across clinical language models.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: '病历脱敏与问答评测', en: 'EMR Privacy & QA Evaluation' },
        status: { zh: '合规可追溯', en: 'Traceable' },
        desc: {
          zh: '结合医学问答与临床考试基准数据集验证鉴别诊断安全性。',
          en: 'Validate diagnostic safety against open medical QA and clinical exam benchmarks.',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: 'vLLM 高吞吐 API 服务', en: 'High-Throughput vLLM API' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '一键拉起 bf16 / FP8 推理实例并直连 MedRouter Chat 工作台。',
          en: 'Start bf16/FP8 serving instances and connect directly to MedRouter Chat.',
        },
      },
    ],
    footerNote: {
      zh: 'vLLM 推理引擎 · 7 个大模型生产配置就绪',
      en: 'vLLM engine · 7 LLM production runtime profiles ready',
    },
    filters: { modality: ['EMR文本'], task: ['分类', '检测(NER)'] },
  },
  {
    id: 'drug',
    index: '04',
    title: { zh: '药物研发', en: 'Drug Discovery' },
    metric: { zh: '7 个药学模型', en: '7 pharma models' },
    note: {
      zh: '分子活性、化合物性质与靶点发现。',
      en: 'Molecular activity, ADMET properties & target discovery.',
    },
    detail: {
      zh: '围绕小分子活性预测、ADMET 性质评估与虚拟筛选，关联 ChEMBL 等 240 万级化合物记录数据集，加速早期研发筛选。',
      en: 'Accelerated molecular activity prediction, ADMET profiling, and virtual screening paired with ChEMBL and curated bioassay records.',
    },
    workflowTitle: {
      zh: '药物研发 · 分子筛选与 ADMET 评估栈',
      en: 'Drug Discovery · Molecular Screening & ADMET Stack',
    },
    badge: '7 MODELS',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: '分子性质与筛选模型', en: 'Molecular Screening Models' },
        status: { zh: '已核验', en: 'Verified' },
        desc: {
          zh: '快速定位虚拟筛选、结合亲和力与毒性预测模型及兼容版本。',
          en: 'Discover virtual screening, binding affinity, and toxicity prediction models.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: 'ChEMBL 化合物数据集对齐', en: 'ChEMBL Cohort Alignment' },
        status: { zh: 'CC-BY-SA-4.0', en: 'CC-BY-SA-4.0' },
        desc: {
          zh: '接入 18 GiB / 2,400,000 条生物活性记录，授权条款清晰可查。',
          en: 'Connect 18 GiB / 2.4M bioactivity records with transparent licensing terms.',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: '批量推理与实验复现', en: 'Batch Inference & Repro' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '按标准算力配置执行化合物库高通量打分。',
          en: 'Run reproducible high-throughput compound scoring with pinned runtime profiles.',
        },
      },
    ],
    footerNote: {
      zh: '关联 ChEMBL 240 万条活性记录与 7 个药学模型',
      en: 'Linked to 2.4M ChEMBL records & 7 pharma models',
    },
    filters: { department: ['药学'], task: ['药物虚拟筛选'] },
  },
  {
    id: 'genomics',
    index: '05',
    title: { zh: '基因组与蛋白', en: 'Genomics & Proteomics' },
    metric: { zh: '2 个基因组模型', en: '2 genomics models' },
    note: {
      zh: '蛋白结构预测、变异致病性与单细胞图谱。',
      en: 'Protein structure prediction, variant pathogenicity & single-cell atlases.',
    },
    detail: {
      zh: '打通 AlphaFold DB（30 TiB）、Human Cell Atlas（2.0 TiB）与 PDB mmCIF（120 GiB）超大规模生命科学数据集与结构预测运行环境。',
      en: 'Connects AlphaFold DB (30 TiB), Human Cell Atlas (2.0 TiB), and PDB mmCIF (120 GiB) with structure prediction and genomic runtimes.',
    },
    workflowTitle: {
      zh: '基因组与蛋白 · 结构预测与单细胞图谱栈',
      en: 'Genomics & Proteomics · Structure & Single-Cell Stack',
    },
    badge: '32+ TiB DATA',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: '蛋白与基因组基础模型', en: 'Protein & Genomic Models' },
        status: { zh: '已核验', en: 'Verified' },
        desc: {
          zh: '支持蛋白结构预测与变异致病性评估，提供完整依赖与权重溯源。',
          en: 'Run structure prediction and variant pathogenicity models with verified weights.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: 'TiB 级开放科学图谱', en: 'TiB-Scale Open Atlases' },
        status: { zh: 'CC-BY-4.0', en: 'CC-BY-4.0' },
        desc: {
          zh: '涵盖 alphafold-db（3 亿条）与 human-cell-atlas（4,000 万条）记录。',
          en: 'Includes alphafold-db (300M records) and human-cell-atlas (40M records).',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: '专用结构预测算力后端', en: 'Dedicated Structure Compute' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '明确单实例显存与并行策略，避免科研环境配置漂移。',
          en: 'Explicit VRAM and parallelism specs prevent research environment drift.',
        },
      },
    ],
    footerNote: {
      zh: '覆盖 alphafold-db · human-cell-atlas · pdb-mmcif',
      en: 'Covers alphafold-db · human-cell-atlas · pdb-mmcif',
    },
    filters: {},
  },
  {
    id: 'benchmarks',
    index: '06',
    title: { zh: '评测与基准', en: 'Evaluation & Benchmarks' },
    metric: { zh: '开放数据集', en: 'Open datasets' },
    note: {
      zh: '医学问答、临床考试与安全基准数据集。',
      en: 'Medical QA, clinical licensing exams & safety benchmarks.',
    },
    detail: {
      zh: '系统汇总医学问答、临床执业考试与安全评测基准，配合证据等级 L0–L3 标准，让团队在上线前完成透明、可复现的横向对比。',
      en: 'Structured medical QA, licensing exam, and safety benchmark datasets paired with L0–L3 evidence grading for reproducible pre-deployment review.',
    },
    workflowTitle: {
      zh: '评测与基准 · 可复现证据分级体系',
      en: 'Evaluation & Benchmarks · Reproducible Evidence Grading',
    },
    badge: 'L0–L3',
    steps: [
      {
        idx: 'STEP 01',
        name: { zh: '基准数据集与授权审查', en: 'Benchmark & License Audit' },
        status: { zh: '开放可查', en: 'Open Audit' },
        desc: {
          zh: '统一呈现样本量、任务类型、获取方式与使用边界。',
          en: 'Unified visibility into sample sizes, task types, access modes, and boundaries.',
        },
      },
      {
        idx: 'STEP 02',
        name: { zh: '证据等级 L0–L3 核验', en: 'L0–L3 Evidence Grading' },
        status: { zh: '透明标注', en: 'Transparent' },
        desc: {
          zh: '对未提供完整证据等级的条目明确标注，避免黑盒选型。',
          en: 'Explicitly marks unverified entries alongside graded models for transparent selection.',
        },
      },
      {
        idx: 'STEP 03',
        name: { zh: '跨模型横向推理验证', en: 'Cross-Model Inference Eval' },
        status: { zh: '可运行配置', en: 'Runnable' },
        desc: {
          zh: '在相同推理引擎与量化配置下完成公平对照评估。',
          en: 'Compare candidate models under identical runtime engines and quantization.',
        },
      },
    ],
    footerNote: {
      zh: '24 个规范化数据集 · 覆盖评测与安全基准',
      en: '24 curated datasets · spanning QA & clinical safety',
    },
    filters: {},
  },
]

export interface ComputeEngineInfo {
  id: string
  name: string
  role: Record<Lang, string>
  count: Record<Lang, string>
  headline: Record<Lang, string>
}

export const COMPUTE_ENGINES: ComputeEngineInfo[] = [
  {
    id: 'vllm',
    name: 'vLLM',
    role: { zh: '大模型推理引擎', en: 'LLM serving engine' },
    count: { zh: '7 个配置', en: '7 profiles' },
    headline: {
      zh: '每个模型对应的推理引擎、并行方式与单副本所需加速器数量，一目了然。',
      en: 'Inference engine, parallelism strategy, and per-replica accelerator requirements — transparent for every model.',
    },
  },
  {
    id: 'sglang',
    name: 'SGLang',
    role: {
      zh: '多模态与 MoE 模型推理运行时',
      en: 'Multimodal & MoE runtime',
    },
    count: { zh: '7 个配置', en: '7 profiles' },
    headline: {
      zh: '面向视觉-语言与混合专家医疗模型的高吞吐结构化推理运行时配置。',
      en: 'High-throughput structured serving profiles for multimodal vision-language and MoE medical models.',
    },
  },
  {
    id: 'tei',
    name: 'TEI',
    role: {
      zh: '文本嵌入与分类模型，轻量部署',
      en: 'Lightweight embeddings & classification',
    },
    count: { zh: '5 个配置', en: '5 profiles' },
    headline: {
      zh: '面向医学文献检索、病历向量化与轻量分类任务的低延迟嵌入运行时。',
      en: 'Low-latency embedding runtimes for biomedical retrieval, EMR indexing, and lightweight classification.',
    },
  },
  {
    id: 'custom',
    name: 'Custom',
    role: {
      zh: '专用后端：分割、结构预测、影像',
      en: 'Dedicated: segmentation, structure, imaging',
    },
    count: { zh: '13 个配置', en: '13 profiles' },
    headline: {
      zh: '针对数字病理切片、3D 医学影像分割与蛋白结构预测封装的可复现专用容器。',
      en: 'Reproducible dedicated containers tailored for WSI pathology, 3D imaging segmentation, and protein folding.',
    },
  },
]

export interface EvidenceBreakdown {
  total: number
  l1: number
  l0: number
  l2: number
  l3: number
  unprovided: number
}

export function computeEvidenceBreakdown(
  models: ModelSummary[]
): EvidenceBreakdown {
  if (models.length === 0) {
    return { total: 55, l1: 19, l0: 8, l2: 1, l3: 1, unprovided: 26 }
  }
  let l0 = 0
  let l1 = 0
  let l2 = 0
  let l3 = 0
  let unprovided = 0
  for (const model of models) {
    const ev = (model.evidence ?? '').trim().toUpperCase()
    if (ev === 'L0') l0++
    else if (ev === 'L1') l1++
    else if (ev === 'L2') l2++
    else if (ev === 'L3' || ev === 'L4') l3++
    else unprovided++
  }
  return { total: models.length, l1, l0, l2, l3, unprovided }
}

export const FALLBACK_DATASETS = [
  {
    name: 'alphafold-db',
    size: '30 TiB',
    records: { zh: '300,000,000 条', en: '300M records' },
    license: 'CC-BY-4.0',
    pct: 92,
  },
  {
    name: 'human-cell-atlas',
    size: '2.0 TiB',
    records: { zh: '40,000,000 条', en: '40M records' },
    license: 'CC-BY-4.0',
    pct: 72,
  },
  {
    name: 'pdb-mmcif',
    size: '120 GiB',
    records: { zh: '225,000 条', en: '225K records' },
    license: 'CC0-1.0',
    pct: 52,
  },
  {
    name: 'chembl',
    size: '18 GiB',
    records: { zh: '2,400,000 条', en: '2.4M records' },
    license: 'CC-BY-SA-4.0',
    pct: 38,
  },
]
