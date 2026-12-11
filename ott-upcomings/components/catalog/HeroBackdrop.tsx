import Image from 'next/image'

// HeroBackdrop is the hero banner's photo layer: the backdrop at reduced opacity under a
// gradient that keeps text readable, or nothing, which leaves the panel plain.
export function HeroBackdrop({ src, priority }: { src: string | null; priority: boolean }) {
  if (!src) return null
  return (
    <>
      <Image
        src={src}
        alt=""
        fill
        priority={priority}
        fetchPriority={priority ? 'high' : undefined}
        loading={priority ? undefined : 'lazy'}
        sizes="100vw"
        className="-z-10 object-cover opacity-40"
      />
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-background via-background/80 to-background/30" />
    </>
  )
}
