'use client'

import type { ReactNode } from 'react'
import { Button, Card, Link, Separator } from '@heroui/react'
import type { DomProps } from '../../composites/_dom/dom'
import { useKitI18n } from '../../composites/_i18n/i18n'

export interface AuthLayoutProps extends DomProps {
  /** Logo and product name, top left. */
  brand: ReactNode
  brandHref?: string
  title: string
  subtitle?: ReactNode
  /** The form. */
  children: ReactNode
  /** Under the card: "No account? Create one". */
  footer?: ReactNode
  /** Top right: theme switch, language. */
  corner?: ReactNode
  /** Right half on large screens: a quote, a product shot, a cover image. Without it the card is centered alone. */
  aside?: ReactNode
  /** Accessible name of the aside. */
  asideLabel?: string
  /** The page's main landmark by default; use "div" when embedding it. */
  as?: 'main' | 'div'
  /** Fill the viewport height (the page); turn off when embedding it. */
  fullHeight?: boolean
  className?: string
}

/** The frame of sign in, sign up, reset and verification pages: brand, a centered card, a footer link, and an optional cover half (Tabler sign-in, Tailwind Plus sign-in pages). */
export function AuthLayout({ brand, brandHref = '/', title, subtitle, children, footer, corner, aside, asideLabel: asideLabelIn, as: Root = 'main', fullHeight = true, className, ...rest }: AuthLayoutProps) {
  const { t } = useKitI18n()
  const asideLabel = asideLabelIn ?? t('auth.aside')
  return (
    <Root {...rest} className={['grid w-full bg-background', fullHeight && 'min-h-screen', aside ? 'lg:grid-cols-2' : '', className].filter(Boolean).join(' ')}>
      <div className="flex flex-col p-6">
        <div className="flex items-center justify-between gap-2">
          <Link href={brandHref} className="flex items-center gap-2 font-semibold text-foreground no-underline">
            {brand}
          </Link>
          {corner}
        </div>
        <div className="flex flex-1 items-center justify-center py-10">
          <Card className="w-full max-w-sm">
            <Card.Header>
              <h1 className="text-xl font-semibold">{title}</h1>
              {subtitle && <Card.Description>{subtitle}</Card.Description>}
            </Card.Header>
            <Card.Content className="flex flex-col gap-4">{children}</Card.Content>
          </Card>
        </div>
        {footer && <p className="text-center text-sm text-muted">{footer}</p>}
      </div>
      {aside && (
        <aside aria-label={asideLabel} className="hidden flex-col justify-end gap-3 bg-gradient-to-br from-accent/80 via-accent/50 to-success/40 p-12 text-accent-foreground lg:flex">
          {aside}
        </aside>
      )}
    </Root>
  )
}

export interface SocialProvider {
  id: string
  label: string
  icon?: ReactNode
}

export interface SocialSignInProps {
  providers: SocialProvider[]
  onSelect: (id: string) => void
  /** Text in the divider under the buttons. */
  dividerText?: string
}

/** Single sign-on buttons with an "or" divider before the email form. */
export function SocialSignIn({ providers, onSelect, dividerText = 'or' }: SocialSignInProps) {
  return (
    <>
      <div className={`grid gap-2 ${providers.length > 1 ? 'grid-cols-2' : ''}`}>
        {providers.map((p) => (
          <Button key={p.id} variant="secondary" fullWidth onPress={() => onSelect(p.id)}>
            {p.icon}
            {p.label}
          </Button>
        ))}
      </div>
      <div className="flex items-center gap-3 text-xs text-muted">
        <Separator className="flex-1" />
        {dividerText}
        <Separator className="flex-1" />
      </div>
    </>
  )
}
