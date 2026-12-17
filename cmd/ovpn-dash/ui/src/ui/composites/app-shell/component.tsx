'use client'

import { useState, type ReactNode } from 'react'
import { Button, Drawer, ScrollShadow } from '@heroui/react'
import { Bars, LayoutSideContentLeft } from '@gravity-ui/icons'
import { tv } from 'tailwind-variants'
import type { DomProps } from '../_dom/dom'
import { useKitI18n } from '../_i18n/i18n'

const shell = tv({
  slots: {
    root: '@container min-h-full bg-background text-foreground',
    aside: 'sticky top-0 hidden h-screen shrink-0 flex-col border-separator bg-surface transition-[width] duration-200 @5xl:flex',
    header: 'z-20 flex h-14 items-center gap-3 border-b border-separator px-4',
    main: 'min-w-0 flex-1 p-4 @3xl:p-6',
    footer: 'border-t border-separator px-4 py-3 text-sm text-muted',
  },
  variants: {
    sidebarPosition: { left: { aside: 'border-e' }, right: { aside: 'order-last border-s' } },
    collapsed: { true: { aside: 'w-16' }, false: { aside: 'w-64' } },
    stickyHeader: { true: { header: 'sticky top-0 bg-background/85 backdrop-blur' }, false: { header: 'bg-background' } },
    headerTone: { default: {}, inverse: { header: 'border-transparent bg-foreground text-background' } },
  },
  defaultVariants: { sidebarPosition: 'left', collapsed: false, stickyHeader: true, headerTone: 'default' },
})

export interface AppShellProps extends DomProps {
  /** Sidebar content. Rendered in a drawer when the shell is narrower than 1024px (container query). Receives the collapsed state. */
  sidebar?: (state: { collapsed: boolean }) => ReactNode
  /** Brand area at the top of the sidebar. */
  brand?: (state: { collapsed: boolean }) => ReactNode
  /** Header content after the menu buttons (breadcrumbs, search, actions). */
  header?: ReactNode
  footer?: ReactNode
  children: ReactNode
  sidebarPosition?: 'left' | 'right'
  /** Show a button that folds the sidebar to icons (Tabler "folded"). */
  collapsible?: boolean
  defaultCollapsed?: boolean
  stickyHeader?: boolean
  headerTone?: 'default' | 'inverse'
  className?: string
}

/** Application frame: sidebar, header, content, footer, mobile drawer (AntD Layout, Tabler page layouts). */
export function AppShell({
  sidebar,
  brand,
  header,
  footer,
  children,
  sidebarPosition = 'left',
  collapsible = true,
  defaultCollapsed = false,
  stickyHeader = true,
  headerTone = 'default',
  className,
  ...rest
}: AppShellProps) {
  const { t } = useKitI18n()
  const [collapsed, setCollapsed] = useState(defaultCollapsed)
  const [mobileOpen, setMobileOpen] = useState(false)
  const s = shell({ sidebarPosition, collapsed, stickyHeader, headerTone })

  return (
    <div {...rest} className={s.root({ className })}>
      <div className="flex min-h-full">
        {sidebar && (
          <aside className={s.aside()} aria-label={t('shell.sidebar')}>
            {brand && <div className="flex h-14 items-center px-4">{brand({ collapsed })}</div>}
            <ScrollShadow className="flex-1 overflow-y-auto px-2 py-2">{sidebar({ collapsed })}</ScrollShadow>
          </aside>
        )}
        <div className="flex min-w-0 flex-1 flex-col">
          <header className={s.header()}>
            {sidebar && (
              <Button isIconOnly size="sm" variant="ghost" aria-label={t('shell.openNav')} className="@5xl:hidden" onPress={() => setMobileOpen(true)}>
                <Bars />
              </Button>
            )}
            {sidebar && collapsible && (
              <Button
                isIconOnly
                size="sm"
                variant="ghost"
                aria-label={collapsed ? t('shell.expand') : t('shell.collapse')}
                aria-pressed={collapsed}
                className="hidden @5xl:inline-flex"
                onPress={() => setCollapsed((c) => !c)}
              >
                <LayoutSideContentLeft />
              </Button>
            )}
            <div className="flex min-w-0 flex-1 items-center gap-3">{header}</div>
          </header>
          <main className={s.main()}>{children}</main>
          {footer && <footer className={s.footer()}>{footer}</footer>}
        </div>
      </div>

      {sidebar && (
        <Drawer>
          <Drawer.Backdrop isOpen={mobileOpen} onOpenChange={setMobileOpen}>
            <Drawer.Content placement={sidebarPosition === 'right' ? 'right' : 'left'}>
              <Drawer.Dialog className="w-72">
                <Drawer.CloseTrigger />
                <Drawer.Header>
                  <Drawer.Heading>{brand ? brand({ collapsed: false }) : t('shell.navigation')}</Drawer.Heading>
                </Drawer.Header>
                <Drawer.Body onClick={(e) => (e.target as HTMLElement).closest('a') && setMobileOpen(false)}>
                  {sidebar({ collapsed: false })}
                </Drawer.Body>
              </Drawer.Dialog>
            </Drawer.Content>
          </Drawer.Backdrop>
        </Drawer>
      )}
    </div>
  )
}
