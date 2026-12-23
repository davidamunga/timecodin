import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { Dropdown, DropdownDivider, DropdownPopover, DropdownTrigger } from '@/components/base/dropdown/dropdown'
import {
  MENU_ITEM,
  MENU_ITEM_ACTIVE,
  MENU_ITEM_COMPACT,
  MENU_ITEM_INTERACTIVE,
} from '@/components/base/dropdown/menu-styles'
import { ChevronDownSmall } from '@/components/foundations/icons/chevrons'
import { cx } from '@/utils/cx'
import type { OrgListItem } from '../../lib/api'

const ROW = cx(MENU_ITEM, MENU_ITEM_COMPACT, 'justify-between text-body-medium no-underline')

/** The organization's name in the top bar, opening the list of the others.
 * The rows are links, so they open in a new tab like any other. */
export function OrgSwitcher({ org, orgs }: { org: OrgListItem; orgs: OrgListItem[] }) {
  const [open, setOpen] = useState(false)
  const close = () => setOpen(false)
  return (
    <Dropdown isOpen={open} onOpenChange={setOpen}>
      <DropdownTrigger
        aria-label={`Organization: ${org.name}. Switch organization`}
        className="flex h-8 min-w-14 items-center max-sm:max-w-max max-sm:grow max-sm:basis-14 gap-1 rounded-lg px-2 text-body-medium text-text-primary hover:bg-background-primary-hover"
      >
        <span className="max-w-36 truncate sm:max-w-56">{org.name}</span>
        <ChevronDownSmall
          className={cx('size-4 shrink-0 text-text-secondary transition-transform duration-200', open && 'rotate-180')}
        />
      </DropdownTrigger>
      <DropdownPopover aria-label="Organizations" variant="compact">
        {orgs.map((o) => (
          <Link
            key={o.slug}
            to="/o/$org"
            params={{ org: o.slug }}
            aria-current={o.slug === org.slug ? 'true' : undefined}
            className={cx(ROW, o.slug === org.slug ? MENU_ITEM_ACTIVE : MENU_ITEM_INTERACTIVE)}
            onClick={close}
          >
            <span className="truncate">{o.name}</span>
            <span className="text-body-2-regular text-text-secondary capitalize">
              {o.personal ? 'Personal' : o.role}
            </span>
          </Link>
        ))}
        <DropdownDivider />
        <Link to="/new" className={cx(ROW, MENU_ITEM_INTERACTIVE)} onClick={close}>
          New organization
        </Link>
      </DropdownPopover>
    </Dropdown>
  )
}
