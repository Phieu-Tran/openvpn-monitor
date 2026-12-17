import type { ReactNode } from 'react'
import { Switch } from '@heroui/react'
import type { DomProps } from '../../composites/_dom/dom'

export interface SettingsSectionProps extends DomProps {
  title: string
  /** What the settings do and who they affect. */
  description?: ReactNode
  children: ReactNode
  /** Save / reset buttons, aligned to the end under the fields. */
  footer?: ReactNode
  /** Danger zone: red heading and a red outline around the fields. */
  tone?: 'default' | 'danger'
  /** Heading above the fields instead of beside them, for wide content (permission matrices, tables, logs). */
  stacked?: boolean
  className?: string
}

/** One group of settings: explanation on the left, fields on the right, actions under them; stacks on phones (Tabler settings, Tailwind Plus settings screens). */
export function SettingsSection({ title, description, children, footer, tone = 'default', stacked, className, ...rest }: SettingsSectionProps) {
  const danger = tone === 'danger'
  return (
    <section {...rest} aria-label={title} className={['grid grid-cols-[minmax(0,1fr)] gap-4 py-6 first:pt-0', stacked ? '' : 'md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]', className].filter(Boolean).join(' ')}>
      <div className="flex flex-col gap-1">
        <h2 className={`font-semibold ${danger ? 'text-danger' : ''}`}>{title}</h2>
        {description && <p className="text-sm text-muted">{description}</p>}
      </div>
      <div className={`flex flex-col gap-4 ${danger ? 'rounded-2xl border border-danger/40 p-4' : ''}`}>
        {children}
        {footer && <div className="flex flex-wrap justify-end gap-2">{footer}</div>}
      </div>
    </section>
  )
}

export interface SettingRowProps extends DomProps {
  label: string
  description?: ReactNode
  isSelected?: boolean
  defaultSelected?: boolean
  onChange?: (on: boolean) => void
  isDisabled?: boolean
  name?: string
}

/** A labelled on/off setting with a line of explanation; the whole row toggles. */
export function SettingRow({ label, description, isSelected, defaultSelected, onChange, isDisabled, name, ...rest }: SettingRowProps) {
  return (
    <Switch {...rest} isSelected={isSelected} defaultSelected={defaultSelected} onChange={onChange} isDisabled={isDisabled} name={name} className="w-full">
      <Switch.Content className="w-full justify-between gap-4">
        <span className="flex flex-col">
          <span className="text-sm font-medium">{label}</span>
          {description && <span className="text-xs text-muted">{description}</span>}
        </span>
        <Switch.Control>
          <Switch.Thumb />
        </Switch.Control>
      </Switch.Content>
    </Switch>
  )
}
