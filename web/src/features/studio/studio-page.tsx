import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import {
  BookOpen,
  ExternalLink,
  Loader2,
  Play,
  Server,
  SlidersHorizontal,
  Square,
  StarOff,
  Trash2,
  X,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SiteHeader } from '@/components/site-header'
import { datasetListQueryOptions } from '@/features/datasets/queries'
import { removeFavorite } from '@/features/favorites/api'
import { FAVORITES_QUERY_KEY, favoritesQueryOptions } from '@/features/favorites/star-button'
import { PageHead } from '@/features/models/components/page-head'
import { formatRelativeTime } from '@/features/models/format'
import { modelDetailQueryOptions, modelListQueryOptions } from '@/features/models/queries'
import { apiErrorMessage } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { FineTuneDialog } from './finetune-dialog'
import {
  createWorkspace,
  deleteWorkspace,
  fetchWorkspaces,
  openNotebook,
  setWorkspaceRunning,
  WORKSPACES_QUERY_KEY,
  type Workspace,
} from './workspaces-api'

type FavoriteKind = 'model' | 'dataset'

interface Favorite {
  kind: FavoriteKind
  name: string
  /** Joined from the catalog; empty when the entry is no longer listed. */
  meta?: string
  /** Dataset staging state (medrouter.io/runnable); models are gated per version. */
  ready: boolean
}

