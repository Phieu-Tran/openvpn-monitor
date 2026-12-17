import type { DragEvent } from 'react'

/**
 * Dragging an item from one kit component to another (a task from PlannerPanel or a TaskRow onto TimeGrid or
 * EventCalendar). Uses HTML5 drag and drop with a kit MIME type, so any list can be a source: call `setKitDrag` in
 * `onDragStart`, and the calendars read it back with `readKitDrag` on drop. Every drop target also has a keyboard or
 * button path, since HTML5 drag does not work on touch screens or from the keyboard.
 */
export const KIT_DRAG_TYPE = 'application/x-kit-item'

export interface KitDragItem {
  /** The item's id in the app ("T-142"). */
  id: string
  /** What it is, so a target can accept some kinds only ("task", "event"). */
  kind?: string
  title?: string
  /** Minutes it should take when dropped on a time grid. */
  duration?: number
}

export function setKitDrag(e: DragEvent, item: KitDragItem) {
  e.dataTransfer.setData(KIT_DRAG_TYPE, JSON.stringify(item))
  e.dataTransfer.setData('text/plain', item.title ?? item.id)
  e.dataTransfer.effectAllowed = 'copyMove'
}

/** True while a kit item is dragged over (the data itself can only be read on drop). */
export const isKitDrag = (e: DragEvent) => Array.from(e.dataTransfer?.types ?? []).includes(KIT_DRAG_TYPE)

export function readKitDrag(e: DragEvent): KitDragItem | null {
  try {
    const raw = e.dataTransfer.getData(KIT_DRAG_TYPE)
    return raw ? (JSON.parse(raw) as KitDragItem) : null
  } catch {
    return null
  }
}
