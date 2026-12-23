import { type DisplayHotkey, useFormatForDisplay } from '@tanstack/react-hotkeys'
import { useSelector } from '@tanstack/react-store'
import { Kbd } from '@/components/base/kbd/kbd'
import { Modal, ModalBody, ModalHeader } from '@/components/base/modal/modal'
import type { OrgListItem } from '../../lib/api'
import { setHelp, ui } from '../../lib/store'
import { placesFor } from './sections'

type Shortcut = { does: string; keys: string[] }

const ANYWHERE: Shortcut[] = [
  { does: 'Jump to anything', keys: ['Mod+K'] },
  { does: 'Change theme', keys: ['Shift+T'] },
  { does: 'This sheet', keys: ['?'] },
]
const TIME: Shortcut[] = [
  { does: 'Last 7, 30, 90 days', keys: ['1', '2', '3'] },
  { does: 'Earlier / later period', keys: ['[', ']'] },
  { does: 'Compare, on the overview', keys: ['C'] },
]

export function HelpSheet({ org, admin }: { org: OrgListItem; admin?: boolean }) {
  const open = useSelector(ui, (s) => s.helpOpen)
  const places = placesFor(org, admin).map((s) => ({ does: s.label, keys: s.keys.split(' ') }))
  return (
    <Modal isOpen={open} onOpenChange={setHelp}>
      <ModalHeader title="Keyboard shortcuts" />
      <ModalBody>
        <Shortcuts title="Anywhere" list={ANYWHERE} />
        <Shortcuts title="Go to" list={places} />
        <Shortcuts title="Pages with a period" list={TIME} />
      </ModalBody>
    </Modal>
  )
}

function Shortcuts({ title, list }: { title: string; list: Shortcut[] }) {
  const display = useFormatForDisplay()
  return (
    <section>
      <h3 className="keys-title">{title}</h3>
      <dl className="keys">
        {list.map((s) => (
          <div key={s.does} className="contents">
            <dt>{s.does}</dt>
            <dd>
              {s.keys.map((k) => (
                <Kbd key={k}>{k === '?' ? k : display(k as DisplayHotkey)}</Kbd>
              ))}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
