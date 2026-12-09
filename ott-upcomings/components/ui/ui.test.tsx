// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeAll, expect, test } from 'vitest'
import { Button } from './button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from './dialog'
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from './popover'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from './select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from './tabs'
import { Toast, ToastClose, ToastDescription, ToastProvider, ToastTitle, ToastViewport } from './toast'

beforeAll(() => {
  // jsdom lacks the layout APIs Radix's floating content measures with.
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  Element.prototype.scrollIntoView ??= () => {}
  Element.prototype.hasPointerCapture ??= () => false
})
afterEach(cleanup)

test('button renders variants and as a child link', () => {
  render(
    <>
      <Button variant="outline" size="sm">
        Plain
      </Button>
      <Button asChild>
        <a href="/browse">Link</a>
      </Button>
    </>,
  )
  expect(screen.getByRole('button', { name: 'Plain' }).className).toContain('border')
  expect(screen.getByRole('link', { name: 'Link' }).getAttribute('href')).toBe('/browse')
})

test('an open dialog is labelled and has a close button', () => {
  render(
    <Dialog defaultOpen>
      <DialogTrigger>Open</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Reminder</DialogTitle>
          <DialogDescription>Details</DialogDescription>
        </DialogHeader>
        <DialogFooter showCloseButton>
          <DialogClose>Done</DialogClose>
        </DialogFooter>
      </DialogContent>
    </Dialog>,
  )
  expect(screen.getByRole('dialog', { name: 'Reminder' })).toBeTruthy()
  expect(screen.getAllByRole('button', { name: /close|done/i }).length).toBeGreaterThanOrEqual(2)
})

test('an open popover shows its content', () => {
  render(
    <Popover defaultOpen>
      <PopoverAnchor />
      <PopoverTrigger>More</PopoverTrigger>
      <PopoverContent>
        <PopoverHeader>
          <PopoverTitle>Filters</PopoverTitle>
          <PopoverDescription>Pick some</PopoverDescription>
        </PopoverHeader>
      </PopoverContent>
    </Popover>,
  )
  expect(screen.getByText('Filters')).toBeTruthy()
})

test('an open select lists its options', () => {
  render(
    <Select defaultOpen defaultValue="a">
      <SelectTrigger aria-label="Choice">
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        <SelectGroup>
          <SelectLabel>Letters</SelectLabel>
          <SelectItem value="a">Alpha</SelectItem>
          <SelectSeparator />
          <SelectItem value="b">Beta</SelectItem>
        </SelectGroup>
      </SelectContent>
    </Select>,
  )
  expect(screen.getByRole('option', { name: 'Beta' })).toBeTruthy()
})

test('tabs show the active panel', () => {
  render(
    <Tabs defaultValue="one" orientation="vertical">
      <TabsList variant="line">
        <TabsTrigger value="one">One</TabsTrigger>
        <TabsTrigger value="two">Two</TabsTrigger>
      </TabsList>
      <TabsContent value="one">First</TabsContent>
      <TabsContent value="two">Second</TabsContent>
    </Tabs>,
  )
  expect(screen.getByRole('tab', { name: 'One' }).getAttribute('aria-selected')).toBe('true')
  expect(screen.getByRole('tabpanel').textContent).toBe('First')
})

test('a toast renders title, description and close', () => {
  render(
    <ToastProvider>
      <Toast open>
        <ToastTitle>Saved</ToastTitle>
        <ToastDescription>Added to watchlist</ToastDescription>
        <ToastClose>Dismiss</ToastClose>
      </Toast>
      <ToastViewport />
    </ToastProvider>,
  )
  expect(screen.getAllByText('Saved').length).toBeGreaterThan(0)
  expect(screen.getByRole('button', { name: 'Dismiss' })).toBeTruthy()
})
