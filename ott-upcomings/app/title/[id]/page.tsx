import type { Metadata } from 'next'
import { notFound } from 'next/navigation'
import { connection } from 'next/server'
import { cache, Suspense } from 'react'
import { TitleDetailView } from '@/components/catalog/TitleDetailView'
import { seasonLabel } from '@/components/catalog/TitleCard'
import { ReminderSection } from '@/components/watchlist/ReminderSection'
import { CatalogNotFound, getTitle } from '@/lib/catalog/api'

const MAX_ID_DIGITS = 15

function parseId(raw: string): number | null {
  return new RegExp(`^[1-9]\\d{0,${MAX_ID_DIGITS - 1}}$`).test(raw) ? Number(raw) : null
}

// loadTitle runs before any streaming starts, so a missing title can still
// answer with a real 404 status. Other failures reach app/error.tsx.
const loadTitle = cache(async (raw: string) => {
  await connection()
  const id = parseId(raw)
  if (id === null) notFound()
  try {
    return { title: await getTitle(id), now: Date.now() }
  } catch (error) {
    if (error instanceof CatalogNotFound) notFound()
    throw error
  }
})

export async function generateMetadata({ params }: PageProps<'/title/[id]'>): Promise<Metadata> {
  const { title } = await loadTitle((await params).id)
  return { title: seasonLabel(title), description: title.synopsis.slice(0, 160) || undefined }
}

export default async function TitlePage({ params }: PageProps<'/title/[id]'>) {
  const { title, now } = await loadTitle((await params).id)
  return (
    <main className="mx-auto max-w-screen-2xl px-gutter py-8">
      <TitleDetailView
        title={title}
        now={now}
        reminders={
          <Suspense fallback={null}>
            <ReminderSection titleId={title.id} titleName={seasonLabel(title)} />
          </Suspense>
        }
      />
    </main>
  )
}
