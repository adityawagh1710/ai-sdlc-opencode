import { renderToStaticMarkup as render } from 'react-dom/server'
import { afterEach, describe, expect, test, vi } from 'vitest'

const reduced = vi.hoisted(() => ({ value: false }))
vi.mock('./usePrefersReducedMotion', () => ({ usePrefersReducedMotion: () => reduced.value }))

const { FadeIn, HOVER_LIFT, itemVariants, MotionProvider, StaggerItem, StaggerList } = await import('./Motion')

const tree = () =>
  render(
    <MotionProvider>
      <StaggerList className="grid">
        <StaggerItem className="card">A</StaggerItem>
      </StaggerList>
      <FadeIn className="fade">B</FadeIn>
    </MotionProvider>,
  )

afterEach(() => {
  reduced.value = false
})

describe('motion wrappers', () => {
  test('animate only transform and opacity', () => {
    const keys = new Set([itemVariants.hidden, itemVariants.show, HOVER_LIFT].flatMap((v) => Object.keys(v as object)))
    keys.delete('transition')
    expect([...keys].sort()).toEqual(['opacity', 'scale', 'y'])
  })

  test('with motion allowed, items start offset and partly visible', () => {
    const html = tree()
    expect(html).toContain('class="card"')
    expect(html).toMatch(/style="[^"]*opacity:0.4/)
    expect(html).toMatch(/translateY\(16px\)/)
  })

  test('reduced motion renders plain elements with no animation styles', () => {
    reduced.value = true
    const html = tree()
    expect(html).toBe('<ul class="grid"><li class="card">A</li></ul><div class="fade">B</div>')
  })
})
