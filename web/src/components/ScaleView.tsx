import { useMemo, useState } from "react"
import { useSearchParams } from "react-router-dom"
import { getGraph } from "@/lib/graphStore"
import type { LexNode, PartCount } from "@/lib/graph"
import { AtomCard } from "@/components/AtomCard"
import { Dialog, DialogContent, DialogBody } from "@/components/ui/dialog"

const graph = getGraph()
const nodesById = new Map(graph.nodes.map((n) => [n.id, n]))

interface Band {
  key: PartCount
  label: string
  image: string
  regime: string
}

// The scale axis runs ONE → POPULATION. NONE sits off the axis: no
// actors, so it has no size to place. The images are hand-written, one
// line each; everything else on the page is computed from part_count.
const AXIS: Band[] = [
  {
    key: "one",
    label: "A mind alone",
    image: "One person at a kitchen table, arguing with themselves.",
    regime: "simplicity",
  },
  {
    key: "two",
    label: "Two parties",
    image: "Two people across a table: buyer and seller, con artist and mark, teacher and student.",
    regime: "simplicity",
  },
  {
    key: "group",
    label: "A group you can know",
    image: "A room where everyone knows everyone: a jury, a team, a village council, a war cabinet.",
    regime: "organized complexity",
  },
  {
    key: "population",
    label: "A population",
    image: "Too many to name: a market, an epidemic, an electorate, known only as rates and averages.",
    regime: "disorganized complexity",
  },
]

const OFF_AXIS: Band = {
  key: "none",
  label: "No actors",
  image: "A rule of logic, a property of an argument, a constraint on a design: nobody is in the frame.",
  regime: "off the axis",
}

const BAND_LABEL: Record<PartCount, string> = {
  one: "a mind alone",
  two: "two parties",
  group: "a group",
  population: "a population",
  none: "no actors",
}

function bandNodes(firmOnly: boolean, key: PartCount): LexNode[] {
  return graph.nodes.filter(
    (n) => n.status === "active" && n.part_count === key && (!firmOnly || !n.part_count_alt),
  )
}

