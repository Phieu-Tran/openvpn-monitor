'use client'

import type { ReactNode } from 'react'
import { Breadcrumbs } from '@heroui/react'
import type { DomProps } from '../../composites/_dom/dom'

export interface PageHeaderCrumb {
  label: string
  href?: string
}

export interface PageHeaderProps extends DomProps {
  title: ReactNode
  /** Small uppercase line above the title: the section or the record type. */
  pretitle?: ReactNode
  description?: ReactNode
  /** Buttons and filters at the end of the title row. */
  actions?: ReactNode
  /** Trail shown above the title, when the page has no breadcrumbs in its frame. */
  breadcrumbs?: PageHeaderCrumb[]
  /** A row under the title: tabs, filters, chips. */
  children?: ReactNode
  className?: string
}

/** The top of a page: where you are, what it is, and the page's main actions (Tabler page header). */
export function PageHeader({ title, pretitle, description, actions, breadcrumbs, children, className, ...rest }: PageHeaderProps) {
  return (
    <header {...rest} className={['mb-6 flex w-full flex-col gap-4', className].filter(Boolean).join(' ')}>
      {breadcrumbs && breadcrumbs.length > 0 && (
        <Breadcrumbs>
          {breadcrumbs.map((c, i) => (
            <Breadcrumbs.Item key={c.label + i} href={c.href}>
              {c.label}
            </Breadcrumbs.Item>
          ))}
        </Breadcrumbs>
      )}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          {pretitle && <span className="text-xs font-semibold tracking-wide text-muted uppercase">{pretitle}</span>}
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {description && <p className="max-w-2xl text-sm text-muted">{description}</p>}
        </div>
        {actions && <div className="flex max-w-full min-w-0 flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {children}
    </header>
  )
}
