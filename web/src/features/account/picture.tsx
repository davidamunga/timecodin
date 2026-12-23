import { useRef } from 'react'
import { Button } from '@/components/base/buttons/button'
import { PersonAvatar } from '../../components/person-avatar'
import { FormError } from '../../components/ui/feedback'
import { CheckField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Me, type OwnProfile } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { PictureError, squarePicture } from '../../lib/picture'
import { profileQuery } from '../../lib/queries'
import { profileViews, useSaveProfile } from './use-save-profile'

/** Your picture: one you upload, the one from your sign-in, or a drawn one. */
export function Picture({ me, profile }: { me: Me; profile: OwnProfile }) {
  const input = useRef<HTMLInputElement>(null)
  const save = useSaveProfile()
  const refresh = [profileQuery.queryKey, ...profileViews]
  const upload = useAction(async (file: File) => api.setPicture(await squarePicture(file)), {
    refresh,
    describe: (err) => (err instanceof PictureError ? err.message : errorMessage(err)),
  })
  const remove = useAction(api.deletePicture, { refresh })
  const own = profile.own_picture
  const plain = profile.plain_picture
  const busy = upload.busy || remove.busy
  return (
    <Setting title="Picture" about={about(own, !!me.avatar || plain)}>
      <PersonAvatar username={me.username} version={me.avatar} className="size-16" />
      <input
        ref={input}
        type="file"
        accept="image/*"
        hidden
        aria-label="Picture to upload"
        onChange={(e) => {
          const file = e.currentTarget.files?.[0]
          e.currentTarget.value = '' // so the same file can be picked again
          if (!file) return
          remove.reset()
          upload.run(file)
        }}
      />
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" disabled={busy} onClick={() => input.current?.click()}>
          {upload.busy ? 'Uploading…' : own ? 'Upload another' : 'Upload a picture'}
        </Button>
        {own && (
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => {
              upload.reset()
              remove.run()
            }}
          >
            Remove
          </Button>
        )}
      </div>
      {(own || !!me.avatar || plain) && (
        <CheckField checked={plain} onChange={(v) => save.run({ plain_picture: v })}>
          Use the drawn one instead
        </CheckField>
      )}
      <FormError>{upload.error ?? remove.error ?? save.error}</FormError>
    </Setting>
  )
}

function about(own: boolean, fromSignIn: boolean) {
  if (own)
    return 'The one you uploaded. If you remove it, a drawn one takes its place until you next sign in with a connected account.'
  if (fromSignIn) return 'Copied from the account you sign in with, about once a day. Upload one to use that instead.'
  return 'Drawn from your username. Upload one, or sign in with a connected account, such as GitHub, to use its picture.'
}