export function ScaleView() {
  const [firmOnly, setFirmOnly] = useState(false)
  const [selected, setSelected] = useState<LexNode | null>(null)
  // The filter lives in the URL (?q=) so a filtered view can be linked.
  const [params, setParams] = useSearchParams()
  const query = params.get("q") ?? ""
  function setQuery(q: string) {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (q) next.set("q", q)
        else next.delete("q")
        return next
      },
      { replace: true },
    )
  }

  const totals = useMemo(() => {
    const t = new Map<PartCount, { all: number; firm: number }>()
    for (const n of graph.nodes) {
      if (n.status !== "active" || !n.part_count) continue
      const cur = t.get(n.part_count) ?? { all: 0, firm: 0 }
      cur.all++
      if (!n.part_count_alt) cur.firm++
      t.set(n.part_count, cur)
    }
    return t
  }, [])
  const grand = [...totals.values()].reduce((s, v) => s + v.all, 0)

  function jumpToAtom(id: string) {
    const n = nodesById.get(id)
    if (n) setSelected(n)
  }

  return (
    <div className="mx-auto flex max-w-[1200px] flex-col gap-8">
      <header className="flex flex-col gap-3">
        <h1 className="text-2xl font-semibold text-balance text-foreground">How many parts does the pattern need?</h1>
        <p className="max-w-[68ch] text-ink-dim">
          Every entry is placed by the smallest setting in which its move still works, not by the size of its
          examples. A pattern about two negotiators sits with two parties even when the example is two nations.
          Warren Weaver (1948) drew the same line with a billiard table: two or three balls you can trace one by
          one, millions you can only average, and the hard middle is a few dozen, too many to trace and too few to
          average.
        </p>
        <div className="flex flex-wrap items-center gap-4 font-mono text-[11px] text-ink-faint">
          <input
            id="scale-search"
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="filter by name"
            aria-label="Filter entries by name"
            className="h-8 w-56 max-w-full rounded-sm border border-rule bg-background px-2 text-sm text-foreground placeholder:text-ink-faint focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/60"
          />
          <label className="flex cursor-pointer items-center gap-2">
            <input
              id="scale-firm-only"
              type="checkbox"
              checked={firmOnly}
              onChange={(e) => setFirmOnly(e.target.checked)}
              className="accent-primary"
            />
            settled only
          </label>
          <span className="flex items-center gap-1.5">
            <span className="inline-block h-3.5 border-l-2 border-primary" /> settled
          </span>
          <span className="flex items-center gap-1.5">
            <span className="inline-block h-3.5 border-l-2 border-dashed border-rule" /> could also fit the size named
            after it
          </span>
        </div>
      </header>

      <ScaleStrip totals={totals} grand={grand} />

      <div className="flex flex-col gap-10">
        {AXIS.map((b) => (
          <BandSection key={b.key} band={b} firmOnly={firmOnly} query={query} totals={totals.get(b.key)} onOpen={setSelected} />
        ))}
        <div className="border-t border-dashed border-rule pt-8">
          <BandSection band={OFF_AXIS} firmOnly={firmOnly} query={query} totals={totals.get("none")} onOpen={setSelected} />
        </div>
      </div>

      <Dialog open={!!selected} onOpenChange={(open) => !open && setSelected(null)}>
        <DialogContent title={selected ? selected.name.replace(/-/g, " ") : "Detail"} description={selected?.id}>
          <DialogBody>
            {selected && (
              <>
                <p className="mb-3 font-mono text-[11px] text-ink-faint">
                  scale: {selected.part_count ? BAND_LABEL[selected.part_count] : "unlabelled"}
                  {selected.part_count_alt ? ` · could also be ${BAND_LABEL[selected.part_count_alt]}` : ""}
                </p>
                <AtomCard node={selected} onAtomClick={jumpToAtom} />
              </>
            )}
          </DialogBody>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function ScaleStrip({ totals, grand }: { totals: Map<PartCount, { all: number; firm: number }>; grand: number }) {
  const all = [...AXIS, OFF_AXIS]
  return (
    <nav aria-label="Scale bands" className="flex flex-col gap-2">
      <div className="flex h-9 w-full overflow-hidden rounded-sm border border-rule">
        {all.map((b) => {
          const t = totals.get(b.key) ?? { all: 0, firm: 0 }
          const pct = grand ? (100 * t.all) / grand : 0
          const firmPct = t.all ? (100 * t.firm) / t.all : 0
          return (
            <a
              key={b.key}
              href={`#scale-${b.key}`}
              onClick={(e) => {
                e.preventDefault()
                document.getElementById(`scale-${b.key}`)?.scrollIntoView({ behavior: "smooth", block: "start" })
              }}
              title={`${b.label}: ${t.all} entries, ${t.firm} settled`}
              style={{ width: `${pct}%` }}
              className={
                "relative flex min-w-0 items-center justify-center overflow-hidden border-r border-rule font-mono text-[10px] text-foreground no-underline last:border-r-0 hover:brightness-110 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/60 " +
                (b.key === "none" ? "bg-bg-well" : "bg-muted")
              }
            >
              <span
                aria-hidden
                className="absolute inset-y-0 left-0 bg-primary/25"
                style={{ width: `${firmPct}%` }}
              />
              <span className="relative truncate px-1">{b.key}</span>
            </a>
          )
        })}
      </div>
      <p className="font-mono text-[10px] text-ink-faint">
        width = share of entries · shaded = settled · smallest setting on the left, entries with no actors last
      </p>
    </nav>
  )
}

const PAGE = 30
// On a phone each band opens with a short list, so all five bands stay
// within a few screens; "show more" still reaches the rest.
const PAGE_PHONE = 8
const isPhone = () => typeof window !== "undefined" && window.matchMedia("(max-width: 639px)").matches

function humanize(name: string): string {
  return name.replace(/-/g, " ")
}

function BandSection({
  band,
  firmOnly,
  query,
  totals,
  onOpen,
}: {
  band: Band
  firmOnly: boolean
  query: string
  totals?: { all: number; firm: number }
  onOpen: (n: LexNode) => void
}) {
  const [limit, setLimit] = useState(() => (isPhone() ? PAGE_PHONE : PAGE))
  // Firm calls first, then the most-linked entries (the band's hubs).
  const nodes = useMemo(() => {
    const q = query.trim().toLowerCase()
    return bandNodes(firmOnly, band.key)
      .filter((n) => !q || n.name.includes(q.replace(/\s+/g, "-")) || n.id.includes(q))
      .sort((a, b) => Number(!!a.part_count_alt) - Number(!!b.part_count_alt) || b.in_degree - a.in_degree)
  }, [firmOnly, band.key, query])
  const shown = nodes.slice(0, limit)

  return (
    <section id={`scale-${band.key}`} className="flex scroll-mt-24 flex-col gap-4" aria-labelledby={`scale-h-${band.key}`}>
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h2 id={`scale-h-${band.key}`} className="text-lg font-semibold text-foreground">
            {band.label}
          </h2>
          <span className="font-mono text-[11px] tracking-[0.06em] text-ink-faint uppercase">{band.regime}</span>
          <span className="ml-auto font-mono text-[11px] text-ink-faint tabular-nums">
            {totals ? `${totals.all} entries · ${totals.firm} settled` : "no entries"}
          </span>
        </div>
        <p className="max-w-[68ch] text-ink-dim italic">{band.image}</p>
      </div>

      {nodes.length === 0 ? (
        <p className="text-ink-faint">Nothing here at this filter.</p>
      ) : (
        <ul className="grid grid-cols-1 gap-x-6 gap-y-1 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((n) => (
            <li key={n.id} className="min-w-0">
              <button
                onClick={() => onOpen(n)}
                title={`${humanize(n.name)}${n.part_count_alt ? ` (could also be ${BAND_LABEL[n.part_count_alt]})` : ""}`}
                className={
                  "flex w-full min-w-0 items-baseline gap-2 border-l-2 py-1 pl-2 text-left text-sm hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/60 " +
                  (n.part_count_alt ? "border-dashed border-rule text-ink-dim" : "border-primary text-foreground")
                }
              >
                <span className="min-w-0 flex-1 truncate">{humanize(n.name)}</span>
                {n.part_count_alt && (
                  <span className="shrink-0 font-mono text-[10px] text-ink-faint">or {BAND_LABEL[n.part_count_alt]}</span>
                )}
              </button>
            </li>
          ))}
        </ul>
      )}

      {nodes.length > limit && (
        <button
          onClick={() => setLimit((l) => l + PAGE * 3)}
          className="self-start font-mono text-[11px] text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/60"
        >
          show more ({nodes.length - limit} left)
        </button>
      )}
    </section>
  )
}