export function StudioPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const user = useAuthStore((state) => state.user)
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [plan, setPlan] = useState<Workspace | null>(null)
  const [finetuneModel, setFinetuneModel] = useState<string | null>(null)
  const [favTab, setFavTab] = useState<FavoriteKind>('model')

  const favoritesQuery = useQuery({ ...favoritesQueryOptions, enabled: Boolean(user) })
  const workspacesQuery = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: fetchWorkspaces,
    enabled: Boolean(user),
    // Creating is asynchronous on the platform side; poll while signed in so a
    // workspace turns "running" without a manual refresh.
    refetchInterval: 5_000,
  })
  const models = useQuery(modelListQueryOptions)
  const datasets = useQuery(datasetListQueryOptions)

  // Favorites carry only kind+name; the card subtitle is joined from the
  // catalogs already loaded on this page.
  const favorites: Favorite[] = (favoritesQuery.data ?? []).map((favorite) => {
    if (favorite.kind === 'model') {
      return {
        kind: favorite.kind,
        name: favorite.name,
        meta: models.data?.models.find((m) => m.model === favorite.name)?.latest_version ?? '',
        ready: true,
      }
    }
    const dataset = datasets.data?.datasets.find((d) => d.dataset === favorite.name)
    return {
      kind: favorite.kind,
      name: favorite.name,
      meta: dataset?.format ?? '',
      ready: Boolean(dataset?.studio_ready),
    }
  })

  const modelFavorites = favorites.filter((favorite) => favorite.kind === 'model')
  const datasetFavorites = favorites.filter((favorite) => favorite.kind === 'dataset')
  const visibleFavorites = favTab === 'model' ? modelFavorites : datasetFavorites

  const workspaces = workspacesQuery.data ?? []
  const running = workspaces.filter((workspace) => workspace.phase === 'running').length
  // Administrators are exempt from the one-per-kind rule, so the hint would be
  // wrong for them. 100 is model.RoleRoot on the server.
  const isAdmin = (user?.role ?? 0) >= 100
  const notes = [
    t('studio.headNotes.running', { count: running }),
    t('studio.headNotes.favorites', { count: favorites.length }),
    ...(isAdmin ? [] : [t('studio.headNotes.perKind')]),
  ]

  const workspaceFor = (favorite: Favorite, kind: Workspace['kind']) =>
    workspaces.find(
      (workspace) =>
        workspace.kind === kind &&
        workspace.source_kind === favorite.kind &&
        workspace.source_name === favorite.name
    )

  // Deployments are per model version, so one favorite may have several.
  const inferencesFor = (favorite: Favorite) =>
    workspaces.filter(
      (workspace) =>
        workspace.kind === 'inference' &&
        workspace.source_kind === favorite.kind &&
        workspace.source_name === favorite.name
    )

  // Custom models expose a native task (NER, retrieval, segmentation) instead
  // of a chat API; they run from the Chat page's 模型运行 tab.
  const openRun = (workspace: Workspace) => {
    void navigate({ to: '/chat', search: { tab: 'run', model: workspace.name } })
  }

  const launchMutation = useMutation({
    mutationFn: ({ favorite, version }: { favorite: Favorite; version?: string }) =>
      createWorkspace(favorite.kind, favorite.name, undefined, version),
    onSuccess: (workspace) => {
      if (workspace.dry_run) {
        setPlan(workspace)
        return
      }
      void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY })
      toast.success(t('studio.workspace.created', { name: workspace.name }))
    },
    onError: (error) => toast.error(apiErrorMessage(error) ?? t('studio.workspace.actionFailed')),
  })

  const runningMutation = useMutation({
    mutationFn: ({ id, running: next }: { id: number; running: boolean }) =>
      setWorkspaceRunning(id, next),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY })
    },
    onError: (error) => toast.error(apiErrorMessage(error) ?? t('studio.workspace.actionFailed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (workspace: Workspace) => deleteWorkspace(workspace.id),
    onSuccess: (_result, workspace) => {
      void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY })
      toast.success(t('studio.workspace.deleted', { name: workspace.name }))
    },
    onError: (error) => toast.error(apiErrorMessage(error) ?? t('studio.workspace.actionFailed')),
  })

  const unfavoriteMutation = useMutation({
    mutationFn: (favorite: Favorite) => removeFavorite(favorite.kind, favorite.name),
    onSuccess: (_result, favorite) => {
      void queryClient.invalidateQueries({ queryKey: FAVORITES_QUERY_KEY })
      toast.success(t('favorites.removed', { name: favorite.name }))
    },
    onError: (error) => toast.error(apiErrorMessage(error) ?? t('favorites.failed')),
  })

  const openWorkspace = async (workspace: Workspace) => {
    if (workspace.kind === 'inference') {
      // A deployment that only serves a native task has no chat endpoint, so
      // land on the run tab; the chat composer would have nothing to call.
      void navigate({
        to: '/chat',
        search: {
          model: workspace.name,
          new: String(Date.now()),
          ...(workspace.invoke_kind ? { tab: 'run' as const } : {}),
        },
      })
      return
    }
    if (!workspace.endpoint) {
      toast.info(t('studio.workspace.noEndpoint'))
      return
    }
    if (workspace.kind !== 'notebook') {
      window.open(workspace.endpoint, '_blank', 'noopener')
      return
    }
    // Open the tab now, while the click still counts as a gesture: the session
    // request below decides where it lands, and a tab opened after an await is
    // what popup blockers stop.
    const tab = window.open('', '_blank')
    try {
      const url = await openNotebook(workspace.id)
      if (tab) {
        tab.location.replace(url)
      } else {
        window.location.assign(url)
      }
    } catch (error) {
      tab?.close()
      toast.error(apiErrorMessage(error) ?? t('studio.workspace.actionFailed'))
    }
  }

  return (
    <div className='ml-scope'>
      <SiteHeader />
      <main className='ml-main st-page'>
        <div className='ml-container'>
          <PageHead
            kicker={t('studio.kicker')}
            title={t('studio.title')}
            lead={t('studio.lead')}
            notes={notes}
            actions={
              <>
                <Link to='/models' className='ml-btn ml-btn-secondary'>
                  {t('studio.actions.models')}
                </Link>
                <Link to='/datasets' className='ml-btn ml-btn-secondary'>
                  {t('studio.actions.datasets')}
                </Link>
              </>
            }
          />

          <section className='st-favorites' aria-labelledby='st-favorites-title'>
            <div className='st-section-head is-bordered'>
              <h2 id='st-favorites-title'>{t('studio.favorites.title')}</h2>
              <span className='st-count'>{t('studio.favorites.note')}</span>
            </div>

            {!user ? (
              <div className='st-empty'>
                <strong>{t('studio.favorites.signInTitle')}</strong>
                <span>{t('studio.favorites.signInText')}</span>
                <Link to='/sign-in' className='ml-btn ml-btn-primary'>
                  {t('studio.favorites.signIn')}
                </Link>
              </div>
            ) : favoritesQuery.isPending ? (
              <div className='st-work-grid' aria-busy='true'>
                {[0, 1, 2].map((row) => (
                  <div key={row} className='st-fav is-skeleton' aria-hidden='true'>
                    <span className='st-skel-line' />
                    <span className='st-skel-line is-short' />
                  </div>
                ))}
              </div>
            ) : favoritesQuery.isError ? (
              <div className='st-empty'>
                <strong>{t('studio.favorites.errorTitle')}</strong>
                <span>{t('studio.favorites.errorText')}</span>
                <button
                  type='button'
                  className='ml-btn ml-btn-secondary'
                  onClick={() => void favoritesQuery.refetch()}
                >
                  {t('studio.favorites.retry')}
                </button>
              </div>
            ) : favorites.length === 0 ? (
              <div className='st-empty'>
                <strong>{t('studio.favorites.emptyTitle')}</strong>
                <span>{t('studio.favorites.emptyText')}</span>
                <Link to='/models' className='ml-btn ml-btn-primary'>
                  {t('studio.favorites.browse')}
                </Link>
              </div>
            ) : (
              <>
                <div className='st-fav-tabs' role='tablist' aria-label={t('studio.favorites.title')}>
                  {(['model', 'dataset'] as const).map((kind) => {
                    const count = kind === 'model' ? modelFavorites.length : datasetFavorites.length
                    const active = favTab === kind
                    return (
                      <button
                        key={kind}
                        type='button'
                        role='tab'
                        aria-selected={active}
                        className={`st-fav-tab${active ? ' is-active' : ''}`}
                        onClick={() => setFavTab(kind)}
                      >
                        {t(`studio.favorites.kinds.${kind}`)}
                        <span className='st-fav-tab-count'>{count}</span>
                      </button>
                    )
                  })}
                </div>
                {visibleFavorites.length === 0 ? (
                  <div className='st-empty'>
                    <strong>{t(`studio.favorites.emptyTabTitle.${favTab}`)}</strong>
                    <span>{t(`studio.favorites.emptyTabText.${favTab}`)}</span>
                    <Link
                      to={favTab === 'model' ? '/models' : '/datasets'}
                      className='ml-btn ml-btn-primary'
                    >
                      {t(`studio.favorites.browseTab.${favTab}`)}
                    </Link>
                  </div>
                ) : (
                  <div className='st-work-grid'>
                    {visibleFavorites.map((favorite) => (
                      <FavoriteCard
                        key={`${favorite.kind}:${favorite.name}`}
                        favorite={favorite}
                        inferences={inferencesFor(favorite)}
                        finetune={workspaceFor(favorite, 'finetune')}
                        notebook={workspaceFor(favorite, 'notebook')}
                        pending={launchMutation.isPending}
                        removing={
                          unfavoriteMutation.isPending &&
                          unfavoriteMutation.variables?.kind === favorite.kind &&
                          unfavoriteMutation.variables?.name === favorite.name
                        }
                        onLaunch={(version) => launchMutation.mutate({ favorite, version })}
                        onOpen={openWorkspace}
                        onFinetune={() => setFinetuneModel(favorite.name)}
                        onUnfavorite={() => unfavoriteMutation.mutate(favorite)}
                      />
                    ))}
                  </div>
                )}
              </>
            )}
          </section>

          <section className='st-workspaces' aria-labelledby='st-workspaces-title'>
            <div className='st-section-head is-bordered'>
              <h2 id='st-workspaces-title'>{t('studio.workspace.title')}</h2>
              <span className='st-count'>{t('studio.workspace.note')}</span>
            </div>

            {!user || workspacesQuery.isPending ? null : workspacesQuery.isError ? (
              <div className='st-empty'>
                <strong>{t('studio.workspace.errorTitle')}</strong>
                <span>{t('studio.workspace.errorText')}</span>
                <button
                  type='button'
                  className='ml-btn ml-btn-secondary'
                  onClick={() => void workspacesQuery.refetch()}
                >
                  {t('studio.favorites.retry')}
                </button>
              </div>
            ) : workspaces.length === 0 ? (
              <div className='st-empty'>
                <strong>{t('studio.workspace.emptyTitle')}</strong>
                <span>{t('studio.workspace.emptyText')}</span>
              </div>
            ) : (
              <div className='st-work-grid'>
                {workspaces.map((workspace) => (
                  <WorkspaceCard
                    key={workspace.id}
                    workspace={workspace}
                    locale={locale}
                    pending={runningMutation.isPending || deleteMutation.isPending}
                    onToggle={() =>
                      runningMutation.mutate({
                        id: workspace.id,
                        running: workspace.phase !== 'running',
                      })
                    }
                    onDelete={() => deleteMutation.mutate(workspace)}
                    onOpen={() => openWorkspace(workspace)}
                    onRun={
                      workspace.invoke_kind && workspace.phase === 'running'
                        ? () => openRun(workspace)
                        : undefined
                    }
                  />
                ))}
              </div>
            )}
          </section>
        </div>
      </main>

      {plan ? <PlanDialog plan={plan} onClose={() => setPlan(null)} /> : null}
      {finetuneModel ? (
        <FineTuneDialog model={finetuneModel} onClose={() => setFinetuneModel(null)} />
      ) : null}

      <footer className='ml-foot'>
        <div className='ml-container ml-foot-inner'>
          <span>© 2026 MedRouter</span>
          <span className='ml-mono'>{t('studio.footer.source')}</span>
        </div>
      </footer>
    </div>
  )
}

