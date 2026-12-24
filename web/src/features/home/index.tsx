import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  BookOpen,
  Cpu,
  Database,
  Layers,
  Play,
  Stethoscope,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { datasetListQueryOptions } from '@/features/datasets/queries'
import {
  modelDetailQueryOptions,
  modelListQueryOptions,
} from '@/features/models/queries'

import {
  COMPUTE_ENGINES,
  computeEvidenceBreakdown,
  FALLBACK_DATASETS,
  homeAssetUrl,
  SOLUTION_FIELDS,
  type Lang,
} from './harvey-data'
import { HarveyNav } from './harvey-nav'
import { modelsForScene, pickFeaturedModels } from './select'
import './harvey-home.css'

const ECO_ROW_1 = [
  'Baichuan',
  'AlphaFold DB',
  'Human Cell Atlas',
  'ChEMBL',
  'PDB mmCIF',
  'Qwen2',
]

const ECO_ROW_2 = [
  'vLLM',
  'SGLang',
  'TEI',
  'Apache-2.0',
  'CC-BY-4.0',
  'DICOM / WSI',
]

export function HomePage() {
  const { i18n } = useTranslation()
  const lang: Lang = i18n.language.startsWith('zh') ? 'zh' : 'en'

  const modelsQuery = useQuery(modelListQueryOptions)
  const datasetsQuery = useQuery(datasetListQueryOptions)

  const models = modelsQuery.data?.models ?? []
  const datasets = datasetsQuery.data?.datasets ?? []

  const totalModels = modelsQuery.data?.total || models.length || 55
  const totalDatasets = datasetsQuery.data?.total || datasets.length || 24
  const totalProfiles = modelsQuery.data?.profile_total || 32
  const runnableCount = useMemo(() => {
    const count = models.filter((m) => m.runnable).length
    return count > 0 ? count : 10
  }, [models])

  const featuredBase = useMemo(() => {
    const picked = pickFeaturedModels(models, 1)[0]
    if (picked) {
      return {
        id: picked.model,
        name: picked.display_name || picked.model,
        publisher: picked.publisher || 'MedRouter',
        description:
          picked.description ||
          (lang === 'zh'
            ? '面向医学问答、临床推理与多轮问诊。完整标注架构、量化、授权、证据等级与兼容运行配置。'
            : 'Built for medical QA, clinical reasoning, and multi-turn interviews with verified runtime profiles.'),
        architecture: picked.architecture || 'qwen2',
        quantization: picked.quantization || 'bf16',
        version: picked.latest_version || '128K',
        task: picked.task || (lang === 'zh' ? '医学问答' : 'Medical QA'),
        modality: picked.modality || (lang === 'zh' ? '文本' : 'Text'),
        license: picked.license || 'Apache-2.0',
        evidence: picked.evidence || 'L0',
        accelerator: picked.accelerator || '',
        runnable: picked.runnable !== false,
        hasLiveRecord: true,
      }
    }
    return {
      id: 'baichuan-m2-32b',
      name: 'Baichuan-M2-32B',
      publisher: 'Baichuan',
      description:
        lang === 'zh'
          ? '面向医学问答、临床推理与多轮问诊。基于 Qwen2 架构，完整标注授权、证据等级与 vLLM 可运行配置。'
          : 'Built for medical QA, clinical reasoning, and multi-turn consultations on Qwen2 with verified Apache-2.0 licensing and vLLM profiles.',
      architecture: 'qwen2',
      quantization: 'bf16',
      version: '128K',
      task: lang === 'zh' ? '医学问答' : 'Medical QA',
      modality: lang === 'zh' ? '文本' : 'Text',
      license: 'Apache-2.0',
      evidence: 'L0',
      accelerator: '2× H100',
      runnable: true,
      hasLiveRecord: false,
    }
  }, [lang, models])

  const featuredDetailQuery = useQuery({
    ...modelDetailQueryOptions(featuredBase.id),
    enabled: featuredBase.hasLiveRecord,
  })

  const featuredModel = useMemo(() => {
    const detail = featuredDetailQuery.data
    const primaryProfile = detail?.compatible_profiles?.[0]
    const primaryExample = detail?.overview?.examples?.[0]
    const gpuCount = primaryProfile?.gpu_per_pod
    const accelModel = primaryProfile?.accelerator_models?.[0]
    const gpuLabel =
      gpuCount && accelModel
        ? `${gpuCount}× ${accelModel}`
        : featuredBase.accelerator || '2× H100'

    return {
      ...featuredBase,
      context: detail?.latest_ref || featuredBase.version,
      engine: primaryProfile?.engine?.name || 'vLLM',
      profileCount:
        detail?.compatible_profiles?.length ??
        (featuredBase.hasLiveRecord ? 0 : 1),
      gpuLabel,
      exampleTitle:
        primaryExample?.title ||
        (lang === 'zh' ? '多轮问诊与鉴别诊断' : 'Multi-turn Clinical Triage'),
      examplePrompt:
        primaryExample?.prompt ||
        (lang === 'zh'
          ? '“患者主诉反复上腹痛 3 个月，餐后加重。请通过多轮提问补充病史，列出鉴别诊断，并给出下一步检查建议。”'
          : '“Patient reports recurrent epigastric pain for 3 months, worsening postprandially. Gather history via structured follow-up, list differentials, and recommend next diagnostics.”'),
      exampleExpected:
        primaryExample?.expected ||
        (lang === 'zh'
          ? '病史追问清单 · 鉴别诊断分级 · 首选检查路径'
          : 'Intake checklist · Differential tiers · Diagnostic workup'),
    }
  }, [featuredBase, featuredDetailQuery.data, lang])

  const evidence = useMemo(() => computeEvidenceBreakdown(models), [models])

  const [activeSolutionId, setActiveSolutionId] = useState(
    SOLUTION_FIELDS[0].id
  )
  const [activeEngineId, setActiveEngineId] = useState(COMPUTE_ENGINES[0].id)

  const solutionCounts = useMemo(() => {
    const counts: Record<string, number | null> = {}
    for (const field of SOLUTION_FIELDS) {
      const hasFilters = Object.keys(field.filters).length > 0
      if (models.length > 0 && hasFilters) {
        counts[field.id] = modelsForScene(models, field.filters).length
      } else {
        counts[field.id] = null
      }
    }
    return counts
  }, [models])

  const activeSolution =
    SOLUTION_FIELDS.find((s) => s.id === activeSolutionId) ?? SOLUTION_FIELDS[0]
  const activeEngine =
    COMPUTE_ENGINES.find((e) => e.id === activeEngineId) ?? COMPUTE_ENGINES[0]

  const miniModels = useMemo(() => {
    const live = pickFeaturedModels(models, 4)
    if (live.length >= 1) {
      return live.map((m) => ({
        slug: m.model,
        name: m.display_name || m.model,
        meta: [m.architecture, m.quantization, m.modality]
          .filter(Boolean)
          .join(' · '),
        tag: m.evidence
          ? `${m.evidence} · ${m.runnable ? (lang === 'zh' ? '可运行' : 'Runnable') : m.license || 'Verified'}`
          : m.license || 'Verified',
      }))
    }
    return [
      {
        slug: undefined as string | undefined,
        name: 'Baichuan-M2-32B',
        meta: 'qwen2 · bf16 · 128K · vLLM',
        tag: lang === 'zh' ? 'L0 · 可运行' : 'L0 · Runnable',
      },
      {
        slug: undefined as string | undefined,
        name: 'Pathology-WSI-Foundation',
        meta:
          lang === 'zh'
            ? '数字病理 · 切片分类与病灶检测'
            : 'Digital pathology · WSI & lesion detection',
        tag: lang === 'zh' ? '33 模型组' : '33 models',
      },
      {
        slug: undefined as string | undefined,
        name: 'Radiology-CT-Seg-V3',
        meta:
          lang === 'zh'
            ? 'CT/MRI 分割与报告辅助 · Custom'
            : 'CT/MRI segmentation & reporting · Custom',
        tag: lang === 'zh' ? '13 影像' : '13 imaging',
      },
      {
        slug: undefined as string | undefined,
        name: 'Clinical-EMR-Reasoner',
        meta:
          lang === 'zh'
            ? '多轮问诊与病历理解 · SGLang'
            : 'Multi-turn clinical EMR · SGLang',
        tag: lang === 'zh' ? '9 病历模型' : '9 EMR models',
      },
    ]
  }, [lang, models])

  const miniDatasets = useMemo(() => {
    if (datasets.length >= 1) {
      const top = datasets.slice(0, 4)
      const pcts = [92, 72, 52, 38]
      return top.map((d, idx) => ({
        slug: d.dataset,
        name: d.dataset,
        meta: [
          d.size,
          d.record_count
            ? `${d.record_count.toLocaleString()} ${lang === 'zh' ? '条' : 'rows'}`
            : undefined,
          d.license,
        ]
          .filter(Boolean)
          .join(' · '),
        pct: pcts[idx] ?? 40,
      }))
    }
    return FALLBACK_DATASETS.map((d) => ({
      slug: undefined as string | undefined,
      name: d.name,
      meta: `${d.size} · ${d.records[lang]} · ${d.license}`,
      pct: d.pct,
    }))
  }, [datasets, lang])

  const evidenceTotal = Math.max(evidence.total, 1)

  return (
    <div className='hv-scope'>
      <HarveyNav darkTriggerId='compute-dark-start' />

      <main>
        {/* Band 1: Asymmetric Editorial Hero */}
        <section className='hv-hero'>
          <div className='hv-container'>
            <div className='hv-hero-header'>
              <h1 className='hv-hero-title'>
                {lang === 'zh' ? (
                  <>
                    面向医疗与生命科学的
                    <br />
                    <span className='hv-hero-title-latin'>AI</span> 基础设施
                  </>
                ) : (
                  <>
                    <span className='hv-hero-title-latin'>
                      AI Infrastructure for
                      <br />
                      Healthcare &amp; Life Sciences
                    </span>
                  </>
                )}
              </h1>

              <div className='hv-hero-subwrap'>
                <p className='hv-hero-lead'>
                  {lang === 'zh'
                    ? '可运行的医疗模型、经过整理的医学数据集，与适配的算力配置。MedRouter 把三者连接成一条从研究到部署的路径。'
                    : 'Runnable medical models, curated biomedical datasets, and verified compute profiles — unified by MedRouter into a single path from research to deployment.'}
                </p>
                <div className='hv-hero-ctas'>
                  <a href='#solutions' className='hv-btn hv-btn-solid-dark'>
                    {lang === 'zh' ? '探索解决方案' : 'Explore Solutions'}
                  </a>
                  <Link to='/about' className='hv-btn hv-btn-outline-dark'>
                    {lang === 'zh' ? '了解 MedRouter' : 'About MedRouter'}
                  </Link>
                </div>
              </div>
            </div>

            <div className='hv-hero-stage'>
              <img
                src={homeAssetUrl('hero-microscopy.jpg')}
                alt=''
                aria-hidden='true'
                className='hv-stage-bg'
              />

              <div
                className='hv-cmd-shell'
                role='region'
                aria-label={
                  lang === 'zh'
                    ? 'MedRouter Studio 临床评估与部署工作台预览'
                    : 'MedRouter Studio evaluation workspace preview'
                }
              >
                <aside className='hv-cmd-side'>
                  <div className='hv-cmd-brand-row'>
                    <span className='hv-cmd-brand'>MedRouter</span>
                    <span className='hv-cmd-pill'>STUDIO</span>
                  </div>

                  <div className='hv-cmd-nav'>
                    <Link
                      to='/models'
                      className='hv-cmd-nav-item is-active'
                      style={{ textDecoration: 'none' }}
                    >
                      <span className='hv-cmd-nav-left'>
                        <Layers size={14} aria-hidden='true' />
                        {lang === 'zh' ? '模型目录' : 'Models'}
                      </span>
                      <span className='hv-cmd-nav-badge'>{totalModels}</span>
                    </Link>
                    <Link
                      to='/datasets'
                      className='hv-cmd-nav-item'
                      style={{ textDecoration: 'none' }}
                    >
                      <span className='hv-cmd-nav-left'>
                        <Database size={14} aria-hidden='true' />
                        {lang === 'zh' ? '医学数据集' : 'Datasets'}
                      </span>
                      <span className='hv-cmd-nav-badge'>{totalDatasets}</span>
                    </Link>
                    <Link
                      to='/studio'
                      className='hv-cmd-nav-item'
                      style={{ textDecoration: 'none' }}
                    >
                      <span className='hv-cmd-nav-left'>
                        <Cpu size={14} aria-hidden='true' />
                        {lang === 'zh' ? '算力运行配置' : 'Runtime'}
                      </span>
                      <span className='hv-cmd-nav-badge'>{totalProfiles}</span>
                    </Link>
                    <a
                      href='#solutions'
                      className='hv-cmd-nav-item'
                      style={{ textDecoration: 'none' }}
                    >
                      <span className='hv-cmd-nav-left'>
                        <Stethoscope size={14} aria-hidden='true' />
                        {lang === 'zh' ? '临床解决方案' : 'Solutions'}
                      </span>
                      <span className='hv-cmd-nav-badge'>6</span>
                    </a>
                    <a
                      href='#research'
                      className='hv-cmd-nav-item'
                      style={{ textDecoration: 'none' }}
                    >
                      <span className='hv-cmd-nav-left'>
                        <BookOpen size={14} aria-hidden='true' />
                        {lang === 'zh' ? '研究与证据' : 'Evidence'}
                      </span>
                      <span className='hv-cmd-nav-badge'>L0-L3</span>
                    </a>
                  </div>

                  <div className='hv-cmd-divider' />

                  <div>
                    <p
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 10,
                        letterSpacing: '0.08em',
                        color: 'var(--hv-muted-inv)',
                        margin: '0 0 8px',
                      }}
                    >
                      ACTIVE DEPLOYMENT
                    </p>
                    <div className='hv-cmd-runtime-box'>
                      <strong style={{ fontSize: 12, color: 'var(--hv-ivory)' }}>
                        {featuredModel.name}
                      </strong>
                      <span
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 11,
                          color: 'var(--hv-text-inv-sec)',
                        }}
                      >
                        {featuredModel.engine} · {featuredModel.quantization} ·{' '}
                        {featuredModel.context}
                      </span>
                      <span
                        style={{
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: 6,
                          fontSize: 11,
                          color: '#a3e6b9',
                        }}
                      >
                        <span
                          style={{
                            width: 6,
                            height: 6,
                            borderRadius: '999px',
                            backgroundColor: '#16a34a',
                          }}
                        />
                        {lang === 'zh'
                          ? `可运行 · ${featuredModel.gpuLabel}`
                          : `Runnable · ${featuredModel.gpuLabel}`}
                      </span>
                    </div>
                  </div>
                </aside>

                <div className='hv-cmd-main'>
                  <div className='hv-cmd-topbar'>
                    <div>
                      <div
                        style={{
                          fontSize: 16,
                          fontWeight: 600,
                          color: 'var(--hv-ink)',
                        }}
                      >
                        {featuredModel.name} ·{' '}
                        {lang === 'zh'
                          ? '临床评估与部署工作台'
                          : 'Clinical Evaluation & Deployment'}
                      </div>
                      <div
                        style={{
                          fontSize: 12,
                          color: 'var(--hv-muted)',
                          marginTop: 4,
                        }}
                      >
                        {featuredModel.publisher} · {featuredModel.architecture} ·{' '}
                        {featuredModel.license} ·{' '}
                        {lang === 'zh' ? '证据等级' : 'Evidence'}{' '}
                        {featuredModel.evidence}
                      </div>
                    </div>

                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 8,
                        flexShrink: 0,
                      }}
                    >
                      <span
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 11,
                          padding: '5px 10px',
                          borderRadius: 4,
                          backgroundColor: 'var(--hv-stone)',
                          border: '1px solid var(--hv-border)',
                          color: 'var(--hv-ink)',
                        }}
                      >
                        {lang === 'zh'
                          ? `证据等级 ${featuredModel.evidence}`
                          : `Evidence ${featuredModel.evidence}`}
                      </span>
                      <Link
                        to='/studio'
                        className='hv-btn hv-btn-sm hv-btn-solid-dark'
                      >
                        {lang === 'zh'
                          ? '启动 vLLM 实例 →'
                          : 'Launch vLLM →'}
                      </Link>
                    </div>
                  </div>

                  <div className='hv-cmd-grid'>
                    <div
                      style={{
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 14,
                      }}
                    >
                      <div
                        style={{
                          backgroundColor: 'var(--hv-stone)',
                          border: '1px solid var(--hv-border-soft)',
                          borderRadius: 6,
                          padding: 18,
                        }}
                      >
                        <div
                          style={{
                            fontFamily: 'var(--hv-mono)',
                            fontSize: 10,
                            letterSpacing: '0.06em',
                            color: 'var(--hv-muted)',
                            marginBottom: 8,
                          }}
                        >
                          EXAMPLE USECASE · {featuredModel.exampleTitle}
                        </div>
                        <p
                          style={{
                            margin: 0,
                            fontSize: 13,
                            lineHeight: 1.58,
                            color: 'var(--hv-ink)',
                          }}
                        >
                          {featuredModel.examplePrompt}
                        </p>
                      </div>

                      <div
                        style={{
                          backgroundColor: '#ffffff',
                          border: '1px solid var(--hv-border-soft)',
                          borderRadius: 6,
                          padding: 18,
                          flex: 1,
                        }}
                      >
                        <div
                          style={{
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'space-between',
                            marginBottom: 12,
                          }}
                        >
                          <strong style={{ fontSize: 13 }}>
                            {lang === 'zh'
                              ? '结构化问诊与鉴别路径'
                              : 'Structured Triage & Differential Path'}
                          </strong>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontSize: 11,
                              color: 'var(--hv-muted)',
                            }}
                          >
                            vLLM · bf16 · 42 tok/s
                          </span>
                        </div>

                        {[
                          {
                            idx: '01',
                            title:
                              lang === 'zh'
                                ? '病史补充追问'
                                : 'Targeted History Intake',
                            desc:
                              lang === 'zh'
                                ? '疼痛节律（餐后 0.5–1h vs 饥饿痛）、夜间痛、反酸嗳气、NSAIDs 用药史及体重变化。'
                                : 'Pain timing (postprandial vs fasting), nocturnal symptoms, reflux, NSAID exposure, and weight loss.',
                          },
                          {
                            idx: '02',
                            title:
                              lang === 'zh'
                                ? '核心鉴别诊断'
                                : 'Primary Differentials',
                            desc:
                              lang === 'zh'
                                ? '胃溃疡（GU）、十二指肠溃疡（DU）、慢性胆囊炎、功能性消化不良与早期胃部病变。'
                                : 'Gastric ulcer (GU), duodenal ulcer (DU), chronic cholecystitis, functional dyspepsia, early gastric neoplasm.',
                          },
                          {
                            idx: '03',
                            title:
                              lang === 'zh'
                                ? '建议下一步检查'
                                : 'Recommended Workup',
                            desc:
                              lang === 'zh'
                                ? '胃镜（含 Hp 快速尿素酶/活检）、C13 呼气试验、肝胆胰腹部超声及血常规隐血检测。'
                                : 'Upper GI endoscopy with H. pylori biopsy, C13 urea breath test, hepatobiliary ultrasound, CBC & FOBT.',
                          },
                        ].map((step) => (
                          <div
                            key={step.idx}
                            style={{
                              display: 'flex',
                              gap: 10,
                              padding: '10px 0',
                              borderTop: '1px solid var(--hv-border-soft)',
                            }}
                          >
                            <span
                              style={{
                                fontFamily: 'var(--hv-mono)',
                                fontSize: 11,
                                fontWeight: 600,
                                color: 'var(--hv-muted)',
                              }}
                            >
                              {step.idx}
                            </span>
                            <div>
                              <div
                                style={{
                                  fontSize: 12,
                                  fontWeight: 600,
                                  color: 'var(--hv-ink)',
                                }}
                              >
                                {step.title}
                              </div>
                              <div
                                style={{
                                  fontSize: 11,
                                  lineHeight: 1.48,
                                  color: 'var(--hv-muted)',
                                  marginTop: 2,
                                }}
                              >
                                {step.desc}
                              </div>
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>

                    <div
                      style={{
                        backgroundColor: '#ffffff',
                        border: '1px solid var(--hv-border-soft)',
                        borderRadius: 6,
                        padding: 18,
                      }}
                    >
                      <div
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 10,
                          letterSpacing: '0.08em',
                          color: 'var(--hv-muted)',
                          marginBottom: 10,
                        }}
                      >
                        MODEL &amp; RUNTIME SPEC
                      </div>
                      {[
                        [lang === 'zh' ? '架构' : 'Arch', featuredModel.architecture],
                        [
                          lang === 'zh' ? '量化精度' : 'Quant',
                          featuredModel.quantization,
                        ],
                        [
                          lang === 'zh' ? '上下文窗口' : 'Context',
                          featuredModel.context,
                        ],
                        [
                          lang === 'zh' ? '任务模态' : 'Modality',
                          `${featuredModel.task} · ${featuredModel.modality}`,
                        ],
                        [
                          lang === 'zh' ? '开源授权' : 'License',
                          featuredModel.license,
                        ],
                        [
                          lang === 'zh' ? '证据等级' : 'Evidence',
                          featuredModel.evidence,
                        ],
                        [
                          lang === 'zh' ? '推理引擎' : 'Engine',
                          featuredModel.engine,
                        ],
                        [
                          lang === 'zh' ? '部署状态' : 'Status',
                          featuredModel.runnable
                            ? lang === 'zh'
                              ? '可运行 · API'
                              : 'Runnable · API'
                            : 'Catalog',
                        ],
                      ].map(([k, v]) => (
                        <div
                          key={k}
                          style={{
                            display: 'flex',
                            justifyContent: 'space-between',
                            alignItems: 'center',
                            padding: '8px 0',
                            borderBottom: '1px solid var(--hv-border-soft)',
                            fontSize: 12,
                          }}
                        >
                          <span style={{ color: 'var(--hv-muted)' }}>{k}</span>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontWeight: 500,
                              color: 'var(--hv-ink)',
                            }}
                          >
                            {v}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Band 2: Ecosystem Strip */}
        <section className='hv-eco'>
          <div className='hv-container'>
            <h2 className='hv-eco-heading'>
              {lang === 'zh'
                ? '连接开放医疗模型、权威生物数据集与生产级推理栈'
                : 'Connecting Open Medical Models, Curated Biomedical Datasets & Production Runtimes'}
            </h2>
            <div className='hv-eco-grid' style={{ marginBottom: 22 }}>
              {ECO_ROW_1.map((mark) => (
                <span key={mark} className='hv-eco-mark-serif'>
                  {mark}
                </span>
              ))}
            </div>
            <div className='hv-eco-grid'>
              {ECO_ROW_2.map((mark) => (
                <span key={mark} className='hv-eco-mark-sans'>
                  {mark}
                </span>
              ))}
            </div>
          </div>
        </section>

        {/* Band 3: Model. Data. Compute. Dual Split */}
        <section className='hv-split'>
          <div className='hv-container'>
            <div className='hv-section-center'>
              <h2 className='hv-display-serif'>Model. Data. Compute.</h2>
              <p className='hv-section-lead'>
                {lang === 'zh'
                  ? '统一汇聚医疗模型、医学数据集与算力配置，提供可核验的兼容性信息，支持从研究评估到生产部署的全流程决策。'
                  : 'Unifying medical models, biomedical datasets, and verified compute compatibility into one reproducible catalog.'}
              </p>
            </div>

            <div className='hv-dual-row'>
              {/* Left Card: Clinical & Models */}
              <div
                className='hv-dual-card'
                style={{ backgroundColor: 'var(--hv-casal)' }}
              >
                <img
                  src={homeAssetUrl('clinical-imaging.jpg')}
                  alt=''
                  aria-hidden='true'
                  className='hv-stage-bg'
                />
                <div className='hv-dual-card-content'>
                  <h3 className='hv-dual-card-title'>
                    {lang === 'zh'
                      ? '面向临床与医疗模型选型'
                      : 'For Clinical & Medical Model Selection'}
                  </h3>
                  <p className='hv-dual-card-desc'>
                    {lang === 'zh'
                      ? `${totalModels} 个可运行医疗模型，完整标注架构、量化、证据等级、开源授权与兼容推理引擎。`
                      : `${totalModels} verified medical models with complete architecture, quantization, evidence level, licensing, and runtime specs.`}
                  </p>
                  <Link
                    to='/models'
                    className='hv-btn hv-btn-sm hv-btn-outline-light'
                  >
                    {lang === 'zh'
                      ? `浏览 ${totalModels} 个医疗模型`
                      : `Explore ${totalModels} Models`}
                  </Link>
                </div>

                <div className='hv-dual-mock-wrap'>
                  <div className='hv-dual-mock'>
                    <div
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 10,
                        letterSpacing: '0.06em',
                        color: 'var(--hv-muted)',
                      }}
                    >
                      MODEL DIRECTORY · {totalModels} VERIFIED ENTRIES
                    </div>
                    {miniModels.map((item) => {
                      const rowStyle = {
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        gap: 12,
                        padding: '10px 12px',
                        borderRadius: 4,
                        backgroundColor: '#ffffff',
                        border: '1px solid var(--hv-border-soft)',
                      }
                      const inner = (
                        <>
                          <div style={{ minWidth: 0 }}>
                            <div
                              style={{
                                fontSize: 13,
                                fontWeight: 600,
                                color: 'var(--hv-ink)',
                                overflow: 'hidden',
                                textOverflow: 'ellipsis',
                                whiteSpace: 'nowrap',
                              }}
                            >
                              {item.name}
                            </div>
                            <div
                              style={{
                                fontFamily: 'var(--hv-mono)',
                                fontSize: 11,
                                color: 'var(--hv-muted)',
                                marginTop: 2,
                              }}
                            >
                              {item.meta}
                            </div>
                          </div>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontSize: 10,
                              padding: '3px 8px',
                              borderRadius: 4,
                              backgroundColor: 'var(--hv-stone)',
                              color: 'var(--hv-ink)',
                              whiteSpace: 'nowrap',
                            }}
                          >
                            {item.tag}
                          </span>
                        </>
                      )
                      return item.slug ? (
                        <Link
                          key={item.name}
                          to='/models/$name'
                          params={{ name: item.slug }}
                          className='hv-mini-link-row'
                          style={rowStyle}
                        >
                          {inner}
                        </Link>
                      ) : (
                        <Link
                          key={item.name}
                          to='/models'
                          className='hv-mini-link-row'
                          style={rowStyle}
                        >
                          {inner}
                        </Link>
                      )
                    })}
                  </div>
                </div>
              </div>

              {/* Right Card: Life Sciences & Datasets */}
              <div
                className='hv-dual-card'
                style={{ backgroundColor: 'var(--hv-bronze)' }}
              >
                <img
                  src={homeAssetUrl('molecular-science.jpg')}
                  alt=''
                  aria-hidden='true'
                  className='hv-stage-bg'
                />
                <div className='hv-dual-card-content'>
                  <h3 className='hv-dual-card-title'>
                    {lang === 'zh'
                      ? '面向生命科学与数据溯源'
                      : 'For Life Sciences & Data Provenance'}
                  </h3>
                  <p className='hv-dual-card-desc'>
                    {lang === 'zh'
                      ? `${totalDatasets} 个经过规范化整理的医学数据集，清晰记录格式、规模、记录量、授权条款与去标识方式。`
                      : `${totalDatasets} curated biomedical datasets documenting format, scale, record counts, licensing, and de-identification boundaries.`}
                  </p>
                  <Link
                    to='/datasets'
                    className='hv-btn hv-btn-sm hv-btn-outline-light'
                  >
                    {lang === 'zh'
                      ? `浏览 ${totalDatasets} 个医学数据集`
                      : `Explore ${totalDatasets} Datasets`}
                  </Link>
                </div>

                <div className='hv-dual-mock-wrap'>
                  <div className='hv-dual-mock'>
                    <div
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 10,
                        letterSpacing: '0.06em',
                        color: 'var(--hv-muted)',
                      }}
                    >
                      DATASET SCALE &amp; LICENSING · {totalDatasets} DATASETS
                    </div>
                    {miniDatasets.map((d) => {
                      const rowStyle = {
                        padding: '8px 6px',
                        borderRadius: 4,
                        borderBottom: '1px solid var(--hv-border-soft)',
                        display: 'flex',
                        flexDirection: 'column' as const,
                        gap: 6,
                        textDecoration: 'none',
                        color: 'inherit',
                      }
                      const inner = (
                        <>
                          <div
                            style={{
                              display: 'flex',
                              justifyContent: 'space-between',
                              alignItems: 'center',
                              gap: 8,
                            }}
                          >
                            <span
                              style={{
                                fontFamily: 'var(--hv-mono)',
                                fontSize: 13,
                                fontWeight: 600,
                                color: 'var(--hv-ink)',
                              }}
                            >
                              {d.name}
                            </span>
                            <span
                              style={{
                                fontFamily: 'var(--hv-mono)',
                                fontSize: 11,
                                color: 'var(--hv-muted)',
                              }}
                            >
                              {d.meta}
                            </span>
                          </div>
                          <div
                            style={{
                              height: 5,
                              borderRadius: 2,
                              backgroundColor: 'var(--hv-surface)',
                              overflow: 'hidden',
                            }}
                          >
                            <div
                              style={{
                                width: `${d.pct}%`,
                                height: '100%',
                                backgroundColor: 'var(--hv-ink)',
                              }}
                            />
                          </div>
                        </>
                      )
                      return d.slug ? (
                        <Link
                          key={d.name}
                          to='/datasets/$name'
                          params={{ name: d.slug }}
                          style={rowStyle}
                        >
                          {inner}
                        </Link>
                      ) : (
                        <Link
                          key={d.name}
                          to='/datasets'
                          style={rowStyle}
                        >
                          {inner}
                        </Link>
                      )
                    })}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Band 4: Featured Showcase — Intelligence for Healthcare */}
        <section className='hv-featured'>
          <div className='hv-container'>
            <div className='hv-section-center'>
              <span className='hv-micro-badge'>FEATURED MODEL</span>
              <h2 className='hv-display-serif'>Intelligence for Healthcare</h2>
              <p className='hv-section-lead' style={{ color: 'var(--hv-ink-body)' }}>
                {lang === 'zh'
                  ? '面向医疗场景的模型目录，覆盖架构、量化、授权、证据等级与运行配置，帮助团队快速完成模型评估与部署选型。'
                  : 'A structured medical model catalog covering architecture, quantization, licensing, evidence grading, and runnable profiles.'}
              </p>
              <Link to='/models' className='hv-btn hv-btn-solid-dark'>
                {lang === 'zh'
                  ? `查看全部 ${totalModels} 个模型`
                  : `Browse All ${totalModels} Models`}
              </Link>
            </div>

            <div className='hv-featured-stage'>
              <img
                src={homeAssetUrl('lab-optics.jpg')}
                alt=''
                aria-hidden='true'
                className='hv-stage-bg'
              />

              {/* Main Dark-Header Card */}
              <div className='hv-float-card'>
                <div
                  style={{
                    backgroundColor: 'var(--hv-ink)',
                    color: 'var(--hv-ivory)',
                    padding: '22px 28px',
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    gap: 16,
                  }}
                >
                  <div>
                    <div
                      style={{
                        fontFamily: 'var(--hv-serif)',
                        fontSize: 28,
                        lineHeight: 1.1,
                      }}
                    >
                      {featuredModel.name}
                    </div>
                    <div
                      style={{
                        fontSize: 13,
                        color: 'var(--hv-text-inv-sec)',
                        marginTop: 4,
                      }}
                    >
                      {featuredModel.publisher} · {featuredModel.context}{' '}
                      {lang === 'zh' ? '上下文 · 中英双语' : 'Context · Bilingual'}
                    </div>
                  </div>
                  <span
                    style={{
                      fontFamily: 'var(--hv-mono)',
                      fontSize: 11,
                      padding: '5px 11px',
                      borderRadius: 4,
                      backgroundColor: '#262420',
                      border: '1px solid #3e3b35',
                      color: 'var(--hv-ivory)',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {featuredModel.architecture} / {featuredModel.quantization} / API
                  </span>
                </div>

                <div
                  style={{
                    padding: '24px 28px',
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 18,
                    flex: 1,
                  }}
                >
                  <p
                    style={{
                      margin: 0,
                      fontSize: 14,
                      lineHeight: 1.58,
                      color: 'var(--hv-ink-body)',
                    }}
                  >
                    {featuredModel.description}
                  </p>

                  <div className='hv-spec-grid-3'>
                    {[
                      [lang === 'zh' ? '架构' : 'Arch', featuredModel.architecture],
                      [lang === 'zh' ? '量化' : 'Quant', featuredModel.quantization],
                      [lang === 'zh' ? '上下文' : 'Context', featuredModel.context],
                      [lang === 'zh' ? '任务' : 'Task', featuredModel.task],
                      [lang === 'zh' ? '模态' : 'Modality', featuredModel.modality],
                      [lang === 'zh' ? '授权' : 'License', featuredModel.license],
                      [lang === 'zh' ? '证据等级' : 'Evidence', featuredModel.evidence],
                      [lang === 'zh' ? '运行配置' : 'Runtime', featuredModel.engine],
                      [
                        lang === 'zh' ? '可运行' : 'Runnable',
                        featuredModel.runnable
                          ? lang === 'zh'
                            ? '是'
                            : 'Yes'
                          : lang === 'zh'
                            ? '目录'
                            : 'No',
                      ],
                    ].map(([k, v]) => (
                      <div key={k} className='hv-spec-cell'>
                        <span style={{ fontSize: 11, color: 'var(--hv-muted)' }}>
                          {k}
                        </span>
                        <span
                          style={{
                            fontFamily: 'var(--hv-mono)',
                            fontSize: 14,
                            fontWeight: 500,
                            color: 'var(--hv-ink)',
                          }}
                        >
                          {v}
                        </span>
                      </div>
                    ))}
                  </div>

                  <div
                    style={{
                      marginTop: 'auto',
                      paddingTop: 14,
                      borderTop: '1px solid var(--hv-border-soft)',
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      fontSize: 12,
                    }}
                  >
                    <span style={{ color: 'var(--hv-muted)' }}>
                      {lang === 'zh'
                        ? '已通过 MedRouter 目录兼容性核验'
                        : 'Verified in MedRouter catalog'}
                    </span>
                    {featuredModel.hasLiveRecord ? (
                      <Link
                        to='/models/$name'
                        params={{ name: featuredModel.id }}
                        style={{
                          fontWeight: 500,
                          color: 'var(--hv-ink)',
                          textDecoration: 'none',
                        }}
                      >
                        {lang === 'zh' ? '查看模型详情与运行配置 →' : 'View model & runtimes →'}
                      </Link>
                    ) : (
                      <Link
                        to='/models'
                        style={{
                          fontWeight: 500,
                          color: 'var(--hv-ink)',
                          textDecoration: 'none',
                        }}
                      >
                        {lang === 'zh' ? '查看可运行配置 →' : 'View runtimes →'}
                      </Link>
                    )}
                  </div>
                </div>
              </div>

              {/* Right Floating Cards */}
              <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
                <div className='hv-float-card' style={{ flex: 1 }}>
                  <div
                    style={{
                      backgroundColor: 'var(--hv-charcoal)',
                      color: 'var(--hv-ivory)',
                      padding: '12px 18px',
                      display: 'flex',
                      justifyContent: 'space-between',
                      fontSize: 11,
                    }}
                  >
                    <span
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        letterSpacing: '0.08em',
                        color: 'var(--hv-text-inv-sec)',
                      }}
                    >
                      EXAMPLE USECASE
                    </span>
                    <span>{lang === 'zh' ? '多轮问诊' : 'Triage'}</span>
                  </div>
                  <div
                    style={{
                      padding: 18,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 10,
                      flex: 1,
                    }}
                  >
                    <strong style={{ fontSize: 14 }}>
                      {featuredModel.exampleTitle}
                    </strong>
                    <p
                      style={{
                        margin: 0,
                        fontSize: 13,
                        lineHeight: 1.55,
                        color: 'var(--hv-ink-body)',
                      }}
                    >
                      {featuredModel.examplePrompt}
                    </p>
                    <div
                      style={{
                        marginTop: 'auto',
                        paddingTop: 12,
                        borderTop: '1px solid var(--hv-border-soft)',
                      }}
                    >
                      <div
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 10,
                          letterSpacing: '0.06em',
                          color: 'var(--hv-muted)',
                          marginBottom: 4,
                        }}
                      >
                        STRUCTURED OUTPUT
                      </div>
                      <div style={{ fontSize: 12, fontWeight: 500 }}>
                        {featuredModel.exampleExpected}
                      </div>
                    </div>
                  </div>
                </div>

                <div className='hv-float-card'>
                  <div
                    style={{
                      backgroundColor: 'var(--hv-charcoal)',
                      color: 'var(--hv-ivory)',
                      padding: '12px 18px',
                      display: 'flex',
                      justifyContent: 'space-between',
                      fontFamily: 'var(--hv-mono)',
                      fontSize: 10,
                      letterSpacing: '0.08em',
                    }}
                  >
                    <span style={{ color: 'var(--hv-text-inv-sec)' }}>
                      COMPATIBLE RUNTIME
                    </span>
                    <span style={{ color: '#a3e6b9' }}>
                      {totalProfiles} PROFILES
                    </span>
                  </div>
                  <div style={{ padding: '14px 18px' }}>
                    {COMPUTE_ENGINES.slice(0, 3).map((eng) => (
                      <div
                        key={eng.id}
                        style={{
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          padding: '8px 0',
                          borderBottom: '1px solid var(--hv-border-soft)',
                          fontSize: 12,
                        }}
                      >
                        <div style={{ display: 'flex', gap: 10 }}>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontWeight: 600,
                            }}
                          >
                            {eng.name}
                          </span>
                          <span style={{ color: 'var(--hv-muted)' }}>
                            {eng.role[lang]}
                          </span>
                        </div>
                        <span
                          style={{
                            fontFamily: 'var(--hv-mono)',
                            fontSize: 11,
                            color: 'var(--hv-ink-body)',
                          }}
                        >
                          {eng.count[lang]}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Band 5: Solutions Interactive Accordion */}
        <section className='hv-solutions' id='solutions'>
          <div className='hv-container'>
            <div className='hv-band-head'>
              <div style={{ maxWidth: 620 }}>
                <h2 className='hv-heading-sans'>
                  {lang === 'zh'
                    ? '面向六大临床与生命科学场景的技术方案'
                    : 'Solutions Across Six Clinical & Life Science Fields'}
                </h2>
                <p
                  style={{
                    margin: '10px 0 0',
                    fontSize: 15,
                    lineHeight: 1.55,
                    color: 'var(--hv-muted)',
                  }}
                >
                  {lang === 'zh'
                    ? '以临床应用与生命科学研发为核心，按场景汇聚经过验证的模型、数据集与算力配置，帮助团队快速定位可落地的技术方案。'
                    : 'Curated models, datasets, and compute profiles organized by clinical and scientific domain.'}
                </p>
              </div>
              <Link to='/models' className='hv-btn hv-btn-sm hv-btn-outline-dark'>
                {lang === 'zh' ? '查看全部解决方案' : 'Explore All Solutions'}
              </Link>
            </div>

            <div className='hv-solutions-grid'>
              <div className='hv-acc-list' role='tablist'>
                {SOLUTION_FIELDS.map((field) => {
                  const isActive = field.id === activeSolution.id
                  const liveCount = solutionCounts[field.id]
                  const metricText =
                    liveCount !== null
                      ? lang === 'zh'
                        ? `${liveCount} 个模型`
                        : `${liveCount} models`
                      : field.id === 'benchmarks' && datasets.length > 0
                        ? lang === 'zh'
                          ? `${totalDatasets} 个数据集`
                          : `${totalDatasets} datasets`
                        : field.metric[lang]
                  return (
                    <button
                      key={field.id}
                      type='button'
                      role='tab'
                      aria-selected={isActive}
                      className={`hv-acc-item ${isActive ? 'is-active' : ''}`}
                      onClick={() => setActiveSolutionId(field.id)}
                    >
                      {isActive ? <div className='hv-acc-progress' /> : null}
                      <div
                        style={{
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          gap: 12,
                        }}
                      >
                        <span
                          style={{
                            fontSize: isActive ? 22 : 20,
                            fontWeight: isActive ? 500 : 400,
                            color: isActive ? 'var(--hv-ink)' : 'var(--hv-muted)',
                          }}
                        >
                          {field.index} · {field.title[lang]}
                        </span>
                        <span
                          style={{
                            fontFamily: 'var(--hv-mono)',
                            fontSize: 12,
                            color: isActive ? 'var(--hv-ink)' : 'var(--hv-muted)',
                          }}
                        >
                          {metricText}
                        </span>
                      </div>

                      {isActive ? (
                        <div style={{ marginTop: 12 }}>
                          <p
                            style={{
                              margin: '0 0 12px',
                              fontSize: 15,
                              lineHeight: 1.58,
                              color: 'var(--hv-ink-body)',
                            }}
                          >
                            {field.detail[lang]}
                          </p>
                          <Link
                            to='/models'
                            search={field.filters}
                            onClick={(e) => e.stopPropagation()}
                            style={{
                              fontSize: 14,
                              fontWeight: 500,
                              color: 'var(--hv-ink)',
                              textDecoration: 'none',
                            }}
                          >
                            {lang === 'zh'
                              ? `探索${field.title.zh}方案 →`
                              : `Explore ${field.title.en} →`}
                          </Link>
                        </div>
                      ) : (
                        <p
                          style={{
                            margin: '4px 0 0',
                            fontSize: 13,
                            color: 'var(--hv-muted)',
                          }}
                        >
                          {field.note[lang]}
                        </p>
                      )}
                    </button>
                  )
                })}
              </div>

              <div className='hv-solutions-visual'>
                <img
                  src={homeAssetUrl('pathology-microscopy.jpg')}
                  alt=''
                  aria-hidden='true'
                  className='hv-stage-bg'
                />
                <div
                  className='hv-float-card'
                  style={{
                    width: '100%',
                    borderRadius: '8px 8px 0 0',
                    padding: 28,
                    gap: 16,
                  }}
                >
                  <div
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      paddingBottom: 14,
                      borderBottom: '1px solid var(--hv-border-soft)',
                    }}
                  >
                    <div>
                      <div
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 10,
                          letterSpacing: '0.08em',
                          color: 'var(--hv-muted)',
                        }}
                      >
                        SOLUTION WORKFLOW · {activeSolution.index}
                      </div>
                      <div
                        style={{
                          fontSize: 16,
                          fontWeight: 600,
                          color: 'var(--hv-ink)',
                          marginTop: 4,
                        }}
                      >
                        {activeSolution.workflowTitle[lang]}
                      </div>
                    </div>
                    <span
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 11,
                        fontWeight: 500,
                        padding: '4px 10px',
                        borderRadius: 4,
                        backgroundColor: 'var(--hv-stone)',
                      }}
                    >
                      {solutionCounts[activeSolution.id] !== null
                        ? `${solutionCounts[activeSolution.id]} MODELS`
                        : activeSolution.badge}
                    </span>
                  </div>

                  {activeSolution.steps.map((step) => (
                    <div
                      key={step.idx}
                      style={{
                        backgroundColor: 'var(--hv-ivory)',
                        border: '1px solid var(--hv-border-soft)',
                        borderRadius: 6,
                        padding: 16,
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 8,
                      }}
                    >
                      <div
                        style={{
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                        }}
                      >
                        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontSize: 11,
                              fontWeight: 600,
                              color: 'var(--hv-muted)',
                            }}
                          >
                            {step.idx}
                          </span>
                          <strong style={{ fontSize: 14 }}>
                            {step.name[lang]}
                          </strong>
                        </div>
                        <span
                          style={{
                            fontSize: 11,
                            padding: '3px 8px',
                            borderRadius: 4,
                            backgroundColor: '#ffffff',
                            border: '1px solid var(--hv-border)',
                          }}
                        >
                          {step.status[lang]}
                        </span>
                      </div>
                      <p
                        style={{
                          margin: 0,
                          fontSize: 12,
                          lineHeight: 1.55,
                          color: 'var(--hv-muted)',
                        }}
                      >
                        {step.desc[lang]}
                      </p>
                    </div>
                  ))}

                  <div
                    style={{
                      marginTop: 'auto',
                      backgroundColor: 'var(--hv-ink)',
                      color: 'var(--hv-ivory)',
                      borderRadius: 6,
                      padding: '14px 16px',
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      fontSize: 12,
                    }}
                  >
                    <span>{activeSolution.footerNote[lang]}</span>
                    <Link
                      to='/studio'
                      style={{
                        color: 'var(--hv-text-inv-sec)',
                        fontWeight: 500,
                        textDecoration: 'none',
                      }}
                    >
                      {lang === 'zh' ? '打开控制台 →' : 'Open Studio →'}
                    </Link>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Band 6: Warm Stone Editorial Vision */}
        <section className='hv-vision'>
          <div className='hv-container'>
            <div className='hv-vision-grid'>
              <img
                src={homeAssetUrl('vision-research.jpg')}
                alt={
                  lang === 'zh'
                    ? '科研人员在实验室使用光学显微镜进行医学研究'
                    : 'Medical scientist inspecting specimens at a precision research microscope'
                }
                className='hv-vision-photo'
              />

              <div style={{ display: 'flex', flexDirection: 'column', gap: 28 }}>
                <div className='hv-vision-quote-row'>
                  <span className='hv-hanging-quote' aria-hidden='true'>
                    “
                  </span>
                  <blockquote className='hv-vision-statement'>
                    {lang === 'zh' ? (
                      <>
                        让医疗 AI 的每一个模型、
                        <br />
                        每一份数据、每一种算力配置，
                        <br />
                        都可被查证、复现与使用。
                      </>
                    ) : (
                      'Make every medical AI model, every curated dataset, and every compute profile verifiable, reproducible, and ready to run.'
                    )}
                  </blockquote>
                </div>

                <div
                  style={{
                    paddingLeft: 34,
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 8,
                  }}
                >
                  <div
                    style={{
                      fontFamily: 'var(--hv-serif)',
                      fontSize: 22,
                      color: 'var(--hv-ink)',
                    }}
                  >
                    Model.&nbsp;&nbsp;Data.&nbsp;&nbsp;Compute.
                  </div>
                  <div style={{ fontSize: 14, color: 'var(--hv-muted-dark)' }}>
                    {lang === 'zh'
                      ? 'MedRouter · 面向医疗与生命科学的开放基础设施目录'
                      : 'MedRouter · Open AI Infrastructure Catalog for Healthcare & Life Sciences'}
                  </div>
                  <div style={{ paddingTop: 10 }}>
                    <Link
                      to='/about'
                      style={{
                        fontSize: 14,
                        fontWeight: 500,
                        color: 'var(--hv-ink)',
                        textDecoration: 'none',
                      }}
                    >
                      {lang === 'zh' ? '了解 MedRouter 愿景 →' : 'Read Our Vision →'}
                    </Link>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Dark Obsidian Ink Region (Bands 7–10) */}
        <div className='hv-dark-band' id='compute-dark-start'>
          {/* Band 7: Compute Showcase */}
          <section className='hv-compute'>
            <div className='hv-container'>
              <div className='hv-band-head'>
                <div style={{ maxWidth: 660 }}>
                  <h2
                    className='hv-heading-sans'
                    style={{ color: 'var(--hv-ivory)' }}
                  >
                    {lang === 'zh'
                      ? '面向生产部署的算力配置目录'
                      : 'Production-Ready Compute Profiles'}
                  </h2>
                  <p
                    style={{
                      margin: '10px 0 0',
                      fontSize: 16,
                      lineHeight: 1.55,
                      color: 'var(--hv-text-inv-sec)',
                    }}
                  >
                    {lang === 'zh'
                      ? '系统呈现推理引擎、并行策略与单实例资源需求，帮助团队将模型选型转化为可执行、可复现的部署方案。'
                      : 'Turning model evaluation into reproducible deployments with explicit engines, parallelism, and GPU allocations.'}
                  </p>
                </div>
                <Link
                  to='/studio'
                  className='hv-btn hv-btn-sm hv-btn-outline-light'
                >
                  {lang === 'zh'
                    ? `查看全部 ${totalProfiles} 个运行配置`
                    : `View All ${totalProfiles} Profiles`}
                </Link>
              </div>

              <div className='hv-compute-card'>
                <img
                  src={homeAssetUrl('compute-hardware.jpg')}
                  alt=''
                  aria-hidden='true'
                  className='hv-stage-bg'
                />
                <div className='hv-compute-scrim' aria-hidden='true' />

                <div
                  style={{
                    position: 'relative',
                    zIndex: 2,
                    maxWidth: 680,
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 18,
                  }}
                >
                  <span
                    style={{
                      fontFamily: 'var(--hv-mono)',
                      fontSize: 11,
                      letterSpacing: '0.12em',
                      color: 'var(--hv-text-inv-sec)',
                    }}
                  >
                    COMPUTE FOR THE NEXT FRONTIER · {activeEngine.name.toUpperCase()}
                  </span>
                  <h3
                    style={{
                      fontFamily: 'var(--hv-serif-cn)',
                      fontSize: 'clamp(24px, 2.5vw, 34px)',
                      fontWeight: 400,
                      lineHeight: 1.32,
                      color: 'var(--hv-ivory)',
                      margin: 0,
                    }}
                  >
                    {activeEngine.headline[lang]}
                  </h3>
                  <Link
                    to='/studio'
                    style={{
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 14,
                      color: 'var(--hv-ivory)',
                      textDecoration: 'none',
                      paddingTop: 6,
                    }}
                  >
                    <span
                      style={{
                        width: 50,
                        height: 50,
                        borderRadius: '999px',
                        backgroundColor: 'rgba(250, 250, 249, 0.14)',
                        border: '1px solid rgba(250, 250, 249, 0.3)',
                        display: 'inline-flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        backdropFilter: 'blur(6px)',
                      }}
                    >
                      <Play size={16} fill='currentColor' aria-hidden='true' />
                    </span>
                    <span style={{ fontSize: 14, fontWeight: 500 }}>
                      {lang === 'zh'
                        ? `在控制台预览 ${runnableCount} 个一键可运行配置`
                        : `Preview ${runnableCount} runnable profiles in Studio`}
                    </span>
                  </Link>
                </div>

                <div className='hv-engine-bar' role='tablist'>
                  {COMPUTE_ENGINES.map((eng) => {
                    const isActive = eng.id === activeEngine.id
                    return (
                      <button
                        key={eng.id}
                        type='button'
                        role='tab'
                        aria-selected={isActive}
                        className={`hv-engine-btn ${isActive ? 'is-active' : ''}`}
                        onClick={() => setActiveEngineId(eng.id)}
                      >
                        <div
                          style={{
                            display: 'flex',
                            justifyContent: 'space-between',
                            alignItems: 'center',
                            width: '100%',
                          }}
                        >
                          <span
                            style={{
                              fontSize: 16,
                              fontWeight: 600,
                              color: isActive
                                ? 'var(--hv-ivory)'
                                : 'var(--hv-text-inv-sec)',
                            }}
                          >
                            {eng.name}
                          </span>
                          <span
                            style={{
                              fontFamily: 'var(--hv-mono)',
                              fontSize: 11,
                              color: isActive
                                ? 'var(--hv-text-inv-sec)'
                                : 'var(--hv-muted-inv)',
                            }}
                          >
                            {eng.count[lang]}
                          </span>
                        </div>
                        <span
                          style={{
                            fontSize: 12,
                            color: isActive
                              ? 'var(--hv-text-inv-sec)'
                              : 'var(--hv-muted-inv)',
                          }}
                        >
                          {eng.role[lang]}
                        </span>
                      </button>
                    )
                  })}
                </div>
              </div>
            </div>
          </section>

          {/* Band 8: Monumental Serif Metrics */}
          <section className='hv-stats'>
            <div className='hv-container'>
              <h2
                className='hv-heading-sans'
                style={{
                  color: 'var(--hv-ivory)',
                  maxWidth: 680,
                  marginBottom: 44,
                }}
              >
                {lang === 'zh'
                  ? '持续扩展的可核验医疗 AI 基础设施目录'
                  : 'Verifiable Scale Across Models, Datasets & Compute'}
              </h2>

              {[
                {
                  label:
                    lang === 'zh'
                      ? '可运行医疗模型总数'
                      : 'Verified medical AI models',
                  sub:
                    lang === 'zh'
                      ? '覆盖架构、量化、授权与证据等级'
                      : 'With architecture, quantization, license, and evidence level',
                  value: totalModels,
                },
                {
                  label:
                    lang === 'zh'
                      ? '规范化医学数据集总数'
                      : 'Curated biomedical datasets',
                  sub:
                    lang === 'zh'
                      ? '涵盖蛋白结构、单细胞图谱与临床问答基准'
                      : 'Spanning protein structures, single-cell atlases, and clinical QA',
                  value: totalDatasets,
                },
                {
                  label:
                    lang === 'zh'
                      ? '生产级算力运行配置总数'
                      : 'Production runtime profiles',
                  sub:
                    lang === 'zh'
                      ? '覆盖 vLLM、SGLang、TEI 与专用推理后端'
                      : 'Across vLLM, SGLang, TEI, and dedicated serving backends',
                  value: totalProfiles,
                },
                {
                  label:
                    lang === 'zh'
                      ? '控制台直连可运行配置'
                      : 'One-click runnable profiles',
                  sub:
                    lang === 'zh'
                      ? '完成兼容性验证，支持快速部署与复现'
                      : 'Compatibility verified for immediate Studio deployment',
                  value: runnableCount,
                },
              ].map((stat) => (
                <div key={stat.label} className='hv-stat-row'>
                  <div>
                    <div style={{ fontSize: 20, color: 'var(--hv-ivory)' }}>
                      {stat.label}
                    </div>
                    <div
                      style={{
                        fontSize: 14,
                        color: 'var(--hv-muted-inv)',
                        marginTop: 6,
                      }}
                    >
                      {stat.sub}
                    </div>
                  </div>
                  <div className='hv-stat-num'>{stat.value}</div>
                </div>
              ))}
            </div>
          </section>

          {/* Band 9: Research, Evidence & Provenance Ledger */}
          <section className='hv-research' id='research'>
            <div className='hv-container'>
              <div className='hv-research-grid'>
                <div
                  style={{ display: 'flex', flexDirection: 'column', gap: 22 }}
                >
                  <h2
                    className='hv-heading-sans'
                    style={{ color: 'var(--hv-ivory)' }}
                  >
                    {lang === 'zh'
                      ? '研究、证据等级与数据边界'
                      : 'Research, Evidence Grading & Provenance'}
                  </h2>
                  <p
                    style={{
                      margin: 0,
                      fontSize: 16,
                      lineHeight: 1.6,
                      color: 'var(--hv-text-inv-sec)',
                    }}
                  >
                    {lang === 'zh'
                      ? '围绕模型证据、运行配置与数据授权建立可追溯的研究记录，帮助团队在评估、复现与部署过程中明确依据与边界。'
                      : 'Traceable documentation across evidence grading, runtime specs, and dataset licensing so teams evaluate and deploy with clarity.'}
                  </p>
                  <div>
                    <Link
                      to='/about'
                      className='hv-btn hv-btn-sm hv-btn-outline-light'
                    >
                      {lang === 'zh'
                        ? '阅读全部研究笔记'
                        : 'Read Research Notes'}
                    </Link>
                  </div>

                  {/* Evidence Distribution Bar */}
                  <div
                    style={{
                      backgroundColor: 'var(--hv-charcoal)',
                      border: '1px solid var(--hv-border-dark)',
                      borderRadius: 8,
                      padding: 22,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 14,
                    }}
                  >
                    <div
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 10,
                        letterSpacing: '0.1em',
                        color: 'var(--hv-muted-inv)',
                      }}
                    >
                      EVIDENCE LEVELS — {evidence.total} MODELS
                    </div>
                    <div
                      style={{
                        display: 'flex',
                        height: 10,
                        borderRadius: 3,
                        overflow: 'hidden',
                        gap: 2,
                      }}
                    >
                      <div
                        style={{
                          width: `${(evidence.l1 / evidenceTotal) * 100}%`,
                          backgroundColor: 'var(--hv-ivory)',
                        }}
                      />
                      <div
                        style={{
                          width: `${(evidence.l0 / evidenceTotal) * 100}%`,
                          backgroundColor: 'var(--hv-text-inv-sec)',
                        }}
                      />
                      <div
                        style={{
                          width: `${Math.max((evidence.l2 / evidenceTotal) * 100, 2)}%`,
                          backgroundColor: 'var(--hv-muted-inv)',
                        }}
                      />
                      <div
                        style={{
                          width: `${Math.max((evidence.l3 / evidenceTotal) * 100, 2)}%`,
                          backgroundColor: 'var(--hv-muted-dark)',
                        }}
                      />
                      <div
                        style={{
                          flex: 1,
                          backgroundColor: '#33312c',
                        }}
                      />
                    </div>
                    <div
                      style={{
                        display: 'flex',
                        justifyContent: 'space-between',
                        gap: 8,
                      }}
                    >
                      {[
                        ['L1', evidence.l1, 'var(--hv-ivory)'],
                        ['L0', evidence.l0, 'var(--hv-text-inv-sec)'],
                        ['L2', evidence.l2, 'var(--hv-muted-inv)'],
                        ['L3', evidence.l3, 'var(--hv-muted-dark)'],
                        [
                          lang === 'zh' ? '未提供' : 'Unrated',
                          evidence.unprovided,
                          'var(--hv-muted)',
                        ],
                      ].map(([key, count, color]) => (
                        <div key={String(key)}>
                          <div
                            style={{
                              display: 'flex',
                              alignItems: 'center',
                              gap: 5,
                              fontFamily: 'var(--hv-mono)',
                              fontSize: 11,
                              color: 'var(--hv-muted-inv)',
                            }}
                          >
                            <span
                              style={{
                                width: 6,
                                height: 6,
                                borderRadius: '999px',
                                backgroundColor: String(color),
                              }}
                            />
                            {key}
                          </div>
                          <div
                            style={{
                              fontFamily: 'var(--hv-serif)',
                              fontSize: 20,
                              color: 'var(--hv-ivory)',
                              marginTop: 2,
                            }}
                          >
                            {count}
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>

                {/* Right Ledger Rows */}
                <div>
                  {[
                    {
                      badge: 'L0–L3',
                      title:
                        lang === 'zh'
                          ? '证据等级：L0 到 L3 的边界'
                          : 'Evidence Levels: Boundaries from L0 to L3',
                      sub:
                        lang === 'zh'
                          ? '标识模型信息的可核验程度，明确标注未提供完整等级条目。'
                          : 'Standardized grading of model verification depth, with unrated items explicitly marked.',
                      tag: 'EVIDENCE',
                      to: '/models' as const,
                    },
                    {
                      badge: 'GPU',
                      title:
                        lang === 'zh'
                          ? '运行配置：从模型到可执行的卡数'
                          : 'Runtime Profiles: From Model to Exact GPU Count',
                      sub:
                        lang === 'zh'
                          ? '分别记录 vLLM、SGLang、TEI 及专用后端的架构、量化与资源配置。'
                          : 'Documenting vLLM, SGLang, TEI, and custom backend architecture and accelerator requirements.',
                      tag: 'RUNTIME',
                      to: '/studio' as const,
                    },
                    {
                      badge: 'DATA',
                      title:
                        lang === 'zh'
                          ? '授权与边界：数据集如何被记录'
                          : 'Licensing & Scope: How Datasets Are Cataloged',
                      sub:
                        lang === 'zh'
                          ? '统一记录授权条款、获取方式、规模与记录量，明确适用范围及限制。'
                          : 'Unified records of license terms, access pathways, size, record counts, and usage limits.',
                      tag: 'DATA',
                      to: '/datasets' as const,
                    },
                    {
                      badge: '30 TiB',
                      title: 'alphafold-db · CC-BY-4.0',
                      sub:
                        lang === 'zh'
                          ? '300,000,000 条蛋白结构记录，已规范化规模与授权溯源。'
                          : '300,000,000 protein structure entries with standardized scale and license provenance.',
                      tag: 'DATASET',
                      to: '/datasets' as const,
                    },
                    {
                      badge: '2 TiB',
                      title: 'human-cell-atlas · CC-BY-4.0',
                      sub:
                        lang === 'zh'
                          ? '40,000,000 条单细胞图谱记录，支持科研评估与合规审查。'
                          : '40,000,000 single-cell atlas records indexed for research evaluation and compliance.',
                      tag: 'DATASET',
                      to: '/datasets' as const,
                    },
                  ].map((row) => (
                    <Link
                      key={row.title}
                      to={row.to}
                      className='hv-ledger-row'
                    >
                      <span className='hv-ledger-badge'>{row.badge}</span>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div
                          style={{
                            fontSize: 17,
                            fontWeight: 500,
                            color: 'var(--hv-ivory)',
                          }}
                        >
                          {row.title}
                        </div>
                        <div
                          style={{
                            fontSize: 13,
                            lineHeight: 1.48,
                            color: 'var(--hv-muted-inv)',
                            marginTop: 4,
                          }}
                        >
                          {row.sub}
                        </div>
                      </div>
                      <span
                        className='hv-ledger-tag'
                        style={{
                          fontFamily: 'var(--hv-mono)',
                          fontSize: 11,
                          color: 'var(--hv-muted-inv)',
                          whiteSpace: 'nowrap',
                        }}
                      >
                        {row.tag} →
                      </span>
                    </Link>
                  ))}
                </div>
              </div>
            </div>
          </section>

          {/* Band 10: Closing CTA & Editorial Footer */}
          <footer className='hv-footer'>
            <div className='hv-container'>
              <div className='hv-footer-cta'>
                <div style={{ maxWidth: 660 }}>
                  <h2
                    style={{
                      fontFamily: 'var(--hv-serif-cn)',
                      fontSize: 'clamp(36px, 4vw, 54px)',
                      fontWeight: 400,
                      lineHeight: 1.1,
                      letterSpacing: '-0.015em',
                      margin: '0 0 14px',
                      color: 'var(--hv-ivory)',
                    }}
                  >
                    {lang === 'zh' ? '从目录开始。' : 'Start from the Catalog.'}
                  </h2>
                  <p
                    style={{
                      margin: 0,
                      fontSize: 16,
                      lineHeight: 1.58,
                      color: 'var(--hv-text-inv-sec)',
                    }}
                  >
                    {lang === 'zh'
                      ? '集中浏览医疗模型与医学数据集，或进入控制台调用兼容的运行配置，完成从资源发现到部署验证的闭环。'
                      : 'Browse verified medical models and datasets, or launch compatible runtime profiles directly in Studio.'}
                  </p>
                </div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 12 }}>
                  <Link to='/studio' className='hv-btn hv-btn-solid-light'>
                    {lang === 'zh' ? '进入控制台 →' : 'Open Console →'}
                  </Link>
                  <Link to='/models' className='hv-btn hv-btn-outline-light'>
                    {lang === 'zh' ? '浏览模型目录' : 'Browse Models'}
                  </Link>
                </div>
              </div>

              <div className='hv-footer-dir'>
                <div
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                    minHeight: 172,
                  }}
                >
                  <div>
                    <div
                      style={{
                        fontFamily: 'var(--hv-serif)',
                        fontSize: 56,
                        lineHeight: 0.9,
                        color: 'var(--hv-ivory)',
                      }}
                    >
                      M
                    </div>
                    <div
                      style={{
                        fontFamily: 'var(--hv-serif)',
                        fontSize: 20,
                        color: 'var(--hv-text-inv-sec)',
                        marginTop: 6,
                      }}
                    >
                      MedRouter
                    </div>
                  </div>
                  <div>
                    <div style={{ fontSize: 13, color: 'var(--hv-muted-inv)' }}>
                      © 2026 MedRouter
                    </div>
                    <div
                      style={{
                        fontFamily: 'var(--hv-mono)',
                        fontSize: 11,
                        letterSpacing: '0.08em',
                        color: 'var(--hv-muted)',
                        marginTop: 4,
                      }}
                    >
                      MODEL / DATA / COMPUTE
                    </div>
                  </div>
                </div>

                {/* Directory Columns */}
                <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                  <div
                    style={{
                      fontSize: 13,
                      fontWeight: 500,
                      color: 'var(--hv-muted-inv)',
                    }}
                  >
                    {lang === 'zh' ? '目录' : 'Catalog'}
                  </div>
                  <Link to='/models' className='hv-footer-link'>
                    {lang === 'zh' ? '模型' : 'Models'}
                  </Link>
                  <Link to='/datasets' className='hv-footer-link'>
                    {lang === 'zh' ? '数据集' : 'Datasets'}
                  </Link>
                  <Link to='/studio' className='hv-footer-link'>
                    {lang === 'zh' ? '运行配置' : 'Runtime Profiles'}
                  </Link>
                  <a href='#solutions' className='hv-footer-link'>
                    {lang === 'zh' ? '解决方案' : 'Solutions'}
                  </a>
                </div>

                <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                  <div
                    style={{
                      fontSize: 13,
                      fontWeight: 500,
                      color: 'var(--hv-muted-inv)',
                    }}
                  >
                    {lang === 'zh' ? '资源' : 'Resources'}
                  </div>
                  <a href='#research' className='hv-footer-link'>
                    {lang === 'zh' ? '研究笔记' : 'Research Notes'}
                  </a>
                  <Link to='/about' className='hv-footer-link'>
                    {lang === 'zh' ? '关于 MedRouter' : 'About MedRouter'}
                  </Link>
                  <Link to='/privacy-policy' className='hv-footer-link'>
                    {lang === 'zh' ? '隐私政策' : 'Privacy Policy'}
                  </Link>
                  <Link to='/user-agreement' className='hv-footer-link'>
                    {lang === 'zh' ? '用户协议' : 'User Agreement'}
                  </Link>
                </div>

                <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                  <div
                    style={{
                      fontSize: 13,
                      fontWeight: 500,
                      color: 'var(--hv-muted-inv)',
                    }}
                  >
                    {lang === 'zh' ? '语言' : 'Language'}
                  </div>
                  <button
                    type='button'
                    className='hv-footer-link'
                    style={{
                      background: 'none',
                      border: 'none',
                      padding: 0,
                      textAlign: 'left',
                    }}
                    onClick={() => void i18n.changeLanguage('zh')}
                  >
                    中文
                  </button>
                  <button
                    type='button'
                    className='hv-footer-link'
                    style={{
                      background: 'none',
                      border: 'none',
                      padding: 0,
                      textAlign: 'left',
                    }}
                    onClick={() => void i18n.changeLanguage('en')}
                  >
                    English
                  </button>
                </div>

                <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                  <div
                    style={{
                      fontSize: 13,
                      fontWeight: 500,
                      color: 'var(--hv-muted-inv)',
                    }}
                  >
                    {lang === 'zh' ? '控制台' : 'Console'}
                  </div>
                  <Link to='/sign-in' className='hv-footer-link'>
                    {lang === 'zh' ? '登录' : 'Sign in'}
                  </Link>
                  <Link to='/sign-up' className='hv-footer-link'>
                    {lang === 'zh' ? '注册' : 'Sign up'}
                  </Link>
                  <Link to='/studio' className='hv-footer-link'>
                    Studio
                  </Link>
                  <Link to='/chat' className='hv-footer-link'>
                    Chat
                  </Link>
                </div>
              </div>
            </div>
          </footer>
        </div>
      </main>
    </div>
  )
}
