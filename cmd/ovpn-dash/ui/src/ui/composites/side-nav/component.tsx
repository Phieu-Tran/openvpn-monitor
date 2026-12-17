import { useState, type ReactNode } from 'react'
import { Button, Chip, Disclosure, Link, Tooltip } from '@heroui/react'
import { ArrowUpRightFromSquare, ChevronDown } from '@gravity-ui/icons'
import { tv } from 'tailwind-variants'
import type { DomProps } from '../_dom/dom'
import { useKitI18n } from '../_i18n/i18n'

export interface SideNavItem {
  id: string
  label: string
  href?: string
  icon?: ReactNode
  /** Count or short label shown at the end. */
  badge?: ReactNode
  children?: SideNavItem[]
  /**
   * Where the link opens: `_blank` opens a new tab (with `rel="noopener noreferrer"` and a small icon), which also
   * keeps a client router from catching it.
   */
  target?: '_blank' | '_self' | '_parent' | '_top' | (string & {})
  rel?: string
  /**
   * A full page load in this tab, never handled by the client router: a same-origin page the app does not route
   * (docs served by another app, a server-rendered report).
   */
  reloadDocument?: boolean
}

export interface SideNavSection {
  title?: string
  items: SideNavItem[]
}

export interface SideNavProps extends DomProps {
  sections: SideNavSection[]
  /** id of the current item; its parents open automatically. */
  activeId?: string
  /** Icons only, labels in tooltips (Tabler folded sidebar). */
  collapsed?: boolean
  onNavigate?: (item: SideNavItem) => void
  'aria-label'?: string
}

const row = tv({
  base: 'flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-sm text-foreground no-underline transition-colors hover:bg-default',
  variants: {
    active: { true: 'bg-accent-soft font-medium text-accent-soft-foreground hover:bg-accent-soft' },
    collapsed: { true: 'justify-center px-0' },
    depth: { 0: '', 1: 'ps-8', 2: 'ps-12' },
  },
})

const containsActive = (item: SideNavItem, id?: string): boolean =>
  item.id === id || Boolean(item.children?.some((c) => containsActive(c, id)))

function Badge({ children }: { children: ReactNode }) {
  return (
    <Chip size="sm" variant="soft" className="ms-auto">
      {children}
    </Chip>
  )
}

function NavRow({ item, depth, activeId, collapsed, onNavigate }: { item: SideNavItem; depth: 0 | 1 | 2; activeId?: string; collapsed?: boolean; onNavigate?: SideNavProps['onNavigate'] }) {
  const { t } = useKitI18n()
  const [open, setOpen] = useState(() => containsActive(item, activeId))
  const active = item.id === activeId

  if (item.children?.length && !collapsed) {
    return (
      <Disclosure isExpanded={open} onExpandedChange={setOpen}>
        <Disclosure.Heading>
          <Button slot="trigger" variant="ghost" className={row({ depth, active: false, className: 'h-auto min-h-0 justify-start font-normal' })}>
            {item.icon && <span className="size-4 shrink-0 [&>svg]:size-4">{item.icon}</span>}
            <span className="truncate">{item.label}</span>
            <ChevronDown className={`ms-auto size-3.5 text-muted transition-transform ${open ? 'rotate-180' : ''}`} aria-hidden />
          </Button>
        </Disclosure.Heading>
        <Disclosure.Content>
          <ul className="mt-0.5 flex flex-col gap-0.5">
            {item.children.map((c) => (
              <li key={c.id}>
                <NavRow item={c} depth={Math.min(depth + 1, 2) as 1 | 2} activeId={activeId} onNavigate={onNavigate} />
              </li>
            ))}
          </ul>
        </Disclosure.Content>
      </Disclosure>
    )
  }

  const newTab = item.target === '_blank'
  const rel = item.rel ?? (newTab ? 'noopener noreferrer' : undefined)
  const name = newTab ? `${item.label} (${t('sidenav.newTab')})` : item.label
  const inner = (
    <>
      {item.icon && <span className="size-4 shrink-0 [&>svg]:size-4">{item.icon}</span>}
      {!collapsed && <span className="truncate">{item.label}</span>}
      {!collapsed && newTab && (
        <>
          <ArrowUpRightFromSquare className="size-3 shrink-0 text-muted" aria-hidden />
          <span className="sr-only">({t('sidenav.newTab')})</span>
        </>
      )}
      {!collapsed && item.badge !== undefined && <Badge>{item.badge}</Badge>}
    </>
  )
  // A plain anchor: RAC's Link hands same-tab links to the RouterProvider, and this one must load the page itself.
  const content = item.reloadDocument ? (
    <a
      href={item.href ?? '#'}
      target={item.target}
      rel={rel}
      aria-current={active ? 'page' : undefined}
      aria-label={collapsed ? name : undefined}
      className={row({ depth, active, collapsed, className: 'outline-none focus-visible:ring-2 focus-visible:ring-focus' })}
      onClick={() => onNavigate?.(item)}
    >
      {inner}
    </a>
  ) : (
    <Link
      href={item.href ?? '#'}
      target={item.target}
      rel={rel}
      aria-current={active ? 'page' : undefined}
      aria-label={collapsed ? name : undefined}
      className={row({ depth, active, collapsed })}
      onPress={() => onNavigate?.(item)}
    >
      {inner}
    </Link>
  )

  if (!collapsed) return content
  return (
    <Tooltip delay={200}>
      {content}
      <Tooltip.Content placement="right">
        <p>{name}</p>
      </Tooltip.Content>
    </Tooltip>
  )
}

/** Multi-level sidebar menu (AntD Menu inline mode, Tabler vertical / folded navbar). */
export function SideNav({ sections, activeId, collapsed, onNavigate, 'aria-label': ariaLabelIn, ...rest }: SideNavProps) {
  const { t } = useKitI18n()
  const ariaLabel = ariaLabelIn ?? t('sidenav.label')
  return (
    <nav {...rest} aria-label={ariaLabel} className="flex flex-col gap-4">
      {sections.map((s, i) => (
        <div key={s.title ?? i} className="flex flex-col gap-0.5">
          {s.title && !collapsed && <span className="px-2 pb-1 text-xs font-semibold tracking-wide text-muted uppercase">{s.title}</span>}
          <ul className="flex flex-col gap-0.5">
            {s.items.map((item) => (
              <li key={item.id}>
                <NavRow item={item} depth={0} activeId={activeId} collapsed={collapsed} onNavigate={onNavigate} />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  )
}
