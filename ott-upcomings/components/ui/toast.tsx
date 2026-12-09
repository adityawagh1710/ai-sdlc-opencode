'use client'

import type { ComponentProps } from 'react'
import { Toast as Primitive } from 'radix-ui'
import { cn } from 'cn'

export const ToastProvider = Primitive.Provider
export const ToastTitle = Primitive.Title
export const ToastDescription = Primitive.Description
export const ToastClose = Primitive.Close
export const ToastAction = Primitive.Action

export function Toast({ className, ...props }: ComponentProps<typeof Primitive.Root>) {
  return (
    <Primitive.Root
      className={cn('rounded-lg border border-border bg-popover p-4 text-popover-foreground shadow-lg', className)}
      {...props}
    />
  )
}

export function ToastViewport({ className, ...props }: ComponentProps<typeof Primitive.Viewport>) {
  return (
    <Primitive.Viewport
      className={cn('fixed right-4 bottom-4 z-50 grid w-80 max-w-[90vw] gap-2', className)}
      {...props}
    />
  )
}