/**
 * A favorite is the unit of intent: the user already chose this model or
 * dataset, so the only remaining decision is "start it". Everything else —
 * runtime, size, cards, the dataset volume — is matched by the backend.
 */
function FavoriteCard({
  favorite,
  inferences,
  finetune,
  notebook,
  pending,
  removing,
  onLaunch,
  onOpen,
  onFinetune,
  onUnfavorite,
}: {
  favorite: Favorite
  inferences: Workspace[]
  finetune?: Workspace
  notebook?: Workspace
  pending: boolean
  removing: boolean
  onLaunch: (version?: string) => void
  onOpen: (workspace: Workspace) => void
  onFinetune: () => void
  onUnfavorite: () => void
}) {
  const { t } = useTranslation()
  const isModel = favorite.kind === 'model'
  const Icon = isModel ? Server : BookOpen

  // One model can have several versions; the fine-tuned one is usually the
  // newest, and that is what deploying without a choice means. The selector
  // exists so the base version stays reachable.
  const detail = useQuery({ ...modelDetailQueryOptions(favorite.name), enabled: isModel })
  const versions = detail.data?.versions ?? []
  const [chosen, setChosen] = useState<string | undefined>(undefined)
  const versionRef = chosen || detail.data?.latest_ref || ''
  // Deployments are tracked per version: each version has its own deploy →
  // chat state, so several versions can be deployed side by side.
  const inference = inferences.find((row) => row.matched.model_version === versionRef)
  const workspace = inference ?? finetune ?? notebook
  // The deploy button follows the deployment only; a running fine-tune must not
  // disable it.
  const deploying = inference?.phase === 'creating'
  const running = inference?.phase === 'running'
  const selectedVersion = versions.find((version) => version.ref === versionRef)
  // Models opt in per version via medrouter.io/runnable; datasets opt in as a
  // whole once staged (studio_ready), so an unstaged dataset cannot launch.
  const runnable = isModel ? (selectedVersion?.runnable ?? false) : favorite.ready
  // Fine-tuning is a property of the model, not of the chosen version: one
  // version with a training recipe is enough. The backend already applies the
  // full gate (runnable + LoRA + known task), so no button means no dead end.
  const fineTunable = versions.some((version) => version.fine_tunable)

  return (
    <article className='st-fav'>
      <header className='st-fav-head'>
        <span className='st-fav-kind'>
          <Icon aria-hidden='true' />
          {t(`studio.favorites.kinds.${favorite.kind}`)}
        </span>
        <span className='st-fav-actions'>
          {workspace ? (
            <span className={`st-work-phase is-${workspace.phase}`}>
              <i aria-hidden='true' />
              {t(`studio.workspace.phases.${workspace.phase}`)}
            </span>
          ) : null}
          <button
            type='button'
            className='st-fav-remove'
            disabled={removing}
            aria-label={t('favorites.remove')}
            title={t('favorites.remove')}
            onClick={onUnfavorite}
          >
            {removing ? (
              <Loader2 className='st-spin' aria-hidden='true' />
            ) : (
              <StarOff aria-hidden='true' />
            )}
          </button>
        </span>
      </header>

      <h3 className='st-fav-name'>{favorite.name}</h3>
      {isModel && versions.length > 0 ? (
        <label className='st-fav-version'>
          <span>{t('studio.favorites.version')}</span>
          <select
            value={versionRef}
            disabled={pending}
            onChange={(event) => setChosen(event.target.value)}
          >
            {versions.map((version) => (
              <option key={version.ref} value={version.ref}>
                {version.version}
                {version.is_latest ? ` · ${t('studio.favorites.latest')}` : ''}
              </option>
            ))}
          </select>
        </label>
      ) : favorite.meta ? (
        <p className='st-fav-meta'>{favorite.meta}</p>
      ) : null}

      <p className='st-fav-auto'>
        {workspace?.matched.cpu
          ? [workspace.matched.cpu + 'C', workspace.matched.memory].filter(Boolean).join(' · ')
          : isModel
            ? t('studio.favorites.autoMatchInference')
            : t('studio.favorites.autoMatchNotebook')}
      </p>

      <footer className='st-fav-foot'>
        {isModel && finetune ? (
          <button type='button' className='ml-btn ml-btn-secondary st-fav-btn' disabled>
            {finetune.phase === 'creating' || finetune.phase === 'running' || finetune.phase === 'merging' ? (
              <Loader2 className='st-spin' aria-hidden='true' />
            ) : null}
            {t(`studio.finetune.phases.${finetune.phase}`)}
          </button>
        ) : null}
        {isModel && fineTunable ? (
          <button
            type='button'
            className='ml-btn ml-btn-secondary st-fav-btn'
            onClick={onFinetune}
          >
            {t('studio.favorites.finetune')}
          </button>
        ) : null}
        {notebook?.phase === 'running' ? (
          <button
            type='button'
            className='ml-btn ml-btn-primary st-fav-btn'
            onClick={() => onOpen(notebook)}
          >
            <ExternalLink aria-hidden='true' />
            {t('studio.workspace.open')}
          </button>
        ) : running && inference ? (
          <button
            type='button'
            className='ml-btn ml-btn-primary st-fav-btn'
            onClick={() => onOpen(inference)}
          >
            <ExternalLink aria-hidden='true' />
            {t('studio.workspace.openChat')}
          </button>
        ) : (
          <button
            type='button'
            className='ml-btn ml-btn-primary st-fav-btn'
            disabled={pending || deploying || !runnable}
            title={
              !runnable
                ? t(
                    isModel
                      ? 'studio.favorites.notRunnable'
                      : 'studio.favorites.datasetNotReady'
                  )
                : undefined
            }
            onClick={() => onLaunch(versionRef || undefined)}
          >
            {pending || deploying ? (
              <Loader2 className='st-spin' aria-hidden='true' />
            ) : (
              <Play aria-hidden='true' />
            )}
            {deploying
              ? t('studio.favorites.deploying')
              : isModel
                ? t('studio.favorites.deploy')
                : t('studio.favorites.start')}
          </button>
        )}
      </footer>
    </article>
  )
}

