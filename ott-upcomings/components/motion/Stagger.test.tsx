import { renderToStaticMarkup as render } from 'react-dom/server'
import { expect, test } from 'vitest'
import { StaggerItem, StaggerList } from './Stagger'

test('stagger items are plain list items carrying their index for the CSS delay', () => {
  const html = render(
    <StaggerList className="row">
      <StaggerItem index={0}>a</StaggerItem>
      <StaggerItem index={7} className="card">
        b
      </StaggerItem>
    </StaggerList>,
  )
  expect(html).toBe(
    '<ul class="row"><li data-motion="" style="--i:0">a</li><li data-motion="" class="card" style="--i:7">b</li></ul>',
  )
})
