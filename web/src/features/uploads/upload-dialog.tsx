import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/ui/dialog'

import { UploadCreatePanel, type UploadKind } from './upload-create-panel'

interface UploadDialogProps {
  open: boolean
  kind: UploadKind
  onClose: () => void
}

export function UploadDialog({ open, kind, onClose }: UploadDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const title =
    kind === 'model'
      ? t('uploads.dialog.createModel')
      : t('uploads.dialog.createDataset')
  const description =
    kind === 'model'
      ? t('uploads.dialog.formDescriptionModel')
      : t('uploads.dialog.formDescriptionDataset')

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={title}
      description={description}
      closeLabel={t('uploads.dialog.close')}
    >
      <UploadCreatePanel
        initialKind={kind}
        initialVisibility='public'
        showKindSelector={false}
        plain
        inlineMetadata
        onClose={onClose}
        onRegistered={() => {
          const resource = kind === 'model' ? 'models' : 'datasets'
          void queryClient.invalidateQueries({ queryKey: [resource, 'list'] })
          void queryClient.invalidateQueries({ queryKey: [resource, 'page'] })
        }}
      />
    </Dialog>
  )
}