function WorkspaceCard({
  workspace,
  locale,
  pending,
  onToggle,
  onDelete,
  onOpen,
  onRun,
}: {
  workspace: Workspace
  locale: string
  pending: boolean
  onToggle: () => void
  onDelete: () => void
  onOpen: () => void
  onRun?: () => void
}) {
  const { t } = useTranslation()
  const Icon =
    workspace.kind === 'inference' ? Server : workspace.kind === 'finetune' ? SlidersHorizontal : BookOpen
  const isJob = workspace.kind === 'finetune' || workspace.kind === 'inference'
  const active = workspace.phase === 'running'
  const busy = workspace.phase === 'creating'

  return (
    <article className='st-work'>
      <header className='st-work-head'>
        <span className='st-work-kind'>
          <Icon aria-hidden='true' />
          {t(`studio.workspace.kinds.${workspace.kind}`)}
        </span>
        <span className={`st-work-phase is-${workspace.phase}`}>
          <i aria-hidden='true' />
          {t(`studio.workspace.phases.${workspace.phase}`)}
        </span>
      </header>

      <h3 className='st-work-name'>{workspace.name}</h3>
      <p className='st-work-meta'>
        {[workspace.source_name, workspace.matched.cpu ? workspace.matched.cpu + 'C' : '', workspace.matched.memory]
          .filter(Boolean)
          .join(' · ')}
      </p>
      {/* A notebook has no use for its printed URL: the browser is signed in
          and taken straight to it by the open button. Deployments keep theirs,
          because that is the address a client calls. */}
      {workspace.kind !== 'notebook' && workspace.endpoint ? (
        <p className='st-work-endpoint' title={workspace.endpoint}>
          {workspace.endpoint}
        </p>
      ) : null}
      {workspace.reason ? <p className='st-work-reason'>{workspace.reason}</p> : null}

      <footer className='st-work-foot'>
        <span className='st-work-time'>
          {workspace.created_at ? formatRelativeTime(workspace.created_at, locale) : ''}
        </span>
        <span className='st-work-actions'>
          {onRun ? (
            <button type='button' className='ml-btn ml-btn-secondary st-work-btn' onClick={onRun}>
              <Play aria-hidden='true' />
              {t('studio.workspace.run')}
            </button>
          ) : null}
          {workspace.kind === 'notebook' && active ? (
            <button type='button' className='ml-btn ml-btn-secondary st-work-btn' onClick={onOpen}>
              <ExternalLink aria-hidden='true' />
              {t('studio.workspace.open')}
            </button>
          ) : null}
          {isJob ? null : (
            <button
              type='button'
              className='ml-btn ml-btn-secondary st-work-btn'
              disabled={busy || pending}
              onClick={onToggle}
            >
              {busy ? (
                <Loader2 className='st-spin' aria-hidden='true' />
              ) : active ? (
                <Square aria-hidden='true' />
              ) : (
                <Play aria-hidden='true' />
              )}
              {active ? t('studio.workspace.stop') : t('studio.workspace.start')}
            </button>
          )}
          <button
            type='button'
            className='ml-btn ml-btn-secondary st-work-btn is-danger'
            disabled={pending}
            onClick={onDelete}
            aria-label={t('studio.workspace.delete')}
          >
            <Trash2 aria-hidden='true' />
          </button>
        </span>
      </footer>
    </article>
  )
}

