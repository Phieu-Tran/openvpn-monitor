'use client'

import type { ReactNode } from 'react'
import { Breadcrumbs } from '@heroui/react'
import { AppShell } from '../../composites/app-shell/component'
import { SideNav, type SideNavSection } from '../../composites/side-nav/component'
import type { DomProps } from '../../composites/_dom/dom'

export interface SidebarLayoutProps extends DomProps {
  /** Logo at the top of the sidebar; gets the folded state so it can shrink to an icon. */
  brand: (state: { collapsed: boolean }) => ReactNode
  /** Navigation sections, as for SideNav. */
  sections: SideNavSection[]
  /** id of the current page's nav item. */
  activeId?: string
  /** Trail in the header (hidden on phones, where the title is enough). */
  breadcrumbs?: { label: string; href?: string }[]
  /** Grows to fill the header on phones: a search button or CommandPalette. */
  search?: ReactNode
  /** Header items after the search: theme switch, notifications, user menu. */
  actions?: ReactNode
  footer?: ReactNode
  /** Width cap of the content column. */
  contentWidth?: 'full' | 'xl' | '7xl'
  children: ReactNode
  className?: string
}

const WIDTH = { full: '', xl: 'max-w-xl', '7xl': 'max-w-7xl' }

/** The frame of a signed-in app: folding sidebar with sections, header with breadcrumbs, search and menus (shadcn sidebar blocks, Tabler vertical layout). */
export function SidebarLayout({ brand, sections, activeId, breadcrumbs, search, actions, footer, contentWidth = '7xl', children, className, ...rest }: SidebarLayoutProps) {
  return (
    <AppShell {...rest}
      className={className ?? 'min-h-screen'}
      brand={brand}
      sidebar={({ collapsed }) => <SideNav sections={sections} activeId={activeId} collapsed={collapsed} />}
      header={
        <>
          <div className="hidden min-w-0 flex-1 md:block">
            {breadcrumbs && breadcrumbs.length > 0 && (
              <Breadcrumbs>
                {breadcrumbs.map((c, i) => (
                  <Breadcrumbs.Item key={c.label + i} href={c.href}>
                    {c.label}
                  </Breadcrumbs.Item>
                ))}
              </Breadcrumbs>
            )}
          </div>
          {search && <div className="flex flex-1 justify-end md:flex-none">{search}</div>}
          {actions}
        </>
      }
      footer={footer}
    >
      <div className={['mx-auto w-full', WIDTH[contentWidth]].join(' ')}>{children}</div>
    </AppShell>
  )
}
