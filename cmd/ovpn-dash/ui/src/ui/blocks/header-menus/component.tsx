import type { ReactNode } from 'react'
import { Avatar, Badge, Button, Description, Dropdown, Header, Label, Separator } from '@heroui/react'
import { Bell } from '@gravity-ui/icons'
import type { DomProps } from '../../composites/_dom/dom'
import { useKitI18n } from '../../composites/_i18n/i18n'

export interface UserMenuItem {
  id: string
  label: string
  icon?: ReactNode
  /** Destructive entries (sign out) are styled as danger and placed after a separator. */
  danger?: boolean
}

export interface UserMenuProps extends DomProps {
  name: string
  /** Role, email or workspace under the name. */
  detail?: string
  initials: string
  avatarSrc?: string
  items: UserMenuItem[]
  onAction: (id: string) => void
}

/** Account menu for an app header: avatar with name and role, then profile, settings and sign out. */
export function UserMenu({ name, detail, initials, avatarSrc, items, onAction, ...rest }: UserMenuProps) {
  const { t } = useKitI18n()
  const regular = items.filter((i) => !i.danger)
  const danger = items.filter((i) => i.danger)
  return (
    <Dropdown>
      {/* Named by its visible text (WCAG 2.5.3): the name stays in the DOM on phones, visually hidden. */}
      <Button {...rest} variant="ghost" size="sm" className="h-auto gap-2 px-1.5 py-1">
        <span aria-hidden className="flex">
          <Avatar size="sm">
            {avatarSrc && <Avatar.Image src={avatarSrc} alt="" />}
            <Avatar.Fallback>{initials}</Avatar.Fallback>
          </Avatar>
        </span>
        <span className="sr-only flex-col items-start text-start leading-tight md:not-sr-only md:flex">
          <span className="text-sm font-medium">{name}</span>
          {detail && <span className="text-xs text-muted">{detail}</span>}
        </span>
      </Button>
      <Dropdown.Popover placement="bottom end">
        <Dropdown.Menu aria-label={t('nav.account')} onAction={(k) => onAction(String(k))}>
          {regular.map((i) => (
            <Dropdown.Item key={i.id} id={i.id} textValue={i.label}>
              {i.icon && <span className="size-4 text-muted [&>svg]:size-4">{i.icon}</span>}
              <Label>{i.label}</Label>
            </Dropdown.Item>
          ))}
          {danger.length > 0 && regular.length > 0 && <Separator />}
          {danger.map((i) => (
            <Dropdown.Item key={i.id} id={i.id} textValue={i.label} variant="danger">
              {i.icon && <span className="size-4 [&>svg]:size-4">{i.icon}</span>}
              <Label>{i.label}</Label>
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  )
}

export interface NotificationItem {
  id: string
  title: string
  body?: string
  time?: ReactNode
  unread?: boolean
}

export interface NotificationMenuProps extends DomProps {
  items: NotificationItem[]
  /** A notification was chosen: mark it read and go to it. */
  onOpen: (item: NotificationItem) => void
  onMarkAllRead?: () => void
  title?: string
  emptyText?: ReactNode
}

/** Bell with an unread count and a menu of recent notifications (Tabler notifications dropdown). */
export function NotificationMenu({ items, onOpen, onMarkAllRead, title: titleProp, emptyText: emptyProp, ...rest }: NotificationMenuProps) {
  const { t } = useKitI18n()
  const title = titleProp ?? t('nav.notifications')
  const emptyText = emptyProp ?? t('nav.caughtUp')
  const unread = items.filter((n) => n.unread).length
  return (
    <Dropdown>
      <Badge.Anchor>
        <Button {...rest} isIconOnly size="sm" variant="ghost" aria-label={unread ? t('nav.unreadCount', { title, count: unread }) : title}>
          <Bell />
        </Button>
        {unread > 0 && (
          <Badge color="danger" size="sm">
            {unread}
          </Badge>
        )}
      </Badge.Anchor>
      <Dropdown.Popover className="w-80">
        <Dropdown.Menu
          aria-label={title}
          onAction={(k) => {
            if (k === '__read-all') return onMarkAllRead?.()
            const n = items.find((x) => x.id === k)
            if (n) onOpen(n)
          }}
          disabledKeys={items.length ? [] : ['__empty']}
        >
          <Dropdown.Section>
            <Header>{title}</Header>
            {items.length === 0 ? (
              <Dropdown.Item id="__empty" textValue={String(emptyText)}>
                <Label className="text-muted">{emptyText}</Label>
              </Dropdown.Item>
            ) : (
              items.map((n) => (
                <Dropdown.Item key={n.id} id={n.id} textValue={n.title}>
                  <span className={`mt-1.5 size-2 shrink-0 self-start rounded-full ${n.unread ? 'bg-accent' : 'bg-transparent'}`} aria-hidden />
                  <div className="flex min-w-0 flex-col">
                    <Label className={n.unread ? 'font-semibold' : undefined}>
                      {n.title}
                      {n.unread && <span className="sr-only"> {t('nav.unread')}</span>}
                    </Label>
                    {n.body && <Description className="truncate">{n.body}</Description>}
                    {n.time && <span className="text-xs text-muted">{n.time}</span>}
                  </div>
                </Dropdown.Item>
              ))
            )}
          </Dropdown.Section>
          {onMarkAllRead && unread > 0 ? <Separator /> : null}
          {onMarkAllRead && unread > 0 ? (
            <Dropdown.Item id="__read-all" textValue={t('nav.markAllRead')}>
              <Label>{t('nav.markAllRead')}</Label>
            </Dropdown.Item>
          ) : null}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  )
}