/**
 * Dry-run plan: the exact resources the backend would create. This is how the
 * matching rules can be reviewed before write access is granted.
 */
function PlanDialog({ plan, onClose }: { plan: Workspace; onClose: () => void }) {
  const { t } = useTranslation()
  const rows: Array<[string, string]> = [
    [t('studio.plan.name'), plan.name],
    [t('studio.plan.namespace'), plan.namespace],
    [t('studio.plan.image'), plan.matched.image ?? '—'],
    [
      t('studio.plan.resources'),
      [plan.matched.cpu ? plan.matched.cpu + 'C' : '', plan.matched.memory]
        .filter(Boolean)
        .join(' · ') || '—',
    ],
    [t('studio.plan.storage'), plan.matched.storage ?? '—'],
    [t('studio.plan.volume'), plan.matched.volume ?? '—'],
    [t('studio.plan.dataset'), plan.matched.dataset_size ?? '—'],
    [
      t('studio.plan.idle'),
      plan.matched.idle_timeout_seconds
        ? String(Math.round(plan.matched.idle_timeout_seconds / 3600)) + 'h'
        : '—',
    ],
  ]

  return (
    <div
      className='st-dialog-backdrop'
      role='presentation'
      onClick={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div className='st-dialog' role='dialog' aria-modal='true' aria-label={t('studio.plan.title')}>
        <header className='st-dialog-head'>
          <div>
            <p className='st-dialog-kicker'>{t('studio.plan.kicker')}</p>
            <h2>{t('studio.plan.title')}</h2>
          </div>
          <button type='button' className='st-icon-btn' onClick={onClose} aria-label={t('studio.plan.close')}>
            <X aria-hidden='true' />
          </button>
        </header>
        <dl className='st-plan-grid'>
          {rows.map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        <p className='st-plan-note'>{t('studio.plan.note')}</p>
        <footer className='st-dialog-foot'>
          <button type='button' className='ml-btn ml-btn-primary' onClick={onClose}>
            {t('studio.plan.close')}
          </button>
        </footer>
      </div>
    </div>
  )
}
