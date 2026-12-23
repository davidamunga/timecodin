import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { Suspense, useEffect, useRef, useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { Modal, ModalBody, ModalFooter, ModalHeader } from '@/components/base/modal/modal'
import { LoadError } from '../../components/ui/feedback'
import { Segmented } from '../../components/ui/segmented'
import { SwitchField } from '../../components/ui/switch-field'
import type { AgentReport, Summaries } from '../../lib/api'
import { CARD, type CardLook, cardFile, drawWeekCard } from '../../lib/draw-week-card'
import type { Period } from '../../lib/period'
import { agentsQuery, orgsQuery, summariesQuery } from '../../lib/queries'
import { cardWeek, weekCard } from '../../lib/week-card'

const LOOKS = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
] as const

/** Turns your week into a picture to post. It is drawn in this browser, so
 * the server does no work for it and nothing becomes public by itself. */
export function ShareWeek({ shown }: { shown: Period }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <LinkButton variant="secondary" size="small" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        Share my week
      </LinkButton>
      <Modal isOpen={open} onOpenChange={setOpen} size="lg">
        <ModalHeader
          title="Share my week"
          description="A picture of your own time, without project names. Nobody sees it until you post it."
        />
        <Suspense fallback={<Blank />}>
          <YourWeek week={cardWeek(shown)} />
        </Suspense>
      </Modal>
    </>
  )
}

function Blank() {
  return (
    <ModalBody>
      <div className="week-card" aria-busy />
    </ModalBody>
  )
}

function YourWeek({ week }: { week: Period }) {
  // Your own workspace holds only your time, where an organization's is everyone's.
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const mine = orgs.find((o) => o.personal)
  const time = useQuery({ ...summariesQuery(mine?.slug ?? '', week), enabled: !!mine })
  const agents = useQuery(agentsQuery(null, week))

  if (time.isError || !mine) {
    return (
      <ModalBody>
        <LoadError what="your week" error={time.error} onRetry={time.refetch} />
      </ModalBody>
    )
  }
  // Agents that can't be read leave a card without them.
  if (!time.data || agents.isPending) return <Blank />
  if (time.data.cumulative_total.seconds === 0) {
    return <ModalBody>You have no coding time in these seven days yet.</ModalBody>
  }
  return <Card time={time.data} agents={agents.data?.totals} />
}

const canShare = (files: File[]) => !!navigator.canShare?.({ files })
/** Phones share to an app; on a computer, copying or saving is quicker. */
const sharesToApps = () =>
  window.matchMedia('(pointer: coarse)').matches && canShare([new File([], 'week.png', { type: 'image/png' })])

function Card({ time, agents }: { time: Summaries; agents?: AgentReport['totals'] }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const [look, setLook] = useState<CardLook>(() =>
    document.documentElement.classList.contains('dark') ? 'dark' : 'light',
  )
  const [show, setShow] = useState({ agents: true, cost: false })
  const [toApps] = useState(sharesToApps)
  const [news, setNews] = useState<{ text: string; bad?: boolean }>()
  const card = weekCard(time.data, agents, show)
  const name = `timecodin-week-${time.data[0].date}.png`

  useEffect(() => {
    if (canvas.current) void drawWeekCard(canvas.current, weekCard(time.data, agents, show), look)
  }, [time, agents, show, look])

  const act = async (done: string, failed: string, work: (el: HTMLCanvasElement) => Promise<void>) => {
    if (!canvas.current) return
    try {
      await work(canvas.current)
      setNews({ text: done })
    } catch (err) {
      // Closing the phone's share sheet is an answer, not a failure.
      if (!(err instanceof DOMException && err.name === 'AbortError')) setNews({ text: failed, bad: true })
    }
  }
  const copy = () =>
    act('Copied. Paste it into your post.', 'This browser couldn’t copy the picture. Download it instead.', (el) =>
      // Safari only copies when it is handed the picture before it is ready.
      navigator.clipboard.write([new ClipboardItem({ 'image/png': cardFile(el) })]),
    )
  const share = () =>
    act('', 'This browser couldn’t share the picture. Download it instead.', async (el) =>
      navigator.share({ files: [new File([await cardFile(el)], name, { type: 'image/png' })] }),
    )
  const download = () =>
    act('Saved to your downloads.', 'This browser couldn’t save the picture.', async (el) => {
      const link = document.createElement('a')
      link.href = URL.createObjectURL(await cardFile(el))
      link.download = name
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 10_000)
    })

  return (
    <>
      <ModalBody className="grid gap-4">
        <canvas
          ref={canvas}
          className="week-card"
          role="img"
          aria-label={card.alt}
          width={CARD.width * CARD.scale}
          height={CARD.height * CARD.scale}
        />
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <Segmented label="Look" value={look} onChange={setLook} options={LOOKS} />
          {agents && agents.agent_seconds > 0 && (
            <SwitchField label="AI agents" checked={show.agents} onChange={(on) => setShow({ ...show, agents: on })}>
              AI agents
            </SwitchField>
          )}
          {agents && agents.cost > 0 && (
            <SwitchField label="AI cost" checked={show.cost} onChange={(on) => setShow({ ...show, cost: on })}>
              AI cost
            </SwitchField>
          )}
        </div>
      </ModalBody>
      <ModalFooter>
        <span role="status" className={news?.bad ? 'field-error sm:me-auto' : 'sm:me-auto'}>
          {news?.text}
        </span>
        <Button variant="secondary" onClick={download}>
          Download
        </Button>
        <Button onClick={toApps ? share : copy}>{toApps ? 'Share' : 'Copy picture'}</Button>
      </ModalFooter>
    </>
  )
}
