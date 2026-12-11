import Image from 'next/image'

interface HeroBackdropProps {
  src: string | null
  priority: boolean
  zoom?: boolean
}

// HeroBackdrop is the hero banner's photo layer: the backdrop at reduced opacity under a
// gradient that keeps text readable, or nothing, which leaves the panel plain. `zoom` marks
// the image for the home carousel's CSS zoom; other backdrops never zoom.
export function HeroBackdrop({ src, priority, zoom = false }: HeroBackdropProps) {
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
        data-hero-zoom={zoom ? '' : undefined}
        className="-z-10 object-cover opacity-40"
      />
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-background via-background/80 to-background/30" />
    </>
  )
}
